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

	let (job_status, finished_at) = derive_status(total_processed, job_rec.total_records, agg_info.finished_at);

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

/// Derive the job status and finished_at timestamp from the aggregation data.
///
/// A job is `Completed` only when it has at least one record AND all records
/// have been processed. A job with `total_records == 0` (e.g. an empty
/// submission or a stale job with no task results) is treated as `Completed`
/// with no `finished_at` — it is trivially done but has nothing to report.
///
/// This avoids panicking when a historical job has no task results at all.
fn derive_status(
	total_processed: i32,
	total_records: i32,
	finished_at: Option<DateTime<Utc>>,
) -> (ValidStatus, Option<DateTime<Utc>>) {
	if total_records == 0 {
		// Empty or stale job: no records to process, trivially completed.
		return (ValidStatus::Completed, None);
	}

	if total_processed >= total_records {
		// All records processed — finished_at should be available, but
		// gracefully fall back to None instead of panicking if it isn't.
		(ValidStatus::Completed, finished_at)
	} else {
		(ValidStatus::Running, None)
	}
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
	use super::*;
	use sqlx::types::chrono::TimeZone;

	fn fixed_time() -> DateTime<Utc> {
		Utc.with_ymd_and_hms(2024, 6, 1, 12, 0, 0).unwrap()
	}

	/// Regression: a job with `total_records = 0` and no task results must
	/// NOT panic. It should return `Completed` with `finished_at = None`.
	#[test]
	fn test_empty_job_no_task_results() {
		let (status, finished_at) = derive_status(0, 0, None);
		assert_eq!(status, ValidStatus::Completed);
		assert!(finished_at.is_none());
	}

	/// A running job that has processed some but not all records.
	#[test]
	fn test_running_job_partial_results() {
		let (status, finished_at) = derive_status(3, 10, Some(fixed_time()));
		assert_eq!(status, ValidStatus::Running);
		assert!(finished_at.is_none());
	}

	/// A running job where no tasks have been processed yet.
	#[test]
	fn test_running_job_no_results_yet() {
		let (status, finished_at) = derive_status(0, 10, None);
		assert_eq!(status, ValidStatus::Running);
		assert!(finished_at.is_none());
	}

	/// A completed job with all records processed — finished_at should be set.
	#[test]
	fn test_completed_job_all_processed() {
		let ts = fixed_time();
		let (status, finished_at) = derive_status(10, 10, Some(ts));
		assert_eq!(status, ValidStatus::Completed);
		assert_eq!(finished_at, Some(ts));
	}

	/// Edge case: total_processed equals total_records but finished_at is
	/// somehow missing. Should NOT panic — return Completed with None.
	#[test]
	fn test_completed_job_missing_finished_at() {
		let (status, finished_at) = derive_status(10, 10, None);
		assert_eq!(status, ValidStatus::Completed);
		assert!(finished_at.is_none());
	}

	/// Edge case: more results than expected (e.g. duplicates). Should still
	/// be considered Completed.
	#[test]
	fn test_more_processed_than_total() {
		let ts = fixed_time();
		let (status, finished_at) = derive_status(15, 10, Some(ts));
		assert_eq!(status, ValidStatus::Completed);
		assert_eq!(finished_at, Some(ts));
	}
}
