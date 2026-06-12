//! System token integration tests.
//!
//! System tokens (`tokens.system = true`) are used for synthetic monitoring
//! and must be treated differently from regular tokens:
//!
//! - They bypass per-session and per-user tunnel limits.
//! - Their tunnel registrations are excluded from usage stats (platform usage).
//! - They are hidden from tunnel history by default.
//! - They are visible in token listings with the `system` flag set.
//! - Only admin callers can create them via the dashboard API.

#[path = "../common/mod.rs"]
mod common;

use common::*;
use uuid::Uuid;

/// Create a system token directly in the DB and return `(token_id, raw_token)`.
async fn insert_system_token(db: &rustunnel_server::db::Db, label: &str) -> (String, String) {
    let raw = format!("rt_sys_{}", Uuid::new_v4());
    let hash = rustunnel_server::db::hash_token(&raw);
    let id = Uuid::new_v4().to_string();
    sqlx::query(
        "INSERT INTO tokens (id, token_hash, label, created_at, system, unlimited, status) \
         VALUES ($1, $2, $3, now(), true, true, 'active')",
    )
    .bind(&id)
    .bind(&hash)
    .bind(label)
    .execute(&db.pg)
    .await
    .expect("insert system token");
    (id, raw)
}

/// Create a regular token directly in the DB and return `(token_id, raw_token)`.
async fn insert_regular_token(
    db: &rustunnel_server::db::Db,
    label: &str,
    user_id: Option<Uuid>,
) -> (String, String) {
    let raw = format!("rt_test_{}", Uuid::new_v4());
    let hash = rustunnel_server::db::hash_token(&raw);
    let id = Uuid::new_v4().to_string();
    sqlx::query(
        "INSERT INTO tokens (id, token_hash, label, created_at, user_id, system, unlimited, status) \
         VALUES ($1, $2, $3, now(), $4, false, false, 'active')",
    )
    .bind(&id)
    .bind(&hash)
    .bind(label)
    .bind(user_id)
    .execute(&db.pg)
    .await
    .expect("insert regular token");
    (id, raw)
}

/// Clean up test data.
async fn cleanup_token(db: &rustunnel_server::db::Db, token_id: &str) {
    // First remove tunnel_log rows referencing this token.
    let _ = sqlx::query("DELETE FROM tunnel_log WHERE token_id = $1")
        .bind(token_id)
        .execute(&db.pg)
        .await;
    let _ = sqlx::query("DELETE FROM tokens WHERE id = $1")
        .bind(token_id)
        .execute(&db.pg)
        .await;
}

// ── 1. System token creation via DB produces correct flag ──────────────────────

#[tokio::test]
async fn system_token_has_system_flag_in_db() {
    init_tracing();
    let server = TestServer::start().await;

    let (token_id, _raw) = insert_system_token(&server.db, "synthetic-monitor").await;

    // Verify the token was created with system = true.
    let row: (bool,) = sqlx::query_as("SELECT system FROM tokens WHERE id = $1")
        .bind(&token_id)
        .fetch_one(&server.db.pg)
        .await
        .expect("fetch token");

    assert!(row.0, "system token must have system = true");

    cleanup_token(&server.db, &token_id).await;
}

// ── 2. System token appears in token listings with system flag ────────────────

#[tokio::test]
async fn system_token_visible_in_list_with_flag() {
    init_tracing();
    let server = TestServer::start().await;
    let base = format!("http://127.0.0.1:{}", server.dashboard_port);
    let client = insecure_http_client();
    let auth = format!("Bearer {}", server.admin_token);

    let (token_id, _raw) = insert_system_token(&server.db, "list-test-system").await;
    let (regular_id, _raw2) = insert_regular_token(&server.db, "list-test-regular", None).await;

    // List tokens via dashboard API.
    let resp = client
        .get(format!("{base}/api/tokens"))
        .header("Authorization", &auth)
        .send()
        .await
        .expect("list tokens");

    assert_eq!(resp.status(), 200);
    let list: serde_json::Value = resp.json().await.expect("JSON body");

    // Find the system token.
    let system_entry = list
        .as_array()
        .unwrap()
        .iter()
        .find(|t| t["id"].as_str() == Some(&token_id));
    assert!(
        system_entry.is_some(),
        "system token must appear in token list"
    );
    assert_eq!(
        system_entry.unwrap()["system"].as_bool(),
        Some(true),
        "system token must have system = true in listing"
    );

    // Find the regular token.
    let regular_entry = list
        .as_array()
        .unwrap()
        .iter()
        .find(|t| t["id"].as_str() == Some(&regular_id));
    assert!(
        regular_entry.is_some(),
        "regular token must appear in token list"
    );
    assert_eq!(
        regular_entry.unwrap()["system"].as_bool(),
        Some(false),
        "regular token must have system = false in listing"
    );

    cleanup_token(&server.db, &token_id).await;
    cleanup_token(&server.db, &regular_id).await;
}

// ── 3. Admin can create system token via POST /api/tokens ─────────────────────

#[tokio::test]
async fn admin_can_create_system_token_via_api() {
    init_tracing();
    let server = TestServer::start().await;
    let base = format!("http://127.0.0.1:{}", server.dashboard_port);
    let client = insecure_http_client();
    let auth = format!("Bearer {}", server.admin_token);

    let resp = client
        .post(format!("{base}/api/tokens"))
        .header("Authorization", &auth)
        .json(&serde_json::json!({
            "label": "api-system-token",
            "system": true
        }))
        .send()
        .await
        .expect("create system token");

    assert_eq!(
        resp.status(),
        201,
        "POST /api/tokens with system=true should return 201 for admin"
    );

    let body: serde_json::Value = resp.json().await.expect("JSON body");
    let token_id = body["id"].as_str().expect("id field").to_string();

    // Verify in DB.
    let row: (bool,) = sqlx::query_as("SELECT system FROM tokens WHERE id = $1")
        .bind(&token_id)
        .fetch_one(&server.db.pg)
        .await
        .expect("fetch token");
    assert!(row.0, "API-created system token must have system = true");

    cleanup_token(&server.db, &token_id).await;
}

// ── 4. Non-admin cannot create system token ───────────────────────────────────

#[tokio::test]
async fn non_admin_cannot_create_system_token() {
    init_tracing();
    let server = TestServer::start().await;
    let base = format!("http://127.0.0.1:{}", server.dashboard_port);
    let client = insecure_http_client();

    // Create a regular DB token to use as non-admin auth.
    let (_regular_id, regular_raw) =
        insert_regular_token(&server.db, "non-admin-caller", None).await;
    let non_admin_auth = format!("Bearer {regular_raw}");

    let resp = client
        .post(format!("{base}/api/tokens"))
        .header("Authorization", &non_admin_auth)
        .json(&serde_json::json!({
            "label": "attempt-system",
            "system": true
        }))
        .send()
        .await
        .expect("attempt system token creation");

    assert_eq!(
        resp.status(),
        403,
        "non-admin must be forbidden from creating system tokens"
    );

    cleanup_token(&server.db, &_regular_id).await;
}

// ── 5. Tunnel history excludes system token tunnels by default ────────────────

#[tokio::test]
async fn tunnel_history_excludes_system_tunnels_by_default() {
    init_tracing();
    let server = TestServer::start().await;
    let base = format!("http://127.0.0.1:{}", server.dashboard_port);
    let client = insecure_http_client();
    let auth = format!("Bearer {}", server.admin_token);

    // Insert tunnel_log rows for a system token and a regular token.
    let (sys_token_id, _sys_raw) = insert_system_token(&server.db, "hist-system").await;
    let (reg_token_id, _reg_raw) = insert_regular_token(&server.db, "hist-regular", None).await;

    let sys_tunnel_id = Uuid::new_v4().to_string();
    let reg_tunnel_id = Uuid::new_v4().to_string();

    sqlx::query(
        "INSERT INTO tunnel_log (id, tunnel_id, protocol, label, session_id, token_id, registered_at, region_id) \
         VALUES ($1, $2, 'http', 'sys-tunnel', 'sess-1', $3, now(), 'test')",
    )
    .bind(Uuid::new_v4().to_string())
    .bind(&sys_tunnel_id)
    .bind(&sys_token_id)
    .execute(&server.db.pg)
    .await
    .expect("insert system tunnel_log");

    sqlx::query(
        "INSERT INTO tunnel_log (id, tunnel_id, protocol, label, session_id, token_id, registered_at, region_id) \
         VALUES ($1, $2, 'http', 'reg-tunnel', 'sess-2', $3, now(), 'test')",
    )
    .bind(Uuid::new_v4().to_string())
    .bind(&reg_tunnel_id)
    .bind(&reg_token_id)
    .execute(&server.db.pg)
    .await
    .expect("insert regular tunnel_log");

    // Fetch history without include_system.
    let resp = client
        .get(format!("{base}/api/history"))
        .header("Authorization", &auth)
        .send()
        .await
        .expect("get history");

    assert_eq!(resp.status(), 200);
    let body: serde_json::Value = resp.json().await.expect("JSON body");
    let tunnel_ids: Vec<&str> = body["entries"]
        .as_array()
        .unwrap()
        .iter()
        .filter_map(|e| e["tunnel_id"].as_str())
        .collect();

    assert!(
        !tunnel_ids.contains(&sys_tunnel_id.as_str()),
        "system tunnel must be hidden from history by default"
    );
    assert!(
        tunnel_ids.contains(&reg_tunnel_id.as_str()),
        "regular tunnel must be visible in history"
    );

    // Fetch history with include_system = true.
    let resp = client
        .get(format!("{base}/api/history?include_system=true"))
        .header("Authorization", &auth)
        .send()
        .await
        .expect("get history with system");

    assert_eq!(resp.status(), 200);
    let body: serde_json::Value = resp.json().await.expect("JSON body");
    let tunnel_ids_with_sys: Vec<&str> = body["entries"]
        .as_array()
        .unwrap()
        .iter()
        .filter_map(|e| e["tunnel_id"].as_str())
        .collect();

    assert!(
        tunnel_ids_with_sys.contains(&sys_tunnel_id.as_str()),
        "system tunnel must be visible when include_system=true"
    );

    cleanup_token(&server.db, &sys_token_id).await;
    cleanup_token(&server.db, &reg_token_id).await;
}

// ── 6. Platform usage excludes system token tunnels ─────────────────────────

#[tokio::test]
async fn platform_usage_excludes_system_tunnels() {
    init_tracing();
    let server = TestServer::start().await;

    let (sys_token_id, _sys_raw) = insert_system_token(&server.db, "usage-system").await;
    let (reg_token_id, _reg_raw) = insert_regular_token(&server.db, "usage-regular", None).await;

    // Insert a tunnel_log row for the system token with bytes_proxied > 0.
    sqlx::query(
        "INSERT INTO tunnel_log (id, tunnel_id, protocol, label, session_id, token_id, \
         registered_at, region_id, bytes_proxied, request_count) \
         VALUES ($1, $2, 'http', 'sys-usage', 'sess-s', $3, now(), 'test', 1000000, 500)",
    )
    .bind(Uuid::new_v4().to_string())
    .bind(Uuid::new_v4().to_string())
    .bind(&sys_token_id)
    .execute(&server.db.pg)
    .await
    .expect("insert system usage row");

    // Insert a tunnel_log row for the regular token.
    sqlx::query(
        "INSERT INTO tunnel_log (id, tunnel_id, protocol, label, session_id, token_id, \
         registered_at, region_id, bytes_proxied, request_count) \
         VALUES ($1, $2, 'http', 'reg-usage', 'sess-r', $3, now(), 'test', 500000, 250)",
    )
    .bind(Uuid::new_v4().to_string())
    .bind(Uuid::new_v4().to_string())
    .bind(&reg_token_id)
    .execute(&server.db.pg)
    .await
    .expect("insert regular usage row");

    // Query platform usage directly via the DB function.
    let usage = rustunnel_server::db::get_platform_usage(&server.db.pg)
        .await
        .expect("get_platform_usage");

    // The system tunnel's bytes should not be counted. Since there may be
    // other test data in the DB, we check that bandwidth is less than what
    // it would be if both were counted (1.5M vs 0.5M).
    assert!(
        usage.bandwidth_today_bytes < 1_500_000,
        "platform usage must exclude system token bandwidth; got {} bytes",
        usage.bandwidth_today_bytes
    );
    assert!(
        usage.tunnels_today >= 1,
        "regular tunnel should still be counted in tunnels_today"
    );

    cleanup_token(&server.db, &sys_token_id).await;
    cleanup_token(&server.db, &reg_token_id).await;
}

// ── 7. System token bypasses per-session tunnel limit (router level) ──────────

#[tokio::test]
async fn system_session_bypasses_per_session_tunnel_limit() {
    use rustunnel_server::core::TunnelCore;
    use tokio::sync::mpsc;

    // Create a core with max_tunnels_per_session = 2.
    let core = TunnelCore::new([20000, 20009], [0, 0], 2, 100, 1000);

    // Register a regular session.
    let addr: std::net::SocketAddr = "127.0.0.1:12345".parse().unwrap();
    let (tx1, _rx1) = mpsc::channel(16);
    let regular_session = core.register_session(addr, "regular".into(), None, None, false, tx1);

    // Register 2 tunnels — should succeed (at the limit).
    core.register_http_tunnel(
        &regular_session,
        None,
        rustunnel_protocol::TunnelProtocol::Http,
        None,
    )
    .expect("first tunnel");
    core.register_http_tunnel(
        &regular_session,
        None,
        rustunnel_protocol::TunnelProtocol::Http,
        None,
    )
    .expect("second tunnel");

    // Third tunnel should fail for regular session.
    let result = core.register_http_tunnel(
        &regular_session,
        None,
        rustunnel_protocol::TunnelProtocol::Http,
        None,
    );
    assert!(
        result.is_err(),
        "regular session must be blocked at tunnel limit"
    );

    // Register a system session.
    let (tx2, _rx2) = mpsc::channel(16);
    let system_session = core.register_session(addr, "system".into(), None, None, true, tx2);

    // System session should be able to register tunnels beyond the limit.
    core.register_http_tunnel(
        &system_session,
        None,
        rustunnel_protocol::TunnelProtocol::Http,
        None,
    )
    .expect("system tunnel 1");
    core.register_http_tunnel(
        &system_session,
        None,
        rustunnel_protocol::TunnelProtocol::Http,
        None,
    )
    .expect("system tunnel 2");
    core.register_http_tunnel(
        &system_session,
        None,
        rustunnel_protocol::TunnelProtocol::Http,
        None,
    )
    .expect("system tunnel 3 — must bypass limit");
}

// ── 8. verify_token returns system flag ──────────────────────────────────────

#[tokio::test]
async fn verify_token_returns_system_flag() {
    init_tracing();
    let server = TestServer::start().await;

    let (_sys_id, sys_raw) = insert_system_token(&server.db, "verify-system").await;
    let (_reg_id, reg_raw) = insert_regular_token(&server.db, "verify-regular", None).await;

    // Verify system token.
    let sys_token = rustunnel_server::db::verify_token(&server.db.pg, &sys_raw)
        .await
        .expect("verify system token")
        .expect("system token must be found");
    assert!(
        sys_token.system,
        "verify_token must return system = true for system tokens"
    );
    assert!(
        sys_token.unlimited,
        "system tokens are created as unlimited"
    );

    // Verify regular token.
    let reg_token = rustunnel_server::db::verify_token(&server.db.pg, &reg_raw)
        .await
        .expect("verify regular token")
        .expect("regular token must be found");
    assert!(
        !reg_token.system,
        "verify_token must return system = false for regular tokens"
    );

    cleanup_token(&server.db, &_sys_id).await;
    cleanup_token(&server.db, &_reg_id).await;
}

// ── 9. create_system_token DB function ────────────────────────────────────────

#[tokio::test]
async fn create_system_token_db_function() {
    init_tracing();
    let server = TestServer::start().await;

    let (token, raw) =
        rustunnel_server::db::create_system_token(&server.db.pg, "db-fn-system", None)
            .await
            .expect("create_system_token");

    assert!(token.system, "returned token must have system = true");
    assert!(token.unlimited, "returned token must have unlimited = true");
    assert_eq!(token.status, "active");
    assert!(
        raw.starts_with("rt_sys_"),
        "raw token must have rt_sys_ prefix"
    );

    // Verify it round-trips through verify_token.
    let verified = rustunnel_server::db::verify_token(&server.db.pg, &raw)
        .await
        .expect("verify")
        .expect("must be found");
    assert!(verified.system);

    cleanup_token(&server.db, &token.id).await;
}

// ── 10. count_tunnel_history excludes system by default ────────────────────────

#[tokio::test]
async fn count_tunnel_history_excludes_system_by_default() {
    init_tracing();
    let server = TestServer::start().await;

    let (sys_token_id, _sys_raw) = insert_system_token(&server.db, "count-system").await;
    let (reg_token_id, _reg_raw) = insert_regular_token(&server.db, "count-regular", None).await;

    // Insert one tunnel_log row for each.
    sqlx::query(
        "INSERT INTO tunnel_log (id, tunnel_id, protocol, label, session_id, token_id, registered_at, region_id) \
         VALUES ($1, $2, 'http', 'sys-count', 'sess-cs', $3, now(), 'test')",
    )
    .bind(Uuid::new_v4().to_string())
    .bind(Uuid::new_v4().to_string())
    .bind(&sys_token_id)
    .execute(&server.db.pg)
    .await
    .expect("insert system count row");

    sqlx::query(
        "INSERT INTO tunnel_log (id, tunnel_id, protocol, label, session_id, token_id, registered_at, region_id) \
         VALUES ($1, $2, 'http', 'reg-count', 'sess-cr', $3, now(), 'test')",
    )
    .bind(Uuid::new_v4().to_string())
    .bind(Uuid::new_v4().to_string())
    .bind(&reg_token_id)
    .execute(&server.db.pg)
    .await
    .expect("insert regular count row");

    // Count without system.
    let count_no_sys =
        rustunnel_server::db::count_tunnel_history(&server.db.pg, None, None, None, false)
            .await
            .expect("count without system");

    // Count with system.
    let count_with_sys =
        rustunnel_server::db::count_tunnel_history(&server.db.pg, None, None, None, true)
            .await
            .expect("count with system");

    assert!(
        count_with_sys > count_no_sys,
        "count with system ({}) must be greater than without ({})",
        count_with_sys,
        count_no_sys
    );

    cleanup_token(&server.db, &sys_token_id).await;
    cleanup_token(&server.db, &reg_token_id).await;
}
