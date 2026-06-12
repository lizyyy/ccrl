//! Authentication integration tests.
//!
//! Tests the full control-plane auth handshake:
//! - Invalid token → `AuthError`
//! - Valid (admin) token → `AuthOk`
//! - `require_auth = false` → any token accepted
//! - Token "revocation" via config change (restart server)
//! - DB token `status`/`expires_at` enforced at the handshake and on the
//!   dashboard API (active / suspended / expired / unlimited)
//!
//! # DB-token auth
//! The session handler accepts both `config.auth.admin_token` and tokens in
//! the `tokens` table. DB tokens are validated against their `status` and
//! `expires_at` columns at the handshake, and the dashboard API enforces the
//! same rule via `Token::auth_rejection_reason` — see the `db_token_*` and
//! `dashboard_*` tests below.

#[path = "../common/mod.rs"]
mod common;

use common::*;
use uuid::Uuid;

// ── 1. Invalid token is rejected ─────────────────────────────────────────────

#[tokio::test]
async fn invalid_token_returns_auth_error() {
    init_tracing();
    let server = TestServer::start().await; // require_auth = true

    let err = TestClient::connect_expect_auth_error(&server, "not-the-right-token")
        .await
        .expect("should receive AuthError frame");

    assert!(
        !err.is_empty(),
        "AuthError message should not be empty; got: {err}"
    );
}

// ── 2. Valid (admin) token succeeds ─────────────────────────────────────────

#[tokio::test]
async fn valid_token_returns_auth_ok() {
    init_tracing();
    let server = TestServer::start().await;

    let client = TestClient::connect(&server)
        .await
        .expect("auth should succeed");

    assert!(
        client.session_id.is_some(),
        "session_id must be set after AuthOk"
    );
}

// ── 3. require_auth = false accepts any token ─────────────────────────────────

#[tokio::test]
async fn require_auth_false_accepts_any_token() {
    init_tracing();
    let server = TestServer::start_with(false, "ignored-admin-token").await;

    // Should succeed with a completely random token.
    let client = TestClient::connect_with_token(&server, "totally-random-token-12345")
        .await
        .expect("auth should succeed with require_auth=false");

    assert!(client.session_id.is_some());
}

// ── 4. Token "revocation" — different admin_token rejects old credential ──────

/// When the server is (re)started with a different admin_token, old credentials
/// are rejected.  This simulates revoking access by rotating the server secret.
#[tokio::test]
async fn rotated_admin_token_rejects_old_credential() {
    init_tracing();

    // First server accepts "secret-v1".
    let server_v1 = TestServer::start_with(true, "secret-v1").await;
    let client = TestClient::connect_with_token(&server_v1, "secret-v1")
        .await
        .expect("v1 token should work");
    assert!(client.session_id.is_some());

    // Stop first server.
    drop(server_v1);
    // Small grace period for sockets to be released.
    tokio::time::sleep(std::time::Duration::from_millis(50)).await;

    // Second server uses "secret-v2" — old credential is rejected.
    let server_v2 = TestServer::start_with(true, "secret-v2").await;

    let err = TestClient::connect_expect_auth_error(&server_v2, "secret-v1")
        .await
        .expect("should receive AuthError for old token");

    assert!(!err.is_empty(), "should report an auth error; got: {err}");
}

// ── 5. Two concurrent sessions from same server ───────────────────────────────

#[tokio::test]
async fn two_concurrent_sessions_are_independent() {
    init_tracing();
    let server = TestServer::start().await;

    let client1 = TestClient::connect(&server).await.expect("client1 auth");
    let client2 = TestClient::connect(&server).await.expect("client2 auth");

    let id1 = client1.session_id.unwrap();
    let id2 = client2.session_id.unwrap();

    assert_ne!(id1, id2, "each session must have a unique ID");
    assert_eq!(server.core.sessions.len(), 2);
}

// ── 6. Dashboard token API integration ───────────────────────────────────────
//
// Demonstrates round-trip token management through the HTTP dashboard API.
// Auth via the control WS still only checks admin_token; this test validates
// the dashboard API itself (create / list / delete).

#[tokio::test]
async fn dashboard_token_crud_works() {
    init_tracing();
    let server = TestServer::start().await;
    let base = format!("http://127.0.0.1:{}", server.dashboard_port);
    let client = insecure_http_client();
    let auth = format!("Bearer {}", server.admin_token);

    // Create a token.
    let resp = client
        .post(format!("{base}/api/tokens"))
        .header("Authorization", &auth)
        .json(&serde_json::json!({ "label": "test-token" }))
        .send()
        .await
        .expect("create token request");

    assert_eq!(resp.status(), 201, "POST /api/tokens should return 201");
    let body: serde_json::Value = resp.json().await.expect("JSON body");
    let token_id = body["id"].as_str().expect("id field").to_string();

    // List tokens — should include the new one.
    let resp = client
        .get(format!("{base}/api/tokens"))
        .header("Authorization", &auth)
        .send()
        .await
        .expect("list tokens");

    assert_eq!(resp.status(), 200);
    let list: serde_json::Value = resp.json().await.expect("JSON body");
    let ids: Vec<&str> = list
        .as_array()
        .unwrap()
        .iter()
        .filter_map(|t| t["id"].as_str())
        .collect();
    assert!(
        ids.contains(&token_id.as_str()),
        "new token must appear in list"
    );

    // Delete the token.
    let resp = client
        .delete(format!("{base}/api/tokens/{token_id}"))
        .header("Authorization", &auth)
        .send()
        .await
        .expect("delete token");

    assert!(
        resp.status() == 200 || resp.status() == 204,
        "DELETE should return 200 or 204; got {}",
        resp.status()
    );

    // Confirm it's gone.
    let resp = client
        .get(format!("{base}/api/tokens"))
        .header("Authorization", &auth)
        .send()
        .await
        .expect("list tokens after delete");

    let list: serde_json::Value = resp.json().await.expect("JSON body");
    let ids_after: Vec<&str> = list
        .as_array()
        .unwrap()
        .iter()
        .filter_map(|t| t["id"].as_str())
        .collect();
    assert!(
        !ids_after.contains(&token_id.as_str()),
        "deleted token must not appear in list"
    );
}

// ── DB-token status/expiry enforcement ────────────────────────────────────────
//
// These exercise the auth path against real `tokens` rows (the harness's
// `TestClient` connects over the production handshake; the dashboard tests hit
// the real HTTP API), covering the four states the columns encode:
// active / suspended / expired / unlimited.

/// Insert a token row with explicit lifecycle fields and return `(id, raw)`.
///
/// `expires_past = true` sets `expires_at` one hour in the past — expressed in
/// SQL so the test crate needs no chrono dependency; `false` leaves it NULL.
async fn insert_token(
    db: &rustunnel_server::db::Db,
    status: &str,
    expires_past: bool,
    unlimited: bool,
) -> (String, String) {
    let raw = format!("rt_test_{}", Uuid::new_v4());
    let hash = rustunnel_server::db::hash_token(&raw);
    let id = Uuid::new_v4().to_string();
    // `expires` is selected from fixed literals (never user input), so this
    // format! carries no SQL-injection risk.
    let expires = if expires_past {
        "now() - interval '1 hour'"
    } else {
        "NULL"
    };
    let sql = format!(
        "INSERT INTO tokens (id, token_hash, label, created_at, status, expires_at, unlimited) \
         VALUES ($1, $2, $3, now(), $4, {expires}, $5)"
    );
    sqlx::query(&sql)
        .bind(&id)
        .bind(&hash)
        .bind("auth-test")
        .bind(status)
        .bind(unlimited)
        .execute(&db.pg)
        .await
        .expect("insert token");
    (id, raw)
}

/// Remove a token row so a flaky run on the shared CI DB doesn't leak state.
async fn delete_token(db: &rustunnel_server::db::Db, id: &str) {
    let _ = sqlx::query("DELETE FROM tokens WHERE id = $1")
        .bind(id)
        .execute(&db.pg)
        .await;
}

// ── Control plane ─────────────────────────────────────────────────────────────

#[tokio::test]
async fn db_token_active_authenticates() {
    init_tracing();
    let server = TestServer::start().await; // require_auth = true
    let (id, raw) = insert_token(&server.db, "active", false, false).await;

    let client = TestClient::connect_with_token(&server, &raw)
        .await
        .expect("active DB token should authenticate");
    assert!(client.session_id.is_some());

    delete_token(&server.db, &id).await;
}

#[tokio::test]
async fn db_token_suspended_is_rejected() {
    init_tracing();
    let server = TestServer::start().await;
    let (id, raw) = insert_token(&server.db, "suspended", false, false).await;

    let err = TestClient::connect_expect_auth_error(&server, &raw)
        .await
        .expect("suspended DB token must be rejected at auth");
    assert!(
        err.to_lowercase().contains("suspend") || err.to_lowercase().contains("revoke"),
        "AuthError should explain the token is suspended/revoked; got: {err}"
    );

    delete_token(&server.db, &id).await;
}

#[tokio::test]
async fn db_token_expired_is_rejected() {
    init_tracing();
    let server = TestServer::start().await;
    let (id, raw) = insert_token(&server.db, "active", true, false).await;

    let err = TestClient::connect_expect_auth_error(&server, &raw)
        .await
        .expect("expired DB token must be rejected at auth");
    assert!(
        err.to_lowercase().contains("expire"),
        "AuthError should explain the token expired; got: {err}"
    );

    delete_token(&server.db, &id).await;
}

#[tokio::test]
async fn db_token_unlimited_bypasses_expiry() {
    init_tracing();
    let server = TestServer::start().await;
    // Expired *and* unlimited → `unlimited` wins, so auth still succeeds.
    let (id, raw) = insert_token(&server.db, "active", true, true).await;

    let client = TestClient::connect_with_token(&server, &raw)
        .await
        .expect("unlimited token should bypass expiry and authenticate");
    assert!(client.session_id.is_some());

    delete_token(&server.db, &id).await;
}

// ── Dashboard API ─────────────────────────────────────────────────────────────

/// The dashboard API must apply the same `status`/`expires_at` rule as the
/// control plane: a token that is suspended or expired is `401`, while active
/// and (expiry-bypassing) unlimited tokens are accepted.
#[tokio::test]
async fn dashboard_enforces_token_status_and_expiry() {
    init_tracing();
    let server = TestServer::start().await;
    let base = format!("http://127.0.0.1:{}", server.dashboard_port);
    let http = insecure_http_client();

    let (active_id, active_raw) = insert_token(&server.db, "active", false, false).await;
    let (suspended_id, suspended_raw) = insert_token(&server.db, "suspended", false, false).await;
    let (expired_id, expired_raw) = insert_token(&server.db, "active", true, false).await;
    let (unlimited_id, unlimited_raw) = insert_token(&server.db, "active", true, true).await;

    // active → 200 (scoped to its own — empty — tunnel list)
    let resp = http
        .get(format!("{base}/api/tunnels"))
        .header("Authorization", format!("Bearer {active_raw}"))
        .send()
        .await
        .expect("active request");
    assert_eq!(resp.status(), 200, "active token must be accepted");

    // suspended → 401
    let resp = http
        .get(format!("{base}/api/tunnels"))
        .header("Authorization", format!("Bearer {suspended_raw}"))
        .send()
        .await
        .expect("suspended request");
    assert_eq!(resp.status(), 401, "suspended token must be rejected");

    // expired → 401
    let resp = http
        .get(format!("{base}/api/tunnels"))
        .header("Authorization", format!("Bearer {expired_raw}"))
        .send()
        .await
        .expect("expired request");
    assert_eq!(resp.status(), 401, "expired token must be rejected");

    // unlimited bypasses expiry → 200
    let resp = http
        .get(format!("{base}/api/tunnels"))
        .header("Authorization", format!("Bearer {unlimited_raw}"))
        .send()
        .await
        .expect("unlimited request");
    assert_eq!(resp.status(), 200, "unlimited token must bypass expiry");

    delete_token(&server.db, &active_id).await;
    delete_token(&server.db, &suspended_id).await;
    delete_token(&server.db, &expired_id).await;
    delete_token(&server.db, &unlimited_id).await;
}
