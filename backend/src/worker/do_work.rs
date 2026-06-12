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

use crate::config::BackendConfig;
use crate::storage::commercial_license_trial::send_to_reacher;
use crate::throttle::ThrottleResult;
use crate::worker::single_shot::send_single_shot_reply;
use check_if_email_exists::{
	check_email, CheckEmailInput, CheckEmailOutput, Reachable, LOG_TARGET,
};
use http::HeaderMap;
use lapin::message::Delivery;
use lapin::{options::*, Channel};
use serde::{Deserialize, Serialize};
use std::collections::HashMap;
use std::convert::TryInto;
use std::fmt::Debug;
use std::sync::Arc;
use thiserror::Error;
use tracing::{debug, info, warn};
use warp::http::StatusCode;

#[derive(Debug, Deserialize, Serialize)]
pub struct CheckEmailTask {
	pub input: CheckEmailInput,
	pub job_id: CheckEmailJobId,
	pub webhook: Option<TaskWebhook>,
}

#[derive(Debug, Deserialize, Serialize)]
#[serde(rename_all = "snake_case")]
pub enum CheckEmailJobId {
	/// Single-shot email verification, they won't have an actual job id.
	SingleShot,
	/// Job id of the bulk verification.
	Bulk(i32),
}

/// The errors that can occur when processing a task.
#[derive(Debug, Error)]
pub enum TaskError {
	/// The worker is at full capacity and cannot accept more tasks. Note that
	/// this error only occurs for single-shot tasks, and not for bulk
	/// verification, as for bulk verification tasks the task will simply stay
	/// in the queue until one worker is ready to process it.
	#[error("Worker at full capacity, wait {0:?}")]
	Throttle(ThrottleResult),
	#[error("Lapin error: {0}")]
	Lapin(lapin::Error),
	#[error("Reqwest error during webhook: {0}")]
	Reqwest(reqwest::Error),
	#[error("Error converting headers: {0}")]
	Headers(http::Error),
	/// The webhook configuration provided by the user is invalid (e.g. illegal
	/// header names/values, empty URL). This is a configuration error that
	/// will never succeed on retry.
	#[error("Invalid webhook configuration: {0}")]
	InvalidWebhookConfig(String),
}

impl TaskError {
	/// Returns the status code that should be returned to the client.
	pub fn status_code(&self) -> StatusCode {
		match self {
			Self::Throttle(_) => StatusCode::TOO_MANY_REQUESTS,
			Self::Lapin(_) => StatusCode::INTERNAL_SERVER_ERROR,
			Self::Reqwest(_) => StatusCode::INTERNAL_SERVER_ERROR,
			Self::Headers(_) => StatusCode::INTERNAL_SERVER_ERROR,
			Self::InvalidWebhookConfig(_) => StatusCode::BAD_REQUEST,
		}
	}

	/// Whether this error is transient and the task should be retried.
	///
	/// Configuration errors (invalid webhook headers) will never succeed on
	/// retry, so they should be reported and discarded immediately.
	pub fn is_retryable(&self) -> bool {
		match self {
			Self::Throttle(_) => false,
			Self::Lapin(_) => true,
			Self::Reqwest(_) => true,
			Self::Headers(_) => false,
			Self::InvalidWebhookConfig(_) => false,
		}
	}
}

impl From<lapin::Error> for TaskError {
	fn from(err: lapin::Error) -> Self {
		Self::Lapin(err)
	}
}

impl From<reqwest::Error> for TaskError {
	fn from(err: reqwest::Error) -> Self {
		Self::Reqwest(err)
	}
}

impl Serialize for TaskError {
	fn serialize<S>(&self, serializer: S) -> Result<S::Ok, S::Error>
	where
		S: serde::Serializer,
	{
		serializer.serialize_str(&self.to_string())
	}
}

#[derive(Debug, Deserialize, Clone, Serialize)]
pub struct TaskWebhook {
	pub on_each_email: Option<Webhook>,
}

#[derive(Debug, Deserialize, Clone, Serialize)]
pub struct Webhook {
	pub url: String,
	pub headers: HashMap<String, String>,
	pub extra: Option<serde_json::Value>,
}

#[derive(Debug, Serialize)]
struct WebhookOutput<'a> {
	result: &'a CheckEmailOutput,
	extra: &'a Option<serde_json::Value>,
}

/// Processes the check email task asynchronously.
pub(crate) async fn do_check_email_work(
	task: &CheckEmailTask,
	delivery: Delivery,
	channel: Arc<Channel>,
	config: Arc<BackendConfig>,
) -> Result<(), anyhow::Error> {
	let worker_output = check_email_and_send_result(task).await;

	match (&worker_output, delivery.redelivered) {
		(Ok(output), false) if output.is_reachable == Reachable::Unknown => {
			// If is_reachable is unknown, then we requeue the message, but only once.
			// We might want to add a requeue counter in the future, see:
			// https://stackoverflow.com/questions/25226080/rabbitmq-how-to-requeue-message-with-counter
			delivery
				.reject(BasicRejectOptions { requeue: true })
				.await?;
			info!(target: LOG_TARGET, email=?&task.input.to_email, is_reachable=?Reachable::Unknown, "Requeued message");
		}
		(Err(e), false) if e.is_retryable() => {
			// Same as above, if processing the message failed with a transient
			// error, we requeue it. Non-retryable errors (e.g. invalid webhook
			// configuration) fall through to the ACK branch below so the result
			// (or the error) is stored and the message is not retried.
			delivery
				.reject(BasicRejectOptions { requeue: true })
				.await?;
			info!(target: LOG_TARGET, email=?&task.input.to_email, err=?e, "Requeued message");
		}
		_ => {
			// This is the happy path. We acknowledge the message and:
			// - If it's a single-shot email verification, we send a reply to the client.
			// - In any case, we store the result.
			delivery.ack(BasicAckOptions::default()).await?;

			if let CheckEmailJobId::SingleShot = task.job_id {
				send_single_shot_reply(channel, &delivery, &worker_output).await?;
			}

			// Store the result.
			let storage = config.get_storage_adapter();
			storage
				.store(task, &worker_output, storage.get_extra())
				.await?;

			// If we're in the Commercial License Trial, we also store the
			// result by sending it to back to Reacher.
			send_to_reacher(config, &task.input.to_email, &worker_output).await?;

			info!(target: LOG_TARGET,
				email=task.input.to_email,
				worker_output=?worker_output.map(|o| o.is_reachable),
				job_id=?task.job_id,
				"Done check",
			);
		}
	}

	Ok(())
}

/// Validates webhook configuration (headers, URL) before doing any expensive
/// work. Returns the parsed `HeaderMap` on success, or a non-retryable
/// [`TaskError::InvalidWebhookConfig`] on failure.
pub fn validate_webhook(webhook: &Webhook) -> Result<HeaderMap, TaskError> {
	if webhook.url.is_empty() {
		return Err(TaskError::InvalidWebhookConfig(
			"Webhook URL must not be empty".into(),
		));
	}

	let headers: HeaderMap = (&webhook.headers).try_into().map_err(|e: http::Error| {
		TaskError::InvalidWebhookConfig(format!(
			"Invalid webhook header '{}': {}",
			// Find the offending key by trying each one individually.
			webhook
				.headers
				.keys()
				.find(|k| http::HeaderValue::from_str(k).is_err()
					|| http::HeaderName::from_bytes(k.as_bytes()).is_err())
				.map(|s| s.as_str())
				.unwrap_or("(unknown)"),
			e
		))
	})?;

	Ok(headers)
}

/// Sends the webhook HTTP request. Errors are logged at WARN level and silently
/// swallowed — a webhook is a notification side-channel and must never block or
/// invalidate the primary email verification result.
async fn send_webhook(
	webhook: &Webhook,
	headers: HeaderMap,
	output: &CheckEmailOutput,
) {
	let webhook_output = WebhookOutput {
		result: output,
		extra: &webhook.extra,
	};

	let client = reqwest::Client::new();
	match client
		.post(&webhook.url)
		.json(&webhook_output)
		.headers(headers)
		.send()
		.await
	{
		Ok(resp) => match resp.text().await {
			Ok(body) => {
				debug!(target: LOG_TARGET, email=?output.input, res=?body, "Received webhook response");
			}
			Err(e) => {
				warn!(target: LOG_TARGET, email=?output.input, err=?e, "Webhook response body read failed (email result preserved)");
			}
		},
		Err(e) => {
			warn!(target: LOG_TARGET, email=?output.input, err=?e, "Webhook delivery failed (email result preserved)");
		}
	}
}

/// Checks the email and sends the result to the webhook.
pub async fn check_email_and_send_result(
	task: &CheckEmailTask,
) -> Result<CheckEmailOutput, TaskError> {
	// Validate webhook configuration *before* the (expensive) email check so
	// that a misconfigured webhook fails fast with a clear, non-retryable
	// error instead of silently breaking after the verification completes.
	let webhook_headers = if let Some(TaskWebhook {
		on_each_email: Some(ref webhook),
	}) = &task.webhook
	{
		Some(validate_webhook(webhook)?)
	} else {
		None
	};

	let output = check_email(&task.input).await;

	// Fire the webhook with the pre-validated headers. Delivery errors are
	// logged but never propagated — the email verification result is the
	// primary output and must always be returned to the caller.
	if let (
		Some(TaskWebhook {
			on_each_email: Some(ref webhook),
		}),
		Some(headers),
	) = (&task.webhook, webhook_headers)
	{
		send_webhook(webhook, headers, &output).await;
	}

	Ok(output)
}

#[cfg(test)]
mod tests {
	use super::*;
	use check_if_email_exists::CheckEmailInput;

	fn make_webhook(url: &str, headers: Vec<(&str, &str)>) -> Webhook {
		Webhook {
			url: url.to_string(),
			headers: headers
				.into_iter()
				.map(|(k, v)| (k.to_string(), v.to_string()))
				.collect(),
			extra: None,
		}
	}

	fn make_task(webhook: Option<Webhook>) -> CheckEmailTask {
		CheckEmailTask {
			input: CheckEmailInput {
				to_email: "test@example.com".into(),
				..Default::default()
			},
			job_id: CheckEmailJobId::Bulk(1),
			webhook: webhook.map(|w| TaskWebhook {
				on_each_email: Some(w),
			}),
		}
	}

	// ── validate_webhook tests ──────────────────────────────────────

	#[test]
	fn test_validate_empty_headers() {
		let w = make_webhook("https://example.com/hook", vec![]);
		assert!(validate_webhook(&w).is_ok());
	}

	#[test]
	fn test_validate_valid_headers() {
		let w = make_webhook(
			"https://example.com/hook",
			vec![
				("Content-Type", "application/json"),
				("Authorization", "Bearer abc123"),
				("X-Custom-Header", "some-value"),
			],
		);
		let headers = validate_webhook(&w).unwrap();
		assert_eq!(headers.len(), 3);
	}

	#[test]
	fn test_validate_invalid_header_name_with_space() {
		let w = make_webhook("https://example.com/hook", vec![("Bad Header", "value")]);
		let err = validate_webhook(&w).unwrap_err();
		match err {
			TaskError::InvalidWebhookConfig(msg) => {
				assert!(
					msg.contains("Bad Header"),
					"error should name the offending header: {}", msg
				);
			}
			other => panic!("Expected InvalidWebhookConfig, got: {:?}", other),
		}
	}

	#[test]
	fn test_validate_invalid_header_name_with_colon() {
		let w = make_webhook("https://example.com/hook", vec![("bad:header", "value")]);
		assert!(matches!(
			validate_webhook(&w),
			Err(TaskError::InvalidWebhookConfig(_))
		));
	}

	#[test]
	fn test_validate_invalid_header_value_with_newline() {
		let w = make_webhook(
			"https://example.com/hook",
			vec![("X-Good", "bad\r\nvalue")],
		);
		assert!(matches!(
			validate_webhook(&w),
			Err(TaskError::InvalidWebhookConfig(_))
		));
	}

	#[test]
	fn test_validate_empty_url() {
		let w = make_webhook("", vec![]);
		let err = validate_webhook(&w).unwrap_err();
		match err {
			TaskError::InvalidWebhookConfig(msg) => {
				assert!(msg.contains("empty"), "error should mention empty URL: {}", msg);
			}
			other => panic!("Expected InvalidWebhookConfig, got: {:?}", other),
		}
	}

	#[test]
	fn test_validate_url_empty_url_with_valid_headers() {
		let w = make_webhook("", vec![("X-Key", "val")]);
		// URL check comes first.
		assert!(matches!(
			validate_webhook(&w),
			Err(TaskError::InvalidWebhookConfig(ref msg)) if msg.contains("empty")
		));
	}

	// ── is_retryable tests ──────────────────────────────────────────

	#[test]
	fn test_invalid_webhook_config_not_retryable() {
		let err = TaskError::InvalidWebhookConfig("bad header".into());
		assert!(!err.is_retryable());
		assert_eq!(err.status_code(), StatusCode::BAD_REQUEST);
	}

	#[test]
	fn test_headers_error_not_retryable() {
		// Construct a synthetic http::Error via an invalid header name.
		let http_err: http::Error = http::HeaderName::from_bytes(b"bad header").unwrap_err().into();
		let err = TaskError::Headers(http_err);
		assert!(!err.is_retryable());
	}

	#[test]
	fn test_throttle_not_retryable() {
		let err = TaskError::Throttle(ThrottleResult {
			limit_type: crate::throttle::ThrottleLimit::PerSecond,
			delay: std::time::Duration::from_secs(1),
		});
		assert!(!err.is_retryable());
	}

	// ── check_email_and_send_result integration tests (mock HTTP) ──

	/// A task with an invalid webhook header must fail fast with
	/// `InvalidWebhookConfig` and must NOT perform the email check at all.
	#[tokio::test]
	async fn test_invalid_headers_fail_fast_no_email_check() {
		let task = make_task(Some(make_webhook(
			"https://should-not-be-called.example.com",
			vec![("Invalid Header", "value")],
		)));

		let result = check_email_and_send_result(&task).await;
		assert!(matches!(
			result,
			Err(TaskError::InvalidWebhookConfig(_))
		));
	}

	/// A task with an empty webhook URL must fail fast.
	#[tokio::test]
	async fn test_empty_url_fail_fast() {
		let task = make_task(Some(make_webhook("", vec![])));

		let result = check_email_and_send_result(&task).await;
		assert!(matches!(
			result,
			Err(TaskError::InvalidWebhookConfig(ref msg)) if msg.contains("empty")
		));
	}

	/// A task with NO webhook should still perform the email check and
	/// return a result (even for an unreachable test email).
	#[tokio::test]
	async fn test_no_webhook_returns_email_result() {
		let task = make_task(None);
		let result = check_email_and_send_result(&task).await;
		// The email check itself may return Ok or Err depending on network,
		// but we should at least get past the webhook validation step.
		// With no webhook, there should be no InvalidWebhookConfig error.
		if let Err(e) = &result {
			assert!(
				!matches!(e, TaskError::InvalidWebhookConfig(_)),
				"Should not get webhook config error when no webhook is set"
			);
		}
	}

	/// When the webhook URL points to a server that returns an error (e.g.
	/// 500), the email verification result must still be returned — the
	/// webhook failure is logged but swallowed.
	#[tokio::test]
	async fn test_webhook_500_preserves_email_result() {
		let mut server = mockito::Server::new_async().await;
		let _mock = server
			.mock("POST", "/hook")
			.with_status(500)
			.with_body("internal server error")
			.create_async()
			.await;

		let task = make_task(Some(make_webhook(
			&format!("{}/hook", server.url()),
			vec![("X-Test", "ok")],
		)));

		let result = check_email_and_send_result(&task).await;
		// The email check succeeded (Ok), even though the webhook returned 500.
		assert!(
			result.is_ok(),
			"Email result must be preserved despite webhook 500: {:?}",
			result.err()
		);
	}

	/// When the webhook URL points to an unreachable host, the email
	/// verification result must still be returned.
	#[tokio::test]
	async fn test_webhook_unreachable_preserves_email_result() {
		// Use a port that nothing is listening on.
		let task = make_task(Some(make_webhook(
			"http://127.0.0.1:1",
			vec![("X-Test", "ok")],
		)));

		let result = check_email_and_send_result(&task).await;
		assert!(
			result.is_ok(),
			"Email result must be preserved despite unreachable webhook: {:?}",
			result.err()
		);
	}

	/// A valid webhook that the mock server accepts (200) should not
	/// interfere with the email result.
	#[tokio::test]
	async fn test_valid_webhook_success() {
		let mut server = mockito::Server::new_async().await;
		let _mock = server
			.mock("POST", "/hook")
			.with_status(200)
			.with_body("ok")
			.create_async()
			.await;

		let task = make_task(Some(make_webhook(
			&format!("{}/hook", server.url()),
			vec![("Authorization", "Bearer test-token")],
		)));

		let result = check_email_and_send_result(&task).await;
		assert!(
			result.is_ok(),
			"Email result should succeed with valid webhook: {:?}",
			result.err()
		);
	}

	/// Verify the mock server actually receives the webhook payload by
	/// asserting the mock was matched.
	#[tokio::test]
	async fn test_webhook_payload_sent_to_correct_url() {
		let mut server = mockito::Server::new_async().await;
		let mock = server
			.mock("POST", "/hook")
			.match_header("content-type", "application/json")
			.match_header("x-custom", "my-value")
			.with_status(200)
			.create_async()
			.await;

		let task = make_task(Some(make_webhook(
			&format!("{}/hook", server.url()),
			vec![("X-Custom", "my-value")],
		)));

		let result = check_email_and_send_result(&task).await;
		assert!(result.is_ok());

		// Verify the mock was called (the webhook actually fired).
		mock.assert_async().await;
	}

	/// TaskError serialization should produce the Display string.
	#[test]
	fn test_task_error_serialize() {
		let err = TaskError::InvalidWebhookConfig("bad header 'Foo'".into());
		let json = serde_json::to_string(&err).unwrap();
		assert!(json.contains("bad header 'Foo'"));
	}
}
