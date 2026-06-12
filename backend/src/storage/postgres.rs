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

/// Outcome of a store operation, indicating whether a new row was inserted
/// or the insert was skipped due to a duplicate (idempotency guard).
#[derive(Debug)]
pub struct StoreOutcome {
	/// `true` if a new row was inserted, `false` if the insert was skipped
	/// because a result for the same (job_id, email) already exists.
	pub inserted: bool,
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
	) -> Result<StoreOutcome, StorageError> {
		let payload_json = serde_json::to_value(task)?;
		let email = &task.input.to_email;
		let job_id = match task.job_id {
			CheckEmailJobId::Bulk(job_id) => Some(job_id),
			CheckEmailJobId::SingleShot => None,
		};

		let rows_affected = match worker_output {
			Ok(output) => {
				let output_json = serde_json::to_value(output)?;

				sqlx::query!(
					r#"
					INSERT INTO v1_task_result (payload, job_id, email, extra, result)
					VALUES ($1, $2, $3, $4, $5)
					ON CONFLICT DO NOTHING
					"#,
					payload_json,
					job_id,
					email,
					extra,
					output_json,
				)
				.execute(&self.pg_pool)
				.await?
				.rows_affected()
			}
			Err(err) => {
				sqlx::query!(
					r#"
					INSERT INTO v1_task_result (payload, job_id, email, extra, error)
					VALUES ($1, $2, $3, $4, $5)
					ON CONFLICT DO NOTHING
					"#,
					payload_json,
					job_id,
					email,
					extra,
					err.to_string(),
				)
				.execute(&self.pg_pool)
				.await?
				.rows_affected()
			}
		};

		let inserted = rows_affected > 0;

		debug!(target: LOG_TARGET, email=?task.input.to_email, inserted=inserted, "Wrote to DB");

		Ok(StoreOutcome { inserted })
	}

	pub fn get_extra(&self) -> Option<serde_json::Value> {
		self.extra.clone()
	}
}
