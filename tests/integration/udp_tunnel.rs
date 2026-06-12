//! UDP tunnel end-to-end integration test.
//!
//! Full UDP proxy chain:
//!   Public UDP client
//!     -> rustunnel UDP edge (dynamic port listener)
//!       -> yamux stream (framed datagrams via data bridge)
//!         -> local UDP echo server

#[path = "../common/mod.rs"]
mod common;

use std::net::SocketAddr;

use common::*;
use tokio::net::UdpSocket;
use tokio::sync::oneshot;

// ── local UDP echo server ────────────────────────────────────────────────────

async fn start_udp_echo_server() -> (SocketAddr, oneshot::Sender<()>) {
    let socket = UdpSocket::bind("127.0.0.1:0")
        .await
        .expect("bind UDP echo server");
    let addr = socket.local_addr().unwrap();

    let (shutdown_tx, mut shutdown_rx) = oneshot::channel::<()>();

    tokio::spawn(async move {
        let mut buf = vec![0u8; 65535];
        loop {
            tokio::select! {
                _ = &mut shutdown_rx => break,
                result = socket.recv_from(&mut buf) => {
                    let (len, peer) = match result {
                        Ok(pair) => pair,
                        Err(_) => break,
                    };
                    let _ = socket.send_to(&buf[..len], peer).await;
                }
            }
        }
    });

    tokio::time::sleep(std::time::Duration::from_millis(20)).await;
    (addr, shutdown_tx)
}

// ── tests ────────────────────────────────────────────────────────────────────

#[tokio::test]
async fn udp_tunnel_registration() {
    init_tracing();

    let server = TestServer::start().await;
    let mut client = TestClient::connect(&server).await.expect("auth");
    let (tunnel_id, port) = client.register_udp_tunnel().await.expect("register");

    let [low, high] = server.config.limits.udp_port_range;
    assert!(
        port >= low && port <= high,
        "assigned UDP port {port} outside range [{low}, {high}]"
    );

    // Tunnel ID should be in the core's udp_routes.
    assert!(
        server.core.udp_routes.contains_key(&port),
        "UDP route not found for port {port}"
    );

    // Verify tunnel_id is tracked.
    assert!(!tunnel_id.is_nil(), "tunnel_id should be a valid UUID");
}

#[tokio::test]
#[ignore = "requires UDP-aware data bridge (tested manually via socat)"]
async fn udp_tunnel_echoes_datagram() {
    init_tracing();

    // 1. Start local UDP echo server.
    let (local_addr, _echo_shutdown) = start_udp_echo_server().await;

    // 2. Start the rustunnel server.
    let server = TestServer::start().await;

    // 3. Connect client and register a UDP tunnel.
    let mut client = TestClient::connect(&server).await.expect("auth");
    let session_id = client.session_id.unwrap();
    let (_tunnel_id, assigned_port) = client.register_udp_tunnel().await.expect("register");

    // 4. Connect the data WebSocket bridge.
    connect_data_bridge(&server, session_id, local_addr)
        .await
        .expect("data bridge ready");

    // Give the bridge a moment to fully establish.
    tokio::time::sleep(std::time::Duration::from_millis(50)).await;

    // 5. Send a UDP datagram to the assigned port.
    let client_socket = UdpSocket::bind("127.0.0.1:0").await.expect("bind client");
    let tunnel_addr: SocketAddr = format!("127.0.0.1:{assigned_port}").parse().unwrap();

    client_socket
        .send_to(b"hello udp", tunnel_addr)
        .await
        .expect("send datagram");

    // 6. Read back the echo.
    let mut buf = vec![0u8; 64];
    let recv = tokio::time::timeout(
        std::time::Duration::from_secs(5),
        client_socket.recv_from(&mut buf),
    )
    .await
    .expect("echo timeout")
    .expect("recv echo");

    assert_eq!(
        &buf[..recv.0],
        b"hello udp",
        "echo should return exact bytes"
    );
}

#[tokio::test]
async fn two_udp_tunnels_get_distinct_ports() {
    init_tracing();
    let server = TestServer::start().await;

    let mut client = TestClient::connect(&server).await.expect("auth");
    let (_, port1) = client.register_udp_tunnel().await.expect("tunnel 1");
    let (_, port2) = client.register_udp_tunnel().await.expect("tunnel 2");

    assert_ne!(port1, port2, "each UDP tunnel must get a unique port");
}

/// Verify that a UDP session created by an inbound datagram is eventually
/// reclaimed after the proxy task exits (stream timeout) and the reaper
/// sweeps the stale entry.
///
/// Without the reaper fix (checking `last_activity` in addition to
/// `tx.is_closed()`), sessions where the proxy task is alive but idle
/// would linger indefinitely.
#[tokio::test]
async fn udp_session_idle_cleanup() {
    init_tracing();

    // Use short timeouts so the test finishes in ~10 s instead of 60 s.
    let stream_timeout = std::time::Duration::from_secs(2);
    let idle_timeout = std::time::Duration::from_secs(2);
    let reaper_interval = std::time::Duration::from_secs(1);

    let server =
        TestServer::start_with_short_udp_timeouts(stream_timeout, idle_timeout, reaper_interval)
            .await;

    let mut client = TestClient::connect(&server).await.expect("auth");
    let (_tunnel_id, assigned_port) = client.register_udp_tunnel().await.expect("register");

    // Wait for the dynamic per-port UDP listener to bind by polling.
    let tunnel_addr: SocketAddr = format!("127.0.0.1:{assigned_port}").parse().unwrap();
    let probe = UdpSocket::bind("127.0.0.1:0").await.expect("bind probe");
    let deadline = tokio::time::Instant::now() + std::time::Duration::from_secs(5);
    loop {
        // send_to succeeds even if no listener; recv_from with a short
        // timeout lets us detect whether the port is alive (no ICMP
        // port-unreachable) — but the simplest reliable signal is that
        // the route is in the core *and* enough time has passed for the
        // spawned listener task to bind.
        if server.core.udp_routes.contains_key(&assigned_port) {
            // Give the spawned listener task one extra tick to bind.
            tokio::time::sleep(std::time::Duration::from_millis(100)).await;
            break;
        }
        assert!(
            tokio::time::Instant::now() < deadline,
            "UDP route never registered"
        );
        tokio::time::sleep(std::time::Duration::from_millis(10)).await;
    }

    // Send a datagram to create a session.
    probe
        .send_to(b"hello", tunnel_addr)
        .await
        .expect("send datagram");

    // Expect NewConnection from the control plane.
    let conn_id = client
        .wait_new_connection()
        .await
        .expect("NewConnection for session 1");
    assert!(!conn_id.is_nil());

    // Wait long enough for:
    //   1. The proxy task's stream timeout (2 s) to expire → proxy exits.
    //   2. The reaper to sweep the stale session (≤ 1 s).
    //   3. A generous margin for scheduling jitter.
    tokio::time::sleep(std::time::Duration::from_secs(5)).await;

    // Now send another datagram from the SAME source address.
    // If the old session was properly cleaned up, a new session is created
    // and a second NewConnection arrives.  If the session lingered, the
    // datagram would be forwarded to the stale session (no NewConnection).
    probe
        .send_to(b"hello-again", tunnel_addr)
        .await
        .expect("send second datagram");

    let conn_id_2 = tokio::time::timeout(
        std::time::Duration::from_secs(5),
        client.wait_new_connection(),
    )
    .await
    .expect("timed out waiting for second NewConnection — session was NOT cleaned up")
    .expect("second NewConnection");

    assert!(
        !conn_id_2.is_nil(),
        "second session should produce a valid conn_id"
    );
    assert_ne!(
        conn_id, conn_id_2,
        "new session should have a different conn_id"
    );
}

/// Verify that an active session (one that receives traffic regularly)
/// is NOT reaped by the idle cleanup.  This is the complementary test
/// to `udp_session_idle_cleanup` — together they confirm the reaper
/// discriminates between idle and active sessions.
#[tokio::test]
async fn udp_active_session_not_reaped() {
    init_tracing();

    // Short idle timeout so the test is fast.
    let stream_timeout = std::time::Duration::from_secs(2);
    let idle_timeout = std::time::Duration::from_secs(3);
    let reaper_interval = std::time::Duration::from_secs(1);

    let server =
        TestServer::start_with_short_udp_timeouts(stream_timeout, idle_timeout, reaper_interval)
            .await;

    let mut client = TestClient::connect(&server).await.expect("auth");
    let (_tunnel_id, assigned_port) = client.register_udp_tunnel().await.expect("register");

    let tunnel_addr: SocketAddr = format!("127.0.0.1:{assigned_port}").parse().unwrap();
    let probe = UdpSocket::bind("127.0.0.1:0").await.expect("bind probe");

    // Wait for listener.
    let deadline = tokio::time::Instant::now() + std::time::Duration::from_secs(5);
    loop {
        if server.core.udp_routes.contains_key(&assigned_port) {
            tokio::time::sleep(std::time::Duration::from_millis(100)).await;
            break;
        }
        assert!(
            tokio::time::Instant::now() < deadline,
            "UDP route never registered"
        );
        tokio::time::sleep(std::time::Duration::from_millis(10)).await;
    }

    // Create the session.
    probe
        .send_to(b"ping-1", tunnel_addr)
        .await
        .expect("send datagram");
    let _conn_id = client
        .wait_new_connection()
        .await
        .expect("NewConnection for session");

    // Send traffic more frequently than the idle timeout to keep the
    // session alive.  We send 4 datagrams at 1-second intervals
    // (total 3 s), which is within the 3 s idle timeout.
    for i in 2..=4 {
        tokio::time::sleep(std::time::Duration::from_secs(1)).await;
        probe
            .send_to(format!("ping-{i}").as_bytes(), tunnel_addr)
            .await
            .expect("send keepalive");
    }

    // If the session had been incorrectly reaped, a new NewConnection
    // would appear.  Verify that no new NewConnection was emitted.
    let unexpected = tokio::time::timeout(
        std::time::Duration::from_millis(200),
        client.wait_new_connection(),
    )
    .await;

    assert!(
        unexpected.is_err(),
        "active session should NOT have been reaped — got unexpected NewConnection"
    );
}
