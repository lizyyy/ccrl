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
		// Redact sensitive values (e.g. SOCKS5 proxy passwords) before
		// persisting. Verification has already run by this point, so the live
		// proxy connection is unaffected — only the stored copy is scrubbed.
		let payload_json = redact_payload(serde_json::to_value(task)?);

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

/// Placeholder written to the persisted payload in place of a sensitive value.
const REDACTED_PLACEHOLDER: &str = "[REDACTED]";

/// Redacts sensitive values from a serialized [`CheckEmailTask`] payload before
/// it is persisted in `v1_task_result.payload`.
///
/// Currently this strips SOCKS5 proxy passwords located at
/// `input.verif_method.proxies.<id>.password`. A task may carry several proxies,
/// so every entry is scrubbed. Passwords that are absent (`null`) are left
/// untouched, so the stored payload still reflects whether a credential was
/// supplied.
///
/// This operates on a *serialized copy* of the task. By the time a result is
/// stored the verification has already run (see `do_check_email_work`), so the
/// in-memory task — and therefore the live proxy connection — is unaffected;
/// only the long-term database copy has the credential removed.
fn redact_payload(mut payload: serde_json::Value) -> serde_json::Value {
	if let Some(proxies) = payload
		.get_mut("input")
		.and_then(|input| input.get_mut("verif_method"))
		.and_then(|verif_method| verif_method.get_mut("proxies"))
		.and_then(|proxies| proxies.as_object_mut())
	{
		for proxy in proxies.values_mut() {
			if let Some(password) = proxy.get_mut("password") {
				if !password.is_null() {
					*password = serde_json::Value::String(REDACTED_PLACEHOLDER.to_string());
				}
			}
		}
	}

	payload
}

#[cfg(test)]
mod tests {
	use super::*;
	use check_if_email_exists::smtp::verif_method::{
		GmailVerifMethod, VerifMethod, VerifMethodSmtpConfig,
	};
	use check_if_email_exists::{CheckEmailInput, CheckEmailInputProxy};
	use std::collections::HashMap;

	fn proxy_with_password(password: Option<&str>) -> CheckEmailInputProxy {
		CheckEmailInputProxy {
			host: "proxy.example.com".to_string(),
			port: 1080,
			username: Some("proxy-user".to_string()),
			password: password.map(|p| p.to_string()),
			timeout_ms: Some(5000),
		}
	}

	/// Builds a single-shot task whose verification input carries `proxies`.
	fn task_with_proxies(proxies: HashMap<String, CheckEmailInputProxy>) -> CheckEmailTask {
		let verif_method = VerifMethod {
			proxies,
			gmail: GmailVerifMethod::Smtp(VerifMethodSmtpConfig {
				proxy: Some("default".to_string()),
				..Default::default()
			}),
			..Default::default()
		};

		CheckEmailTask {
			input: CheckEmailInput {
				to_email: "someone@example.com".to_string(),
				verif_method,
				..Default::default()
			},
			job_id: CheckEmailJobId::SingleShot,
			webhook: None,
		}
	}

	#[test]
	fn redacts_socks5_proxy_password() {
		let secret = "super-secret-proxy-password";
		let mut proxies = HashMap::new();
		proxies.insert("default".to_string(), proxy_with_password(Some(secret)));
		let task = task_with_proxies(proxies);

		let redacted = redact_payload(serde_json::to_value(&task).unwrap());

		// The password value is replaced with the sentinel...
		assert_eq!(
			redacted["input"]["verif_method"]["proxies"]["default"]["password"],
			serde_json::Value::String(REDACTED_PLACEHOLDER.to_string())
		);
		// ...and the secret appears nowhere in the persisted payload.
		let serialized = serde_json::to_string(&redacted).unwrap();
		assert!(
			!serialized.contains(secret),
			"redacted payload still leaks the proxy password: {serialized}"
		);

		// Non-sensitive fields are preserved so the record stays useful.
		let proxy = &redacted["input"]["verif_method"]["proxies"]["default"];
		assert_eq!(proxy["host"], "proxy.example.com");
		assert_eq!(proxy["port"], 1080);
		assert_eq!(proxy["username"], "proxy-user");
		assert_eq!(redacted["input"]["to_email"], "someone@example.com");
	}

	#[test]
	fn redacts_passwords_for_every_proxy() {
		let secret_a = "secret-a";
		let secret_b = "secret-b";
		let mut proxies = HashMap::new();
		proxies.insert("default".to_string(), proxy_with_password(Some(secret_a)));
		proxies.insert("backup".to_string(), proxy_with_password(Some(secret_b)));
		let task = task_with_proxies(proxies);

		let redacted = redact_payload(serde_json::to_value(&task).unwrap());

		assert_eq!(
			redacted["input"]["verif_method"]["proxies"]["default"]["password"],
			REDACTED_PLACEHOLDER
		);
		assert_eq!(
			redacted["input"]["verif_method"]["proxies"]["backup"]["password"],
			REDACTED_PLACEHOLDER
		);

		let serialized = serde_json::to_string(&redacted).unwrap();
		assert!(!serialized.contains(secret_a));
		assert!(!serialized.contains(secret_b));
	}

	#[test]
	fn leaves_payload_without_password_untouched() {
		// Proxy present but no password supplied: the null stays null.
		let mut proxies = HashMap::new();
		proxies.insert("default".to_string(), proxy_with_password(None));
		let task = task_with_proxies(proxies);
		let redacted = redact_payload(serde_json::to_value(&task).unwrap());
		assert!(redacted["input"]["verif_method"]["proxies"]["default"]["password"].is_null());

		// No proxies at all: redaction is a no-op and never panics.
		let task = task_with_proxies(HashMap::new());
		let original = serde_json::to_value(&task).unwrap();
		let redacted = redact_payload(original.clone());
		assert_eq!(original, redacted);
	}

	#[test]
	fn redaction_does_not_mutate_runtime_task() {
		// The in-memory task must keep its password so the live proxy connection
		// still works at verification time; only the serialized copy is scrubbed.
		let secret = "runtime-password";
		let mut proxies = HashMap::new();
		proxies.insert("default".to_string(), proxy_with_password(Some(secret)));
		let task = task_with_proxies(proxies);

		let _ = redact_payload(serde_json::to_value(&task).unwrap());

		assert_eq!(
			task.input.verif_method.proxies["default"]
				.password
				.as_deref(),
			Some(secret)
		);
	}
}
