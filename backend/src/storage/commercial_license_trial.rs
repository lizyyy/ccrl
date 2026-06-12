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
			.await?;

		// Error if not 2xx status code
		if !res.status().is_success() {
			let status = StatusCode::from_u16(res.status().as_u16())?;

			// Read the body as raw text first. The upstream occasionally
			// returns a non-JSON error body (e.g. an HTML or plain-text error
			// page from a proxy), and parsing it as JSON directly would discard
			// both the real status code and the body, surfacing only a generic
			// "error decoding response body" instead. Note that the
			// Authorization token is only ever sent as a request header, so it
			// is never part of this response body and cannot leak here.
			let body = res.text().await?;

			// If the body is valid JSON, surface its "error" field when present,
			// otherwise the whole JSON value. If it isn't JSON, fall back to the
			// raw text so the upstream error stays visible.
			let error_body = match serde_json::from_str::<serde_json::Value>(&body) {
				Ok(json) => json.get("error").cloned().unwrap_or(json),
				Err(_) => serde_json::Value::String(body),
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
	use std::net::SocketAddr;
	use warp::Filter;

	/// Spawn a tiny local HTTP server that always responds with the given
	/// status code and body, bound to an ephemeral port. Returns its address.
	async fn spawn_mock_server(status: u16, body: &'static str) -> SocketAddr {
		let reply = warp::any()
			.map(move || warp::reply::with_status(body, StatusCode::from_u16(status).unwrap()));
		let (addr, server) = warp::serve(reply).bind_ephemeral(([127, 0, 0, 1], 0));
		tokio::spawn(server);
		addr
	}

	/// Build a config pointing the Commercial License Trial at the given mock
	/// server, with a token we assert never leaks into the returned error.
	fn config_pointing_at(addr: SocketAddr) -> Arc<BackendConfig> {
		let mut config = BackendConfig::empty();
		config.commercial_license_trial = Some(CommercialLicenseTrialConfig {
			api_token: "super-secret-token".to_string(),
			url: format!("http://{}", addr),
		});
		Arc::new(config)
	}

	fn ok_output() -> Result<CheckEmailOutput, TaskError> {
		Ok(CheckEmailOutput::default())
	}

	#[tokio::test]
	async fn test_send_to_reacher_success() {
		let addr = spawn_mock_server(200, "stored").await;
		let config = config_pointing_at(addr);

		let result = send_to_reacher(config, "test@example.com", &ok_output()).await;

		assert!(result.is_ok(), "expected Ok, got {:?}", result);
	}

	#[tokio::test]
	async fn test_send_to_reacher_json_error_body() {
		let addr = spawn_mock_server(400, r#"{"error":"invalid email format"}"#).await;
		let config = config_pointing_at(addr);

		let err = send_to_reacher(config, "test@example.com", &ok_output())
			.await
			.expect_err("expected an error for a non-2xx response");

		// The real upstream status is preserved...
		assert_eq!(err.code, StatusCode::BAD_REQUEST);
		// ...and the "error" field from the JSON body is surfaced.
		let msg = err.to_string();
		assert!(
			msg.contains("invalid email format"),
			"upstream error message lost, got: {}",
			msg
		);
		// The Authorization token must never appear in the error.
		assert!(!msg.contains("super-secret-token"), "token leaked: {}", msg);
	}

	#[tokio::test]
	async fn test_send_to_reacher_non_json_error_body() {
		// A proxy/gateway returning a plain-text (non-JSON) error body.
		let addr = spawn_mock_server(502, "502 Bad Gateway: upstream unavailable").await;
		let config = config_pointing_at(addr);

		let err = send_to_reacher(config, "test@example.com", &ok_output())
			.await
			.expect_err("expected an error for a non-2xx response");

		// Before the fix this collapsed into a generic 500 "error decoding
		// response body"; now the real status and body are preserved.
		assert_eq!(err.code, StatusCode::BAD_GATEWAY);
		let msg = err.to_string();
		assert!(
			msg.contains("502 Bad Gateway: upstream unavailable"),
			"upstream error body lost, got: {}",
			msg
		);
		assert!(!msg.contains("super-secret-token"), "token leaked: {}", msg);
	}
}
