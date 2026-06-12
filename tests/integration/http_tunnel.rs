//! HTTP tunnel end-to-end integration test.
//!
//! # What this tests
//!
//! Full proxy chain:
//!   Public HTTPS client
//!     → rustunnel HTTPS edge (TLS termination, subdomain routing)
//!       → yamux stream (injected directly via `core.resolve_pending_conn`)
//!         → local "Hello, World!" HTTP server
//!
//! The yamux injection bypasses the missing `/_data/<session_id>` endpoint by
//! directly calling `TunnelCore::resolve_pending_conn`.  The HTTP proxy code
//! itself (edge/http.rs) runs unchanged.
//!
//! # Assertions
//! - Response body is exactly "Hello, World!"
//! - Response status is 200
//! - `captured_requests` table has one entry after the request

#[path = "../common/mod.rs"]
mod common;

use std::net::SocketAddr;

use axum::{routing::get, Router};
use axum::routing::post;
use common::*;
use tokio::sync::oneshot;

// ── local "Hello, World!" HTTP server ─────────────────────────────────────────

async fn start_hello_world_server() -> (SocketAddr, oneshot::Sender<()>) {
    let app = Router::new().route("/", get(|| async { "Hello, World!" }));

    let listener = tokio::net::TcpListener::bind("127.0.0.1:0")
        .await
        .expect("bind hello-world server");
    let addr = listener.local_addr().unwrap();

    let (shutdown_tx, shutdown_rx) = oneshot::channel::<()>();
    tokio::spawn(async move {
        axum::serve(listener, app)
            .with_graceful_shutdown(async {
                let _ = shutdown_rx.await;
            })
            .await
            .ok();
    });

    // Small grace period for the listener to be ready.
    tokio::time::sleep(std::time::Duration::from_millis(20)).await;

    (addr, shutdown_tx)
}

// ── main test ─────────────────────────────────────────────────────────────────

#[tokio::test]
async fn http_tunnel_proxies_hello_world() {
    init_tracing();

    // 1. Start the local HTTP server.
    let (local_addr, _hello_shutdown) = start_hello_world_server().await;

    // 2. Start the rustunnel server.
    let server = TestServer::start().await;

    // 3. Connect test client and register an HTTP tunnel.
    let mut client = TestClient::connect(&server).await.expect("client auth");
    let session_id = client.session_id.unwrap();

    let (_tunnel_id, subdomain, _public_url) = client
        .register_http_tunnel(Some("hello"))
        .await
        .expect("tunnel registration");

    // 4. Connect the data WebSocket bridge and wait for it to be ready.  The
    //    server opens one yamux stream per incoming HTTP request (Mode::Client);
    //    this bridge accepts those streams (Mode::Server) and forwards data to
    //    the local hello-world server.
    connect_data_bridge(&server, session_id, local_addr)
        .await
        .expect("data bridge ready");

    // 6. Make an HTTPS request to the tunnel.
    //    The Host header carries the subdomain that the edge uses for routing.
    let https_url = format!("https://127.0.0.1:{}/", server.https_port);
    let host = format!("{subdomain}.{}", server.domain);

    let resp = insecure_http_client()
        .get(&https_url)
        .header("Host", &host)
        .send()
        .await
        .expect("HTTPS request to tunnel");

    assert_eq!(resp.status(), 200, "unexpected status: {}", resp.status());

    let body = resp.text().await.expect("response body");
    assert_eq!(body, "Hello, World!", "unexpected body: {body:?}");

    // 7. Verify that the capture store recorded the request.
    //    Allow a short propagation delay (capture is async).
    tokio::time::sleep(std::time::Duration::from_millis(100)).await;

    let count: i64 = sqlx::query_scalar("SELECT COUNT(*) FROM captured_requests")
        .fetch_one(&server.db.local)
        .await
        .expect("DB query");

    assert_eq!(count, 1, "expected 1 captured request, got {count}");
}

// ── routing: unknown subdomain returns 502 ────────────────────────────────────

#[tokio::test]
async fn unknown_subdomain_returns_502() {
    init_tracing();
    let server = TestServer::start().await;

    let resp = insecure_http_client()
        .get(format!("https://127.0.0.1:{}/", server.https_port))
        .header("Host", "notregistered.localhost")
        .send()
        .await
        .expect("HTTPS request");

    assert_eq!(resp.status(), 502);
}

// ── tunnel registration records the correct public URL ─────────────────────────

#[tokio::test]
async fn http_tunnel_public_url_contains_subdomain() {
    init_tracing();
    let server = TestServer::start().await;

    let mut client = TestClient::connect(&server).await.expect("auth");
    let (_, _, public_url) = client
        .register_http_tunnel(Some("myapp"))
        .await
        .expect("register");

    assert!(
        public_url.contains("myapp"),
        "public_url should contain 'myapp'; got: {public_url}"
    );
    assert!(
        public_url.contains("localhost"),
        "public_url should contain domain; got: {public_url}"
    );
}

// ── duplicate subdomain registration fails ────────────────────────────────────

#[tokio::test]
async fn duplicate_subdomain_returns_tunnel_error() {
    init_tracing();
    let server = TestServer::start().await;

    let mut client = TestClient::connect(&server).await.expect("auth");

    // First registration succeeds.
    client
        .register_http_tunnel(Some("clash"))
        .await
        .expect("first registration");

    // Second with the same subdomain must fail.
    let err = client
        .register_http_tunnel(Some("clash"))
        .await
        .expect_err("duplicate should fail");

    assert!(
        err.contains("TunnelError"),
        "expected TunnelError; got: {err}"
    );
}

// ── multiple requests through the same tunnel ─────────────────────────────────

#[tokio::test]
async fn multiple_requests_through_tunnel() {
    init_tracing();

    let (local_addr, _hello_shutdown) = start_hello_world_server().await;
    let server = TestServer::start().await;

    let mut client = TestClient::connect(&server).await.expect("auth");
    let session_id = client.session_id.unwrap();
    let (_, subdomain, _) = client
        .register_http_tunnel(Some("multi"))
        .await
        .expect("register");

    connect_data_bridge(&server, session_id, local_addr)
        .await
        .expect("data bridge ready");

    let http_client = insecure_http_client();
    let url = format!("https://127.0.0.1:{}/", server.https_port);
    let host = format!("{subdomain}.localhost");

    for i in 0..3 {
        let resp = http_client
            .get(&url)
            .header("Host", &host)
            .send()
            .await
            .unwrap_or_else(|e| panic!("request {i}: {e}"));
        assert_eq!(resp.status(), 200, "request {i} failed");
        assert_eq!(resp.text().await.unwrap(), "Hello, World!");
    }
}

// ── binary body capture ─────────────────────────────────────────────────────

/// Local HTTP server that accepts POST bodies and echoes them back.
async fn start_echo_http_server() -> (SocketAddr, oneshot::Sender<()>) {
    let app = Router::new().route(
        "/upload",
        post(|body: axum::body::Bytes| async move {
            // Echo the body back so we can also test response capture.
            ([(axum::http::header::CONTENT_TYPE, "application/octet-stream")], body)
        }),
    );

    let listener = tokio::net::TcpListener::bind("127.0.0.1:0")
        .await
        .expect("bind echo server");
    let addr = listener.local_addr().unwrap();

    let (shutdown_tx, shutdown_rx) = oneshot::channel::<()>();
    tokio::spawn(async move {
        axum::serve(listener, app)
            .with_graceful_shutdown(async {
                let _ = shutdown_rx.await;
            })
            .await
            .ok();
    });

    tokio::time::sleep(std::time::Duration::from_millis(20)).await;
    (addr, shutdown_tx)
}

#[tokio::test]
async fn capture_stores_binary_request_body() {
    init_tracing();

    let (local_addr, _shutdown) = start_echo_http_server().await;
    let server = TestServer::start().await;

    let mut client = TestClient::connect(&server).await.expect("auth");
    let session_id = client.session_id.unwrap();
    let (tunnel_id, subdomain, _) = client
        .register_http_tunnel(Some("binup"))
        .await
        .expect("register");

    connect_data_bridge(&server, session_id, local_addr)
        .await
        .expect("data bridge");

    // Non-UTF-8 binary payload.
    let binary_body: Vec<u8> = vec![0x00, 0x01, 0x02, 0xff, 0xfe, 0xfd, 0x80, 0x90, 0xab, 0xcd];

    let https_url = format!("https://127.0.0.1:{}/upload", server.https_port);
    let host = format!("{subdomain}.{}", server.domain);

    let resp = insecure_http_client()
        .post(&https_url)
        .header("Host", &host)
        .header("Content-Type", "application/octet-stream")
        .body(binary_body.clone())
        .send()
        .await
        .expect("POST binary body");

    assert_eq!(resp.status(), 200);
    let echoed = resp.bytes().await.expect("read echo response");
    assert_eq!(echoed.as_ref(), binary_body.as_slice(), "upstream should echo the body");

    // Wait for async capture propagation.
    tokio::time::sleep(std::time::Duration::from_millis(150)).await;

    // Query the capture DB.
    let row: Option<(Option<Vec<u8>>, Option<Vec<u8>>)> = sqlx::query_as(
        "SELECT request_body, response_body FROM captured_requests WHERE tunnel_id = ? ORDER BY captured_at DESC LIMIT 1",
    )
    .bind(tunnel_id.to_string())
    .fetch_optional(&server.db.local)
    .await
    .expect("DB query");

    let (req_body, res_body) = row.expect("captured row should exist");
    let req_body = req_body.expect("request_body should be captured");
    assert_eq!(
        req_body, binary_body,
        "captured request body must match binary input exactly"
    );

    // Response body should also be captured (echo).
    let res_body = res_body.expect("response_body should be captured");
    assert_eq!(
        res_body, binary_body,
        "captured response body must match the echoed binary"
    );
}

#[tokio::test]
async fn capture_skips_body_exceeding_limit() {
    init_tracing();

    let (local_addr, _shutdown) = start_echo_http_server().await;

    // Start a server with a tiny capture cap (64 bytes).
    let control_port = free_port();
    let http_port = free_port();
    let https_port = free_port();
    let dashboard_port = free_port();
    let tcp_low = alloc_tcp_port_range(10);
    let tcp_high = tcp_low + 9;
    let udp_low = alloc_tcp_port_range(10);
    let udp_high = udp_low + 9;

    let server = TestServer::start_with_opts(TestServerOpts {
        control_port,
        http_port,
        https_port,
        dashboard_port,
        tcp_port_range: [tcp_low, tcp_high],
        udp_port_range: [udp_low, udp_high],
        require_auth: true,
        admin_token: "integration-test-token".to_string(),
        load_balancing_enabled: false,
        alert_webhook_url: None,
        server_version_override: None,
        capture_body_max_bytes: Some(64), // tiny cap
    })
    .await;

    let mut client = TestClient::connect(&server).await.expect("auth");
    let session_id = client.session_id.unwrap();
    let (tunnel_id, subdomain, _) = client
        .register_http_tunnel(Some("bigup"))
        .await
        .expect("register");

    connect_data_bridge(&server, session_id, local_addr)
        .await
        .expect("data bridge");

    // Body larger than the capture cap (256 bytes > 64 byte cap).
    let big_body = vec![0xAA_u8; 256];

    let https_url = format!("https://127.0.0.1:{}/upload", server.https_port);
    let host = format!("{subdomain}.{}", server.domain);

    let resp = insecure_http_client()
        .post(&https_url)
        .header("Host", &host)
        .header("Content-Type", "application/octet-stream")
        .body(big_body.clone())
        .send()
        .await
        .expect("POST big body");

    assert_eq!(resp.status(), 200);
    let echoed = resp.bytes().await.expect("read echo");
    assert_eq!(echoed.as_ref(), big_body.as_slice(), "proxy must still forward full body");

    // Wait for capture propagation.
    tokio::time::sleep(std::time::Duration::from_millis(150)).await;

    let row: Option<(Option<Vec<u8>>, Option<Vec<u8>>)> = sqlx::query_as(
        "SELECT request_body, response_body FROM captured_requests WHERE tunnel_id = ? ORDER BY captured_at DESC LIMIT 1",
    )
    .bind(tunnel_id.to_string())
    .fetch_optional(&server.db.local)
    .await
    .expect("DB query");

    let (req_body, res_body) = row.expect("captured row should exist");
    assert!(
        req_body.is_none(),
        "request_body should be NULL when body exceeds capture cap"
    );
    assert!(
        res_body.is_none(),
        "response_body should be NULL when body exceeds capture cap"
    );
}
