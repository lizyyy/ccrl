//! Tests for `/api/history` query parameter validation.
//!
//! The handler must reject invalid `limit`, `offset`, `sort_by`, `sort_dir`,
//! and `protocol` values with a `400 Bad Request` instead of silently falling
//! through to PostgreSQL with unpredictable behaviour.

#[path = "../common/mod.rs"]
mod common;

use common::*;
use uuid::Uuid;

// ── helpers ──────────────────────────────────────────────────────────────────

/// Convenience: send an authenticated GET to `/api/history` with the given
/// query string and return the status code + parsed JSON body.
async fn history_get(
    base: &str,
    http: &reqwest::Client,
    admin_token: &str,
    query: &str,
) -> (u16, serde_json::Value) {
    let url = if query.is_empty() {
        format!("{base}/api/history")
    } else {
        format!("{base}/api/history?{query}")
    };
    let resp = http
        .get(&url)
        .header("Authorization", format!("Bearer {admin_token}"))
        .send()
        .await
        .expect("history request");
    let status = resp.status().as_u16();
    let body: serde_json::Value = resp.json().await.unwrap_or(serde_json::Value::Null);
    (status, body)
}

// ── limit validation ─────────────────────────────────────────────────────────

#[tokio::test]
async fn history_default_params_returns_200() {
    init_tracing();
    let server = TestServer::start().await;
    let http = insecure_http_client();
    let base = format!("http://127.0.0.1:{}", server.dashboard_port);

    let (status, body) = history_get(&base, &http, &server.admin_token, "").await;
    assert_eq!(status, 200);
    assert!(body.get("entries").is_some(), "response must have entries");
    assert!(body.get("total").is_some(), "response must have total");
}

#[tokio::test]
async fn history_limit_zero_returns_400() {
    init_tracing();
    let server = TestServer::start().await;
    let http = insecure_http_client();
    let base = format!("http://127.0.0.1:{}", server.dashboard_port);

    let (status, body) = history_get(&base, &http, &server.admin_token, "limit=0").await;
    assert_eq!(status, 400, "limit=0 must be rejected");
    let err = body["error"].as_str().unwrap_or("");
    assert!(
        err.contains("limit"),
        "error message must mention limit, got: {err}"
    );
}

#[tokio::test]
async fn history_limit_negative_returns_400() {
    init_tracing();
    let server = TestServer::start().await;
    let http = insecure_http_client();
    let base = format!("http://127.0.0.1:{}", server.dashboard_port);

    let (status, body) = history_get(&base, &http, &server.admin_token, "limit=-1").await;
    assert_eq!(status, 400, "negative limit must be rejected");
    assert!(body["error"].as_str().unwrap_or("").contains("limit"));
}

#[tokio::test]
async fn history_limit_exceeds_max_returns_400() {
    init_tracing();
    let server = TestServer::start().await;
    let http = insecure_http_client();
    let base = format!("http://127.0.0.1:{}", server.dashboard_port);

    let (status, body) = history_get(&base, &http, &server.admin_token, "limit=501").await;
    assert_eq!(status, 400, "limit=501 must be rejected (max 500)");
    assert!(
        body["error"].as_str().unwrap_or("").contains("500"),
        "error message must mention the max (500)"
    );
}

#[tokio::test]
async fn history_limit_at_max_returns_200() {
    init_tracing();
    let server = TestServer::start().await;
    let http = insecure_http_client();
    let base = format!("http://127.0.0.1:{}", server.dashboard_port);

    let (status, _) = history_get(&base, &http, &server.admin_token, "limit=500").await;
    assert_eq!(status, 200, "limit=500 (max) must be accepted");
}

#[tokio::test]
async fn history_limit_one_returns_200() {
    init_tracing();
    let server = TestServer::start().await;
    let http = insecure_http_client();
    let base = format!("http://127.0.0.1:{}", server.dashboard_port);

    // Register a tunnel so there's at least one entry.
    let mut client = TestClient::connect(&server).await.expect("auth");
    client
        .register_http_tunnel(Some(&format!("lim1-{}", Uuid::new_v4())))
        .await
        .expect("register");

    let (status, body) = history_get(&base, &http, &server.admin_token, "limit=1").await;
    assert_eq!(status, 200, "limit=1 must be accepted");
    let entries = body["entries"].as_array().unwrap();
    assert!(
        entries.len() <= 1,
        "limit=1 must return at most 1 entry, got {}",
        entries.len()
    );
}

// ── offset validation ────────────────────────────────────────────────────────

#[tokio::test]
async fn history_offset_negative_returns_400() {
    init_tracing();
    let server = TestServer::start().await;
    let http = insecure_http_client();
    let base = format!("http://127.0.0.1:{}", server.dashboard_port);

    let (status, body) = history_get(&base, &http, &server.admin_token, "offset=-1").await;
    assert_eq!(status, 400, "negative offset must be rejected");
    assert!(body["error"].as_str().unwrap_or("").contains("offset"));
}

#[tokio::test]
async fn history_offset_zero_returns_200() {
    init_tracing();
    let server = TestServer::start().await;
    let http = insecure_http_client();
    let base = format!("http://127.0.0.1:{}", server.dashboard_port);

    let (status, _) = history_get(&base, &http, &server.admin_token, "offset=0").await;
    assert_eq!(status, 200, "offset=0 must be accepted");
}

#[tokio::test]
async fn history_offset_large_returns_200() {
    init_tracing();
    let server = TestServer::start().await;
    let http = insecure_http_client();
    let base = format!("http://127.0.0.1:{}", server.dashboard_port);

    // Large offset is valid — just returns empty results.
    let (status, body) = history_get(&base, &http, &server.admin_token, "offset=999999").await;
    assert_eq!(status, 200, "large offset must be accepted");
    let entries = body["entries"].as_array().unwrap();
    assert!(
        entries.is_empty(),
        "huge offset should yield no entries, got {}",
        entries.len()
    );
}

// ── sort_by validation ───────────────────────────────────────────────────────

#[tokio::test]
async fn history_sort_by_valid_values_return_200() {
    init_tracing();
    let server = TestServer::start().await;
    let http = insecure_http_client();
    let base = format!("http://127.0.0.1:{}", server.dashboard_port);

    for sort_by in &["started", "duration", "protocol"] {
        let (status, _) = history_get(
            &base,
            &http,
            &server.admin_token,
            &format!("sort_by={sort_by}"),
        )
        .await;
        assert_eq!(status, 200, "sort_by={sort_by} must be accepted");
    }
}

#[tokio::test]
async fn history_sort_by_case_insensitive() {
    init_tracing();
    let server = TestServer::start().await;
    let http = insecure_http_client();
    let base = format!("http://127.0.0.1:{}", server.dashboard_port);

    let (status, _) = history_get(&base, &http, &server.admin_token, "sort_by=STARTED").await;
    assert_eq!(status, 200, "sort_by must be case-insensitive");
}

#[tokio::test]
async fn history_sort_by_invalid_returns_400() {
    init_tracing();
    let server = TestServer::start().await;
    let http = insecure_http_client();
    let base = format!("http://127.0.0.1:{}", server.dashboard_port);

    let (status, body) = history_get(&base, &http, &server.admin_token, "sort_by=banana").await;
    assert_eq!(status, 400, "sort_by=banana must be rejected");
    assert!(
        body["error"].as_str().unwrap_or("").contains("sort_by"),
        "error must mention sort_by"
    );
}

// ── sort_dir validation ──────────────────────────────────────────────────────

#[tokio::test]
async fn history_sort_dir_valid_values_return_200() {
    init_tracing();
    let server = TestServer::start().await;
    let http = insecure_http_client();
    let base = format!("http://127.0.0.1:{}", server.dashboard_port);

    for sort_dir in &["asc", "desc"] {
        let (status, _) = history_get(
            &base,
            &http,
            &server.admin_token,
            &format!("sort_dir={sort_dir}"),
        )
        .await;
        assert_eq!(status, 200, "sort_dir={sort_dir} must be accepted");
    }
}

#[tokio::test]
async fn history_sort_dir_case_insensitive() {
    init_tracing();
    let server = TestServer::start().await;
    let http = insecure_http_client();
    let base = format!("http://127.0.0.1:{}", server.dashboard_port);

    let (status, _) = history_get(&base, &http, &server.admin_token, "sort_dir=DESC").await;
    assert_eq!(status, 200, "sort_dir must be case-insensitive");
}

#[tokio::test]
async fn history_sort_dir_invalid_returns_400() {
    init_tracing();
    let server = TestServer::start().await;
    let http = insecure_http_client();
    let base = format!("http://127.0.0.1:{}", server.dashboard_port);

    let (status, body) = history_get(&base, &http, &server.admin_token, "sort_dir=sideways").await;
    assert_eq!(status, 400, "sort_dir=sideways must be rejected");
    assert!(
        body["error"].as_str().unwrap_or("").contains("sort_dir"),
        "error must mention sort_dir"
    );
}

// ── protocol validation ──────────────────────────────────────────────────────

#[tokio::test]
async fn history_protocol_valid_values_return_200() {
    init_tracing();
    let server = TestServer::start().await;
    let http = insecure_http_client();
    let base = format!("http://127.0.0.1:{}", server.dashboard_port);

    for proto in &["http", "https", "tcp", "udp", "p2p"] {
        let (status, _) = history_get(
            &base,
            &http,
            &server.admin_token,
            &format!("protocol={proto}"),
        )
        .await;
        assert_eq!(status, 200, "protocol={proto} must be accepted");
    }
}

#[tokio::test]
async fn history_protocol_case_insensitive() {
    init_tracing();
    let server = TestServer::start().await;
    let http = insecure_http_client();
    let base = format!("http://127.0.0.1:{}", server.dashboard_port);

    let (status, _) = history_get(&base, &http, &server.admin_token, "protocol=HTTP").await;
    assert_eq!(status, 200, "protocol must be case-insensitive");
}

#[tokio::test]
async fn history_protocol_invalid_returns_400() {
    init_tracing();
    let server = TestServer::start().await;
    let http = insecure_http_client();
    let base = format!("http://127.0.0.1:{}", server.dashboard_port);

    let (status, body) = history_get(&base, &http, &server.admin_token, "protocol=ftp").await;
    assert_eq!(status, 400, "protocol=ftp must be rejected");
    assert!(
        body["error"].as_str().unwrap_or("").contains("protocol"),
        "error must mention protocol"
    );
}

// ── combined parameters ──────────────────────────────────────────────────────

#[tokio::test]
async fn history_combined_valid_params_return_200() {
    init_tracing();
    let server = TestServer::start().await;
    let http = insecure_http_client();
    let base = format!("http://127.0.0.1:{}", server.dashboard_port);

    let (status, body) = history_get(
        &base,
        &http,
        &server.admin_token,
        "limit=10&offset=0&sort_by=duration&sort_dir=asc&protocol=http",
    )
    .await;
    assert_eq!(status, 200, "combined valid params must succeed");
    assert!(body.get("entries").is_some());
    assert!(body.get("total").is_some());
}

#[tokio::test]
async fn history_one_bad_param_in_combo_returns_400() {
    init_tracing();
    let server = TestServer::start().await;
    let http = insecure_http_client();
    let base = format!("http://127.0.0.1:{}", server.dashboard_port);

    // Everything valid except limit=0.
    let (status, _) = history_get(
        &base,
        &http,
        &server.admin_token,
        "limit=0&offset=0&sort_by=started&sort_dir=desc",
    )
    .await;
    assert_eq!(status, 400, "one bad param in a combo must still 400");
}

// ── non-integer types are rejected by serde ──────────────────────────────────

#[tokio::test]
async fn history_limit_non_integer_returns_400() {
    init_tracing();
    let server = TestServer::start().await;
    let http = insecure_http_client();
    let base = format!("http://127.0.0.1:{}", server.dashboard_port);

    // Serde rejects non-integer at deserialization → axum returns 400 via
    // Query rejection before the handler even runs.
    let resp = http
        .get(format!("{base}/api/history?limit=abc"))
        .header("Authorization", format!("Bearer {}", server.admin_token))
        .send()
        .await
        .expect("non-integer limit");
    assert_eq!(
        resp.status().as_u16(),
        400,
        "non-integer limit must yield 400"
    );
}
