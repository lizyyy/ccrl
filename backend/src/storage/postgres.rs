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

use super::error::StorageError;
use crate::worker::do_work::{CheckEmailJobId, CheckEmailTask, TaskError};
use check_if_email_exists::{CheckEmailOutput, LOG_TARGET};
use sqlx::postgres::PgPoolOptions;
use sqlx::PgPool;
use tracing::{debug, info};

/// Placeholder used to replace sensitive values in the stored payload.
const REDACTED: &str = "***REDACTED***";

/// Redact sensitive fields from the serialized task payload so that secrets
/// (proxy passwords, API keys, …) are not persisted to long-term storage.
///
/// The function operates on the `serde_json::Value` tree *after* serialization
/// so that the original in-memory `CheckEmailTask` – which the caller may
/// still need for runtime work (e.g. connecting to the proxy) – is left
/// untouched.
pub(crate) fn redact_payload(payload: &mut serde_json::Value) {
	// Redact proxy passwords: input.verif_method.proxies.<id>.password
	if let Some(proxies) = payload
		.get_mut("input")
		.and_then(|i| i.get_mut("verif_method"))
		.and_then(|v| v.get_mut("proxies"))
		.and_then(|p| p.as_object_mut())
	{
		for (_id, proxy) in proxies.iter_mut() {
			if let Some(pwd) = proxy.get_mut("password") {
				if pwd.is_string() {
					*pwd = serde_json::Value::String(REDACTED.to_string());
				}
			}
			// Also redact proxy username – often a secret as well.
			if let Some(user) = proxy.get_mut("username") {
				if user.is_string() {
					*user = serde_json::Value::String(REDACTED.to_string());
				}
			}
		}
	}

	// Redact haveibeenpwned API key: input.haveibeenpwned_api_key
	if let Some(input) = payload.get_mut("input") {
		if let Some(key) = input.get_mut("haveibeenpwned_api_key") {
			if key.is_string() {
				*key = serde_json::Value::String(REDACTED.to_string());
			}
		}
	}

	// Redact sentry DSN (may contain auth token): input.sentry_dsn
	if let Some(input) = payload.get_mut("input") {
		if let Some(dsn) = input.get_mut("sentry_dsn") {
			if dsn.is_string() {
				*dsn = serde_json::Value::String(REDACTED.to_string());
			}
		}
	}
}

#[derive(Debug)]
pub struct PostgresStorage {
	pub pg_pool: PgPool,
	extra: Option<serde_json::Value>,
}

impl PostgresStorage {
	pub async fn new(db_url: &str, extra: Option<serde_json::Value>) -> Result<Self, StorageError> {
		debug!(target: LOG_TARGET, "Connecting to DB: {}", db_url);
		// create connection pool with database
		// connection pool internally the shared db connection
		// with arc so it can safely be cloned and shared across threads
		let pg_pool = PgPoolOptions::new().connect(db_url).await?;

		sqlx::migrate!("./migrations").run(&pg_pool).await?;

		info!(target: LOG_TARGET, table="v1_task_result", "Connected to DB, Reacher will write verification results to DB");

		Ok(Self { pg_pool, extra })
	}

	pub async fn store(
		&self,
		task: &CheckEmailTask,
		worker_output: &Result<CheckEmailOutput, TaskError>,
		extra: Option<serde_json::Value>,
	) -> Result<(), StorageError> {
		let mut payload_json = serde_json::to_value(task)?;
		redact_payload(&mut payload_json);

		match worker_output {
			Ok(output) => {
				let output_json = serde_json::to_value(output)?;

				sqlx::query!(
					r#"
					INSERT INTO v1_task_result (payload, job_id, extra, result)
					VALUES ($1, $2, $3, $4)
					RETURNING id
					"#,
					payload_json,
					match task.job_id {
						CheckEmailJobId::Bulk(job_id) => Some(job_id),
						CheckEmailJobId::SingleShot => None,
					},
					extra,
					output_json,
				)
				.fetch_one(&self.pg_pool)
				.await?;
			}
			Err(err) => {
				sqlx::query!(
					r#"
					INSERT INTO v1_task_result (payload, job_id, extra, error)
					VALUES ($1, $2, $3, $4)
					RETURNING id
					"#,
					payload_json,
					match task.job_id {
						CheckEmailJobId::Bulk(job_id) => Some(job_id),
						CheckEmailJobId::SingleShot => None,
					},
					extra,
					err.to_string(),
				)
				.fetch_one(&self.pg_pool)
				.await?;
			}
		}

		debug!(target: LOG_TARGET, email=?task.input.to_email, "Wrote to DB");

		Ok(())
	}

	pub fn get_extra(&self) -> Option<serde_json::Value> {
		self.extra.clone()
	}
}

#[cfg(test)]
mod tests {
	use super::*;
	use serde_json::json;

	#[test]
	fn test_redact_payload_redacts_proxy_password() {
		let mut payload = json!({
			"input": {
				"to_email": "test@example.com",
				"verif_method": {
					"proxies": {
						"default": {
							"host": "proxy.example.com",
							"port": 1080,
							"username": "proxy_user",
							"password": "SECRET_PASSWORD",
							"timeout_ms": 5000
						}
					},
					"gmail": {
						"type": "smtp",
						"from_email": "reacher@gmail.com",
						"hello_name": "gmail.com",
						"proxy": "default",
						"smtp_port": 25,
						"smtp_timeout": null,
						"retries": 1
					}
				},
				"check_gravatar": false,
				"haveibeenpwned_api_key": "SECRET_API_KEY",
				"webdriver_addr": "http://localhost:9515",
				"webdriver_config": { "binary": null },
				"backend_name": "backend-dev",
				"sentry_dsn": "https://token@sentry.io/123"
			},
			"job_id": { "bulk": 42 },
			"webhook": null
		});

		redact_payload(&mut payload);

		// Proxy password should be redacted
		let proxy = payload["input"]["verif_method"]["proxies"]["default"].clone();
		assert_eq!(proxy["password"], REDACTED);
		assert_eq!(proxy["username"], REDACTED);

		// Non-sensitive fields should remain
		assert_eq!(proxy["host"], "proxy.example.com");
		assert_eq!(proxy["port"], 1080);
		assert_eq!(proxy["timeout_ms"], 5000);

		// API key should be redacted
		assert_eq!(payload["input"]["haveibeenpwned_api_key"], REDACTED);

		// Sentry DSN should be redacted
		assert_eq!(payload["input"]["sentry_dsn"], REDACTED);

		// Other fields should remain
		assert_eq!(payload["input"]["to_email"], "test@example.com");
		assert_eq!(payload["job_id"]["bulk"], 42);
	}

	#[test]
	fn test_redact_payload_handles_missing_fields() {
		let mut payload = json!({
			"input": {
				"to_email": "test@example.com",
				"verif_method": {
					"proxies": {}
				}
			},
			"job_id": { "single_shot": null }
		});

		redact_payload(&mut payload);

		// Should not panic and should leave the payload intact
		assert_eq!(payload["input"]["to_email"], "test@example.com");
	}

	#[test]
	fn test_redact_payload_handles_null_values() {
		let mut payload = json!({
			"input": {
				"to_email": "test@example.com",
				"verif_method": {
					"proxies": {
						"default": {
							"host": "proxy.example.com",
							"port": 1080,
							"username": null,
							"password": null
						}
					}
				},
				"haveibeenpwned_api_key": null,
				"sentry_dsn": null
			}
		});

		redact_payload(&mut payload);

		// Null values should remain null (not be redacted)
		let proxy = payload["input"]["verif_method"]["proxies"]["default"].clone();
		assert!(proxy["password"].is_null());
		assert!(proxy["username"].is_null());
		assert!(payload["input"]["haveibeenpwned_api_key"].is_null());
		assert!(payload["input"]["sentry_dsn"].is_null());
	}

	#[test]
	fn test_redact_payload_handles_multiple_proxies() {
		let mut payload = json!({
			"input": {
				"verif_method": {
					"proxies": {
						"proxy1": {
							"host": "proxy1.example.com",
							"port": 1080,
							"username": "user1",
							"password": "password1"
						},
						"proxy2": {
							"host": "proxy2.example.com",
							"port": 1081,
							"username": "user2",
							"password": "password2"
						}
					}
				}
			}
		});

		redact_payload(&mut payload);

		// Both proxies should have redacted credentials
		assert_eq!(payload["input"]["verif_method"]["proxies"]["proxy1"]["password"], REDACTED);
		assert_eq!(payload["input"]["verif_method"]["proxies"]["proxy1"]["username"], REDACTED);
		assert_eq!(payload["input"]["verif_method"]["proxies"]["proxy2"]["password"], REDACTED);
		assert_eq!(payload["input"]["verif_method"]["proxies"]["proxy2"]["username"], REDACTED);

		// Non-sensitive fields should remain
		assert_eq!(payload["input"]["verif_method"]["proxies"]["proxy1"]["host"], "proxy1.example.com");
		assert_eq!(payload["input"]["verif_method"]["proxies"]["proxy2"]["host"], "proxy2.example.com");
	}
}
