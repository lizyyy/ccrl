// Reacher - Email Verification
// Copyright (C) 2018-2023 Reacher

// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU Affero General Public License as published
// by the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.

// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
// GNU Affero General Public License for more details.

// You should have received a copy of the GNU Affero General Public License
// along with this program.  If not, see <https://www.gnu.org/licenses/>.

use crate::config::{BackendConfig, CommercialLicenseTrialConfig};
use crate::http::ReacherResponseError;
use crate::worker::do_work::TaskError;
use check_if_email_exists::{CheckEmailOutput, LOG_TARGET};
use std::sync::Arc;
use tracing::debug;
use warp::http::StatusCode;

/// If we're in the Commercial License Trial, we also store the
/// result by sending it to back to Reacher.
pub async fn send_to_reacher(
	config: Arc<BackendConfig>,
	email: &str,
	worker_output: &Result<CheckEmailOutput, TaskError>,
) -> Result<(), ReacherResponseError> {
	if let Some(CommercialLicenseTrialConfig { api_token, url }) = &config.commercial_license_trial
	{
		let res = reqwest::Client::new()
			.post(url)
			.header("Authorization", api_token)
			.json(worker_output)
			.send()
			.await
			.map_err(|e| {
				// Sanitize the reqwest error to avoid leaking the
				// Authorization token (which lives in the request
				// headers). reqwest's Display/Debug don't normally
				// include headers, but we play it safe here.
				ReacherResponseError::new(
					e.status()
						.map(|s| s.as_u16())
						.map(StatusCode::from_u16)
						.and_then(Result::ok)
						.unwrap_or(StatusCode::INTERNAL_SERVER_ERROR),
					format!("Upstream request failed: {}", e.without_url()),
				)
			})?;

		// Error if not 2xx status code
		if !res.status().is_success() {
			let status = StatusCode::from_u16(res.status().as_u16())?;
			let body_text = res.text().await.unwrap_or_else(|e| {
				format!("<failed to read response body: {}>", e)
			});

			// Try to parse as JSON and extract the "error" field if
			// present. If the body is not valid JSON, fall back to the
			// raw text so the actual upstream error is still visible.
			let error_body: serde_json::Value = match serde_json::from_str::<serde_json::Value>(&body_text) {
				Ok(json) => json.get("error").cloned().unwrap_or(json),
				Err(_) => serde_json::Value::String(body_text),
			};

			return Err(ReacherResponseError::new(status, error_body));
		}

		let res = res.text().await?;
		debug!(target: LOG_TARGET, email=email, res=res, "Sent result to Reacher Commercial License Trial");
	}

	Ok(())
}

#[cfg(test)]
mod tests {
	use super::*;
	use check_if_email_exists::CheckEmailOutput;

	/// Helper: build a BackendConfig pointing at the given mock server URL.
	fn make_config(mock_url: &str) -> Arc<BackendConfig> {
		let mut cfg = BackendConfig::empty();
		cfg.commercial_license_trial = Some(CommercialLicenseTrialConfig {
			api_token: "secret-test-token-do-not-leak".to_string(),
			url: mock_url.to_string(),
		});
		Arc::new(cfg)
	}

	fn dummy_output() -> Result<CheckEmailOutput, TaskError> {
		Ok(CheckEmailOutput::default())
	}

	#[tokio::test]
	async fn test_json_error_body_extracts_error_field() {
		let mut server = mockito::Server::new_async().await;
		let _m = server
			.mock("POST", "/")
			.with_status(422)
			.with_header("content-type", "application/json")
			.with_body(r#"{"error":"invalid email format"}"#)
			.create_async()
			.await;

		let config = make_config(&server.url());
		let result = send_to_reacher(config, "bad@example.com", &dummy_output()).await;

		let err = result.expect_err("expected error for 422");
		assert_eq!(err.code, StatusCode::UNPROCESSABLE_ENTITY);
		let msg = err.error.to_string();
		assert!(
			msg.contains("invalid email format"),
			"error message should contain upstream error, got: {}",
			msg
		);
		// Ensure the token is not present in the error message.
		assert!(
			!msg.contains("secret-test-token-do-not-leak"),
			"error message must not contain Authorization token"
		);
	}

	#[tokio::test]
	async fn test_json_error_body_without_error_field() {
		let mut server = mockito::Server::new_async().await;
		let _m = server
			.mock("POST", "/")
			.with_status(500)
			.with_header("content-type", "application/json")
			.with_body(r#"{"message":"internal failure","code":500}"#)
			.create_async()
			.await;

		let config = make_config(&server.url());
		let result = send_to_reacher(config, "a@b.com", &dummy_output()).await;

		let err = result.expect_err("expected error for 500");
		assert_eq!(err.code, StatusCode::INTERNAL_SERVER_ERROR);
		let msg = err.error.to_string();
		// Without an "error" field, the whole JSON body is used.
		assert!(
			msg.contains("internal failure"),
			"error message should contain body content, got: {}",
			msg
		);
		assert!(
			!msg.contains("secret-test-token-do-not-leak"),
			"error message must not contain Authorization token"
		);
	}

	#[tokio::test]
	async fn test_non_json_error_body_preserves_text() {
		let mut server = mockito::Server::new_async().await;
		let _m = server
			.mock("POST", "/")
			.with_status(502)
			.with_header("content-type", "text/html")
			.with_body("<html><body>Bad Gateway</body></html>")
			.create_async()
			.await;

		let config = make_config(&server.url());
		let result = send_to_reacher(config, "a@b.com", &dummy_output()).await;

		let err = result.expect_err("expected error for 502");
		assert_eq!(err.code, StatusCode::BAD_GATEWAY);
		let msg = err.error.to_string();
		assert!(
			msg.contains("Bad Gateway"),
			"non-JSON body should be preserved as text, got: {}",
			msg
		);
		assert!(
			!msg.contains("secret-test-token-do-not-leak"),
			"error message must not contain Authorization token"
		);
	}

	#[tokio::test]
	async fn test_plain_text_error_body() {
		let mut server = mockito::Server::new_async().await;
		let _m = server
			.mock("POST", "/")
			.with_status(503)
			.with_header("content-type", "text/plain")
			.with_body("Service Unavailable: rate limit exceeded")
			.create_async()
			.await;

		let config = make_config(&server.url());
		let result = send_to_reacher(config, "a@b.com", &dummy_output()).await;

		let err = result.expect_err("expected error for 503");
		assert_eq!(err.code, StatusCode::SERVICE_UNAVAILABLE);
		let msg = err.error.to_string();
		assert!(
			msg.contains("rate limit exceeded"),
			"plain text body should be preserved, got: {}",
			msg
		);
		assert!(
			!msg.contains("secret-test-token-do-not-leak"),
			"error message must not contain Authorization token"
		);
	}

	#[tokio::test]
	async fn test_success_response() {
		let mut server = mockito::Server::new_async().await;
		let _m = server
			.mock("POST", "/")
			.with_status(200)
			.with_body("ok")
			.create_async()
			.await;

		let config = make_config(&server.url());
		let result = send_to_reacher(config, "a@b.com", &dummy_output()).await;

		assert!(result.is_ok(), "expected success, got: {:?}", result);
	}

	#[tokio::test]
	async fn test_no_commercial_license_trial_is_noop() {
		let config = Arc::new(BackendConfig::empty());
		// No commercial_license_trial set.
		let result = send_to_reacher(config, "a@b.com", &dummy_output()).await;
		assert!(result.is_ok(), "expected Ok when no trial config");
	}
}
