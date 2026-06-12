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

//! This file implements the `GET /bulk/{id}` endpoint.

use std::sync::Arc;

use check_if_email_exists::LOG_TARGET;
use serde::Serialize;
use sqlx::types::chrono::{DateTime, Utc};
use sqlx::PgPool;
use warp::http::StatusCode;
use warp::Filter;

use super::with_worker_db;
use crate::config::BackendConfig;
use crate::http::ReacherResponseError;

/// NOTE: Type conversions from postgres to rust types
/// are according to the table given by
/// [sqlx here](https://docs.rs/sqlx/latest/sqlx/postgres/types/index.html)
#[derive(Debug, Serialize, PartialEq, Eq)]
enum ValidStatus {
	Running,
	Completed,
}

/// Job record stores the information about a submitted job
///
/// `job_status` field is an update on read field. It's
/// status will be derived from counting number of
/// completed email verification tasks. It will be updated
/// with the most recent status of the job.
#[derive(sqlx::FromRow, Debug, Serialize)]
struct JobRecord {
	id: i32,
	created_at: DateTime<Utc>,
	total_records: i32,
}

/// Summary of a bulk verification job status
#[derive(Debug, Serialize)]
struct ResponseSummary {
	total_safe: i32,
	total_risky: i32,
	total_invalid: i32,
	total_unknown: i32,
}

/// Complete information about a bulk verification job
#[derive(Debug, Serialize)]
struct Response {
	job_id: i32,
	created_at: DateTime<Utc>,
	finished_at: Option<DateTime<Utc>>,
	total_records: i32,
	total_processed: i32,
	summary: ResponseSummary,
	job_status: ValidStatus,
}

/// Derive the job status and finish time from the aggregated task-result counts.
///
/// A job is `Running` until the number of processed tasks reaches
/// `total_records`, after which it is `Completed`. `finished_at` is the creation
/// time of the most recent task result. It is only reported for a completed job
/// and is `None` when the job has no task results at all (for example an empty
/// historical job with `total_records == 0`), so this never assumes that a task
/// result exists.
fn derive_job_status(
	total_processed: i32,
	total_records: i32,
	last_result_at: Option<DateTime<Utc>>,
) -> (ValidStatus, Option<DateTime<Utc>>) {
	if total_processed < total_records {
		(ValidStatus::Running, None)
	} else {
		(ValidStatus::Completed, last_result_at)
	}
}

async fn http_handler(job_id: i32, conn_pool: PgPool) -> Result<impl warp::Reply, warp::Rejection> {
	let job_rec = sqlx::query_as!(
		JobRecord,
		r#"
		SELECT id, created_at, total_records FROM v1_bulk_job
		WHERE id = $1
		LIMIT 1
		"#,
		job_id
	)
	.fetch_one(&conn_pool)
	.await
	.map_err(|e| ReacherResponseError::new(StatusCode::BAD_REQUEST, e))?;

	let agg_info = sqlx::query!(
		r#"
		SELECT
			COUNT(*) as total_processed,
			COUNT(CASE WHEN result ->> 'is_reachable' LIKE 'safe' THEN 1 END) as safe_count,
			COUNT(CASE WHEN result ->> 'is_reachable' LIKE 'risky' THEN 1 END) as risky_count,
			COUNT(CASE WHEN result ->> 'is_reachable' LIKE 'invalid' THEN 1 END) as invalid_count,
			COUNT(CASE WHEN result ->> 'is_reachable' LIKE 'unknown' THEN 1 END) as unknown_count,
			(SELECT created_at FROM v1_task_result WHERE job_id = $1 ORDER BY created_at DESC LIMIT 1) as finished_at
		FROM v1_task_result
		WHERE job_id = $1
		"#,
		job_id
	)
	.fetch_one(&conn_pool)
	.await
	.map_err(ReacherResponseError::from)?;

	let total_processed = agg_info
		.total_processed
		.expect("sql COUNT() returns an int. qed.") as i32;

	let (job_status, finished_at) =
		derive_job_status(total_processed, job_rec.total_records, agg_info.finished_at);

	Ok(warp::reply::json(&Response {
		job_id: job_rec.id,
		created_at: job_rec.created_at,
		finished_at,
		total_records: job_rec.total_records,
		total_processed,
		summary: ResponseSummary {
			total_safe: agg_info.safe_count.expect("sql COUNT returns an int. qed.") as i32,
			total_risky: agg_info
				.risky_count
				.expect("sql COUNT returns an int. qed.") as i32,
			total_invalid: agg_info
				.invalid_count
				.expect("sql COUNT returns an int. qed.") as i32,
			total_unknown: agg_info
				.unknown_count
				.expect("sql COUNT returns an int. qed.") as i32,
		},
		job_status,
	}))
}

pub fn v1_get_bulk_job_progress(
	config: Arc<BackendConfig>,
) -> impl Filter<Extract = (impl warp::Reply,), Error = warp::Rejection> + Clone {
	warp::path!("v1" / "bulk" / i32)
		.and(warp::get())
		.and(with_worker_db(config))
		.and_then(http_handler)
		// View access logs by setting `RUST_LOG=reacher`.
		.with(warp::log(LOG_TARGET))
}

#[cfg(test)]
mod tests {
	use super::{derive_job_status, ValidStatus};
	use sqlx::types::chrono::Utc;

	/// Regression test: a job record that exists but has no task results (for
	/// example an empty historical job with `total_records == 0`) used to panic
	/// because the code assumed there was "always at least one task in the job"
	/// and called `.expect()` on the missing `finished_at`. It must now report a
	/// stable, completed-with-no-finish-time response instead.
	#[test]
	fn empty_job_with_no_results_does_not_panic() {
		let (status, finished_at) = derive_job_status(0, 0, None);

		assert_eq!(status, ValidStatus::Completed);
		assert_eq!(finished_at, None);
	}

	/// A job that has been submitted but has no results processed yet is still
	/// running, and exposes no finish time.
	#[test]
	fn submitted_job_with_no_results_is_running() {
		let (status, finished_at) = derive_job_status(0, 5, None);

		assert_eq!(status, ValidStatus::Running);
		assert_eq!(finished_at, None);
	}

	/// A partially processed job is running, and `finished_at` is suppressed even
	/// though some task results (and therefore a `last_result_at`) already exist.
	/// This preserves the existing running-job field semantics.
	#[test]
	fn partially_processed_job_is_running_without_finish_time() {
		let last_result_at = Utc::now();

		let (status, finished_at) = derive_job_status(3, 5, Some(last_result_at));

		assert_eq!(status, ValidStatus::Running);
		assert_eq!(finished_at, None);
	}

	/// A fully processed job is completed and reports the timestamp of the most
	/// recent task result, preserving the existing completed-job field semantics.
	#[test]
	fn fully_processed_job_is_completed_with_finish_time() {
		let last_result_at = Utc::now();

		let (status, finished_at) = derive_job_status(5, 5, Some(last_result_at));

		assert_eq!(status, ValidStatus::Completed);
		assert_eq!(finished_at, Some(last_result_at));
	}

	/// Defensive: even if a job is considered completed but somehow has no
	/// `last_result_at`, it returns `None` rather than panicking.
	#[test]
	fn completed_job_without_finish_time_does_not_panic() {
		let (status, finished_at) = derive_job_status(5, 5, None);

		assert_eq!(status, ValidStatus::Completed);
		assert_eq!(finished_at, None);
	}
}
