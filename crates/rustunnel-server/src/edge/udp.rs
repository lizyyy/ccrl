//! UDP edge proxy.
//!
//! Listens on one UDP port per active UDP tunnel.  Incoming datagrams are
//! keyed by remote address to create logical "sessions".  For each new
//! session the edge sends `ControlMessage::NewConnection` to the client,
//! waits for a yamux stream, then bridges datagrams bidirectionally using
//! a 4-byte length-prefixed framing over the yamux byte stream.
//!
//! Dynamic listener management
//! ───────────────────────────
//! `run_udp_edge` subscribes to `UdpTunnelEvent` from `TunnelCore`.
//! * `Registered { port }`   → spawn a per-port listener task.
//! * `Unregistered { port }` → abort the per-port listener task.

use std::collections::HashMap;
use std::net::SocketAddr;
use std::sync::atomic::{AtomicU64, Ordering};
use std::sync::Arc;
use std::time::{Duration, Instant};

use bytes::{Bytes, BytesMut};
use dashmap::DashMap;
use tokio::io::{AsyncReadExt, AsyncWriteExt};
use tokio::net::UdpSocket;
use tokio::sync::mpsc;
use tokio::task::JoinSet;
use tokio::time::timeout;
use tokio_util::compat::FuturesAsyncReadCompatExt;
use tracing::{debug, info, warn};
use uuid::Uuid;

use rustunnel_protocol::TunnelProtocol;

use crate::core::{ControlMessage, TunnelCore, UdpTunnelEvent};

// ── constants ────────────────────────────────────────────────────────────────

/// Maximum time to wait for the remote client to open the yamux data stream.
const STREAM_TIMEOUT: Duration = Duration::from_secs(30);

/// UDP session idle timeout — sessions with no traffic are cleaned up.
const SESSION_IDLE_TIMEOUT: Duration = Duration::from_secs(60);

/// Maximum number of datagrams buffered while waiting for the client
/// to open the yamux stream for a new session.
const MAX_BUFFERED_PACKETS: usize = 64;

/// Maximum UDP datagram size we accept.
const MAX_DATAGRAM_SIZE: usize = 65535;

/// How often the session reaper runs.
const REAPER_INTERVAL: Duration = Duration::from_secs(10);

// ── per-session state ────────────────────────────────────────────────────────

struct UdpSession {
    /// Sender to forward datagrams into the session's proxy task.
    tx: mpsc::Sender<Bytes>,
    /// Milliseconds (since the listener epoch) of the last datagram received
    /// *from the remote peer*.  Drives idle reclamation: a session whose remote
    /// address has been silent for `SESSION_IDLE_TIMEOUT` is reaped even if the
    /// local side is still sending data.
    last_activity: AtomicU64,
}

impl UdpSession {
    /// Record remote-peer activity at `now_ms` (millis since the listener epoch).
    fn touch(&self, now_ms: u64) {
        self.last_activity.store(now_ms, Ordering::Relaxed);
    }
}

/// Milliseconds elapsed since the per-listener `epoch`.
#[inline]
fn elapsed_ms(epoch: Instant) -> u64 {
    epoch.elapsed().as_millis() as u64
}

/// Reclaim sessions whose remote peer has been idle for at least `idle_timeout`,
/// plus any whose proxy task has already exited (closed datagram channel).
///
/// Dropping a [`UdpSession`] drops its datagram sender; because that is the only
/// remaining sender once a session is established, the matching proxy task then
/// observes the closed channel, shuts down, and releases its connection permit.
///
/// Returns the number of sessions reclaimed.
fn reap_idle_sessions(
    sessions: &DashMap<SocketAddr, UdpSession>,
    now_ms: u64,
    idle_timeout: Duration,
) -> usize {
    let idle_limit = idle_timeout.as_millis() as u64;
    let before = sessions.len();
    sessions.retain(|_peer, session| {
        if session.tx.is_closed() {
            return false;
        }
        let last = session.last_activity.load(Ordering::Relaxed);
        now_ms.saturating_sub(last) < idle_limit
    });
    before - sessions.len()
}

// ── public entry point ───────────────────────────────────────────────────────

/// Watch for UDP tunnel lifecycle events and manage per-port listeners.
///
/// This function runs forever; spawn it as a background task.
pub async fn run_udp_edge(core: Arc<TunnelCore>) {
    let mut events = core.subscribe_udp_events();
    let mut join_set: JoinSet<()> = JoinSet::new();
    let mut handles: HashMap<u16, tokio::task::AbortHandle> = HashMap::new();

    // Bootstrap: start listeners for any UDP tunnels already active.
    for entry in core.udp_routes.iter() {
        let port = *entry.key();
        let handle = spawn_port_listener(port, core.clone(), &mut join_set);
        handles.insert(port, handle);
    }

    info!("UDP edge manager started");

    loop {
        match events.recv().await {
            Ok(UdpTunnelEvent::Registered { tunnel_id, port }) => {
                info!(%tunnel_id, port, "starting UDP listener");
                let handle = spawn_port_listener(port, core.clone(), &mut join_set);
                if let Some(old) = handles.insert(port, handle) {
                    old.abort();
                }
            }
            Ok(UdpTunnelEvent::Unregistered { port }) => {
                info!(port, "stopping UDP listener");
                if let Some(handle) = handles.remove(&port) {
                    handle.abort();
                }
            }
            Err(tokio::sync::broadcast::error::RecvError::Lagged(n)) => {
                warn!("UDP event channel lagged by {n} events — resyncing");
                resync_listeners(&mut handles, &core, &mut join_set);
            }
            Err(tokio::sync::broadcast::error::RecvError::Closed) => {
                info!("UDP event channel closed — UDP edge manager exiting");
                break;
            }
        }
    }
}

// ── per-port listener ────────────────────────────────────────────────────────

fn spawn_port_listener(
    port: u16,
    core: Arc<TunnelCore>,
    join_set: &mut JoinSet<()>,
) -> tokio::task::AbortHandle {
    join_set.spawn(async move {
        if let Err(e) = port_listener(port, core).await {
            warn!(port, "UDP listener exited with error: {e}");
        }
    })
}

async fn port_listener(port: u16, core: Arc<TunnelCore>) -> crate::error::Result<()> {
    let addr: SocketAddr = format!("0.0.0.0:{port}").parse().unwrap();
    let socket = Arc::new(
        UdpSocket::bind(addr)
            .await
            .map_err(crate::error::Error::Io)?,
    );
    info!(port, %addr, "UDP port listener bound");

    // Active sessions keyed by remote address.  Owned solely by this task and
    // shared by reference between the receive loop and the inline idle reaper
    // (both run in the `select!` below), so the two never touch the map
    // concurrently — DashMap's internal sharding is the only synchronization.
    let sessions: DashMap<SocketAddr, UdpSession> = DashMap::new();

    // Monotonic epoch for this listener; session activity is recorded as
    // milliseconds elapsed since this instant.
    let epoch = Instant::now();

    // Idle-session reaper. Running it on the same task as the receive loop means
    // it is torn down automatically when this listener is aborted on tunnel
    // unregistration — no orphaned background task is left behind.
    let mut reaper = tokio::time::interval(REAPER_INTERVAL);

    let mut buf = vec![0u8; MAX_DATAGRAM_SIZE];
    loop {
        let (len, peer) = tokio::select! {
            _ = reaper.tick() => {
                let reaped = reap_idle_sessions(&sessions, elapsed_ms(epoch), SESSION_IDLE_TIMEOUT);
                if reaped > 0 {
                    debug!(port, reaped, "reaped idle UDP sessions");
                }
                continue;
            }
            recv = socket.recv_from(&mut buf) => match recv {
                Ok(pair) => pair,
                Err(e) => {
                    warn!(port, "UDP recv error: {e}");
                    continue;
                }
            },
        };

        // IP rate limit.
        if !core.ip_limiter.check(peer.ip()) {
            debug!(port, %peer, "IP rate limit exceeded — dropping UDP datagram");
            continue;
        }

        let data = Bytes::copy_from_slice(&buf[..len]);

        // Existing, live session? Forward the datagram and refresh activity.
        if let Some(session) = sessions.get(&peer) {
            if !session.tx.is_closed() {
                session.touch(elapsed_ms(epoch));
                // Non-blocking send — drop if the proxy task is behind.
                let _ = session.tx.try_send(data);
                continue;
            }
            // Stale entry: the proxy task has exited but the reaper has not yet
            // removed it. Fall through to recreate the session — the `insert`
            // below overwrites the stale entry. (The DashMap read guard is
            // released when this `if let` scope ends, before that insert.)
        }

        // New session — resolve tunnel, create session, spawn proxy task.
        let (tunnel_info, control_tx) = match core.resolve_udp(port) {
            Some(pair) => pair,
            None => {
                debug!(port, %peer, "no UDP tunnel on port — dropping");
                continue;
            }
        };

        // Acquire connection semaphore.
        let permit = match tunnel_info.conn_semaphore.clone().try_acquire_owned() {
            Ok(p) => p,
            Err(_) => {
                debug!(port, %peer, "too many concurrent UDP sessions — dropping");
                continue;
            }
        };

        let conn_id = Uuid::new_v4();
        info!(
            %conn_id, %peer, port,
            tunnel_id = %tunnel_info.tunnel_id,
            "new UDP session"
        );

        // Create a channel for forwarding datagrams to the proxy task.
        let (tx, rx) = mpsc::channel::<Bytes>(MAX_BUFFERED_PACKETS);

        let session = UdpSession {
            tx: tx.clone(),
            last_activity: AtomicU64::new(elapsed_ms(epoch)),
        };
        sessions.insert(peer, session);

        // Send the first datagram into the session channel.
        let _ = tx.try_send(data);

        // Spawn the proxy task. It does not touch `sessions`: the inline reaper
        // is the sole remover of session entries. This removes the create/remove
        // race that previously existed between the proxy task and the reaper.
        let core_clone = core.clone();
        let socket_clone = socket.clone();
        tokio::spawn(async move {
            let _permit = permit; // held until this task exits
            proxy_udp_session(
                conn_id,
                peer,
                port,
                rx,
                socket_clone,
                tunnel_info,
                control_tx,
                core_clone,
            )
            .await;
            debug!(%conn_id, %peer, "UDP session proxy task exited");
        });
    }
}

// ── UDP session proxy ────────────────────────────────────────────────────────

#[allow(clippy::too_many_arguments)]
async fn proxy_udp_session(
    conn_id: Uuid,
    peer: SocketAddr,
    port: u16,
    mut datagram_rx: mpsc::Receiver<Bytes>,
    public_socket: Arc<UdpSocket>,
    tunnel_info: crate::core::TunnelInfo,
    control_tx: mpsc::Sender<ControlMessage>,
    core: Arc<TunnelCore>,
) {
    // Register pending stream & notify client.
    let stream_rx = core.register_pending_conn(conn_id);

    if control_tx
        .send(ControlMessage::NewConnection {
            conn_id,
            client_addr: peer,
            protocol: TunnelProtocol::Udp,
        })
        .await
        .is_err()
    {
        core.cancel_pending_conn(&conn_id);
        return;
    }

    // Wait for the client to open the yamux stream.
    let yamux_stream = match timeout(STREAM_TIMEOUT, stream_rx).await {
        Ok(Ok(s)) => s,
        Ok(Err(_)) => {
            warn!(%conn_id, port, "pending-conn sender dropped for UDP");
            return;
        }
        Err(_) => {
            warn!(%conn_id, port, "timed out waiting for UDP data stream");
            core.cancel_pending_conn(&conn_id);
            return;
        }
    };

    let mut upstream = yamux_stream.compat();
    let mut total_bytes: u64 = 0;

    // Bidirectional bridge: datagrams ↔ framed yamux stream.
    // Framing: [4-byte big-endian length][payload]
    let mut read_buf = BytesMut::with_capacity(MAX_DATAGRAM_SIZE + 4);

    loop {
        tokio::select! {
            // Inbound datagram from the public socket (via channel).
            datagram = datagram_rx.recv() => {
                let Some(data) = datagram else { break };
                let len = data.len() as u32;
                // Write length prefix + payload to yamux stream, then flush
                // to ensure the data is actually sent (yamux buffers internally).
                if upstream.write_all(&len.to_be_bytes()).await.is_err() {
                    break;
                }
                if upstream.write_all(&data).await.is_err() {
                    break;
                }
                if upstream.flush().await.is_err() {
                    break;
                }
                total_bytes += data.len() as u64;
            }

            // Outbound datagram from the client via yamux stream.
            result = read_framed_datagram(&mut upstream, &mut read_buf) => {
                match result {
                    Ok(data) => {
                        if public_socket.send_to(&data, peer).await.is_err() {
                            break;
                        }
                        total_bytes += data.len() as u64;
                    }
                    Err(_) => break,
                }
            }

            // Session idle timeout.
            _ = tokio::time::sleep(SESSION_IDLE_TIMEOUT) => {
                debug!(%conn_id, %peer, "UDP session idle timeout");
                break;
            }
        }
    }

    tunnel_info
        .bytes_proxied
        .fetch_add(total_bytes, Ordering::Relaxed);
    info!(
        %conn_id, port, %peer,
        bytes = total_bytes,
        "UDP session proxy done"
    );
}

/// Read a single length-prefixed datagram from a yamux stream.
async fn read_framed_datagram<R: tokio::io::AsyncRead + Unpin>(
    reader: &mut R,
    _buf: &mut BytesMut,
) -> Result<Bytes, std::io::Error> {
    let mut len_bytes = [0u8; 4];
    reader.read_exact(&mut len_bytes).await?;
    let len = u32::from_be_bytes(len_bytes) as usize;
    if len > MAX_DATAGRAM_SIZE {
        return Err(std::io::Error::new(
            std::io::ErrorKind::InvalidData,
            "datagram too large",
        ));
    }
    let mut payload = vec![0u8; len];
    reader.read_exact(&mut payload).await?;
    Ok(Bytes::from(payload))
}

// ── resync after broadcast lag ───────────────────────────────────────────────

fn resync_listeners(
    handles: &mut HashMap<u16, tokio::task::AbortHandle>,
    core: &Arc<TunnelCore>,
    join_set: &mut JoinSet<()>,
) {
    let active: std::collections::HashSet<u16> = core.udp_routes.iter().map(|e| *e.key()).collect();

    handles.retain(|port, handle| {
        if active.contains(port) {
            true
        } else {
            handle.abort();
            false
        }
    });

    for port in &active {
        if !handles.contains_key(port) {
            let handle = spawn_port_listener(*port, core.clone(), join_set);
            handles.insert(*port, handle);
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn addr(port: u16) -> SocketAddr {
        format!("127.0.0.1:{port}").parse().unwrap()
    }

    /// Idle timeout expressed in the millisecond units the reaper compares.
    fn timeout_ms() -> u64 {
        SESSION_IDLE_TIMEOUT.as_millis() as u64
    }

    /// Build a session whose recorded last activity is `last_ms`.
    ///
    /// The returned receiver must be kept alive by the caller so the datagram
    /// channel stays open — a *closed* channel marks the session as dead, which
    /// is a separate reclamation path we don't always want to trigger.
    fn session(last_ms: u64) -> (UdpSession, mpsc::Receiver<Bytes>) {
        let (tx, rx) = mpsc::channel::<Bytes>(MAX_BUFFERED_PACKETS);
        (
            UdpSession {
                tx,
                last_activity: AtomicU64::new(last_ms),
            },
            rx,
        )
    }

    /// Reproduces the bug: a session whose remote peer has gone silent must be
    /// reclaimed once it has been idle for `SESSION_IDLE_TIMEOUT`, *even though*
    /// its datagram channel is still open. The previous reaper only checked
    /// `tx.is_closed()`, so it kept such sessions forever (the reported leak).
    #[test]
    fn idle_session_past_timeout_is_reaped() {
        let sessions: DashMap<SocketAddr, UdpSession> = DashMap::new();
        let (s, _rx) = session(0); // last activity at t=0; hold _rx to keep tx open
        sessions.insert(addr(40000), s);

        // Just under the timeout: still alive.
        assert_eq!(
            reap_idle_sessions(&sessions, timeout_ms() - 1, SESSION_IDLE_TIMEOUT),
            0
        );
        assert_eq!(sessions.len(), 1);

        // Past the timeout: reclaimed despite the channel being open.
        assert_eq!(
            reap_idle_sessions(&sessions, timeout_ms() + 1, SESSION_IDLE_TIMEOUT),
            1
        );
        assert!(sessions.is_empty());
    }

    /// Inbound traffic (a `touch`) resets the idle clock, so the session is
    /// only reclaimed once it has *again* been silent for the full timeout.
    #[test]
    fn touch_resets_idle_and_prevents_reaping() {
        let sessions: DashMap<SocketAddr, UdpSession> = DashMap::new();
        let key = addr(40001);
        let (s, _rx) = session(0);
        sessions.insert(key, s);

        // Remote sends a datagram near the original deadline → activity refreshed.
        let touched_at = timeout_ms() - 1;
        sessions.get(&key).unwrap().touch(touched_at);

        // Almost a full timeout after the touch: still within the window → kept.
        let now = touched_at + (timeout_ms() - 1);
        assert_eq!(reap_idle_sessions(&sessions, now, SESSION_IDLE_TIMEOUT), 0);
        assert_eq!(sessions.len(), 1);

        // A full timeout after the last touch with no new traffic → reclaimed.
        let now = touched_at + timeout_ms();
        assert_eq!(reap_idle_sessions(&sessions, now, SESSION_IDLE_TIMEOUT), 1);
        assert!(sessions.is_empty());
    }

    /// A proxy task that has exited drops its receiver, closing the channel.
    /// Such dead sessions are reclaimed regardless of how recently they were active.
    #[test]
    fn closed_channel_session_is_reaped_regardless_of_idle() {
        let sessions: DashMap<SocketAddr, UdpSession> = DashMap::new();
        let (s, rx) = session(0);
        sessions.insert(addr(40002), s);
        drop(rx); // proxy task "ended"

        // now == last activity (not idle at all), yet it is still reclaimed.
        assert_eq!(reap_idle_sessions(&sessions, 0, SESSION_IDLE_TIMEOUT), 1);
        assert!(sessions.is_empty());
    }

    /// A session well within the idle window is never reclaimed.
    #[test]
    fn active_session_is_kept() {
        let sessions: DashMap<SocketAddr, UdpSession> = DashMap::new();
        let (s, _rx) = session(1_000);
        sessions.insert(addr(40003), s);

        assert_eq!(
            reap_idle_sessions(&sessions, 1_000, SESSION_IDLE_TIMEOUT),
            0
        );
        assert_eq!(
            reap_idle_sessions(&sessions, 5_000, SESSION_IDLE_TIMEOUT),
            0
        );
        assert_eq!(sessions.len(), 1);
    }
}
