//! Parameter validation for `GET /api/history`.
//!
//! The endpoint used to forward `limit` / `offset` / `sort_by` /
//! `sort_dir` straight into SQL:
//!
//! - an oversized `limit` ran an unbounded scan of `tunnel_log`,
//! - a negative `limit` / `offset` reached PostgreSQL as an illegal
//!   `LIMIT -1` / `OFFSET -1` and surfaced as a 500,
//! - an unknown `sort_by` / `sort_dir` silently fell back to the default
//!   order, so the result set was sorted differently than the caller
//!   asked for.
//!
//! These tests pin the hardened contract: bad input is a `400` with a
//! descriptive message (never a 500, never a slow scan, never a silent
//! re-sort), and valid input still returns `{ entries, total }`.

#[path = "../common/mod.rs"]
mod common;

use common::*;

/// `GET /api/history?<query>` with the admin token.
async fn history(server: &TestServer, http: &reqwest::Client, query: &str) -> reqwest::Response {
    let base = format!("http://127.0.0.1:{}", server.dashboard_port);
    http.get(format!("{base}/api/history?{query}"))
        .header("Authorization", format!("Bearer {}", server.admin_token))
        .send()
        .await
        .expect("history request")
}

// ── happy paths ─────────────────────────────────────────────────────────────

#[tokio::test]
async fn valid_params_return_200_with_shape() {
    init_tracing();
    let server = TestServer::start().await;
    let http = insecure_http_client();

    let resp = history(
        &server,
        &http,
        "limit=25&offset=0&sort_by=started&sort_dir=desc",
    )
    .await;
    assert_eq!(resp.status(), 200);
    let body: serde_json::Value = resp.json().await.unwrap();
    assert!(body["entries"].is_array(), "entries must be an array");
    assert!(
        body["total"].is_i64() || body["total"].is_u64(),
        "total must be a number"
    );
}

#[tokio::test]
async fn defaults_apply_when_params_omitted() {
    init_tracing();
    let server = TestServer::start().await;
    let http = insecure_http_client();

    // No query params — the server-side defaults (limit=50, offset=0,
    // sort_by=started, sort_dir=desc) are all valid and the request
    // succeeds.
    let resp = history(&server, &http, "").await;
    assert_eq!(resp.status(), 200);
}

#[tokio::test]
async fn all_allowed_sort_combinations_accepted() {
    init_tracing();
    let server = TestServer::start().await;
    let http = insecure_http_client();

    for sort_by in ["started", "duration", "protocol"] {
        for sort_dir in ["asc", "desc"] {
            let resp = history(
                &server,
                &http,
                &format!("sort_by={sort_by}&sort_dir={sort_dir}"),
            )
            .await;
            assert_eq!(
                resp.status(),
                200,
                "sort_by={sort_by} sort_dir={sort_dir} should be accepted"
            );
        }
    }
}

// ── limit validation ────────────────────────────────────────────────────────

#[tokio::test]
async fn out_of_range_limit_rejected_with_message() {
    init_tracing();
    let server = TestServer::start().await;
    let http = insecure_http_client();

    // Zero and negative are illegal; 100000 would have run an unbounded
    // scan. All three hit the validator → 400 with a "limit" message.
    for bad in ["limit=0", "limit=-1", "limit=100000"] {
        let resp = history(&server, &http, bad).await;
        assert_eq!(resp.status(), 400, "{bad} must be rejected with 400");
        let body: serde_json::Value = resp.json().await.unwrap();
        assert!(
            body["error"].as_str().unwrap_or_default().contains("limit"),
            "{bad} error should mention limit"
        );
    }
}

#[tokio::test]
async fn non_numeric_limit_rejected() {
    init_tracing();
    let server = TestServer::start().await;
    let http = insecure_http_client();

    // A non-numeric value fails query deserialization at the extractor
    // layer — still a 400, never a 500.
    let resp = history(&server, &http, "limit=abc").await;
    assert_eq!(resp.status(), 400);
}

// ── offset validation ───────────────────────────────────────────────────────

#[tokio::test]
async fn offset_validation() {
    init_tracing();
    let server = TestServer::start().await;
    let http = insecure_http_client();

    // Negative offset used to reach PostgreSQL as `OFFSET -1` → 500.
    let resp = history(&server, &http, "offset=-1").await;
    assert_eq!(resp.status(), 400);
    let body: serde_json::Value = resp.json().await.unwrap();
    assert!(
        body["error"]
            .as_str()
            .unwrap_or_default()
            .contains("offset"),
        "error should mention offset"
    );

    // A large but non-negative offset is legal — it just pages past the
    // end and returns no rows.
    let resp = history(&server, &http, "offset=999999").await;
    assert_eq!(resp.status(), 200);
}

// ── sort validation ─────────────────────────────────────────────────────────

#[tokio::test]
async fn unknown_sort_params_rejected() {
    init_tracing();
    let server = TestServer::start().await;
    let http = insecure_http_client();

    // Previously these silently fell back to "started" / "DESC". Now each
    // is an explicit 400 so the sort order is never a surprise.
    let resp = history(&server, &http, "sort_by=bogus").await;
    assert_eq!(resp.status(), 400);
    let body: serde_json::Value = resp.json().await.unwrap();
    assert!(
        body["error"]
            .as_str()
            .unwrap_or_default()
            .contains("sort_by"),
        "error should mention sort_by"
    );

    let resp = history(&server, &http, "sort_dir=sideways").await;
    assert_eq!(resp.status(), 400);
    let body: serde_json::Value = resp.json().await.unwrap();
    assert!(
        body["error"]
            .as_str()
            .unwrap_or_default()
            .contains("sort_dir"),
        "error should mention sort_dir"
    );
}

// ── auth precedes validation ────────────────────────────────────────────────

#[tokio::test]
async fn missing_token_is_unauthorized_even_with_bad_params() {
    init_tracing();
    let server = TestServer::start().await;
    let http = insecure_http_client();
    let base = format!("http://127.0.0.1:{}", server.dashboard_port);

    // Auth is the first gate: a bad-param request with no token is a 401,
    // not a 400 — we don't expose validation behaviour to anonymous
    // callers.
    let resp = http
        .get(format!("{base}/api/history?limit=-1"))
        .send()
        .await
        .expect("no-auth history");
    assert_eq!(resp.status(), 401);
}
