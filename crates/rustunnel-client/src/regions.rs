//! Multi-region support: region discovery, latency probing, and server selection.
//!
//! Resolution order when choosing a server:
//!   1. `--region <id>`  → connect directly to `<id>.edge.rustunnel.com:4040`, no probe
//!   2. `--region auto` or `region: auto` in config → probe all regions, pick nearest
//!   3. No region preference → return `config.server` unchanged (backward compat)
//!
//! Region list is loaded via three-tier fallback:
//!   1. `~/.rustunnel/regions.json` if fresh (< 24 h)
//!   2. `GET https://<host>:8443/api/regions` (dashboard API, no auth required)
//!   3. Hardcoded built-in list compiled into the binary

use std::path::PathBuf;
use std::time::{Duration, Instant};

use chrono::{DateTime, Utc};
use serde::{Deserialize, Serialize};

use crate::error;

// ── types ─────────────────────────────────────────────────────────────────────

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct RegionInfo {
    pub id: String,
    pub name: String,
    pub location: String,
    pub host: String,
    pub control_port: u16,
}

/// Wire format returned by `GET /api/regions`.
#[derive(Debug, Deserialize)]
struct ApiRegion {
    id: String,
    name: String,
    location: String,
    host: String,
    control_port: u16,
    active: bool,
}

#[derive(Serialize, Deserialize)]
struct RegionCache {
    fetched_at: DateTime<Utc>,
    regions: Vec<RegionInfo>,
}

// ── built-in fallback ─────────────────────────────────────────────────────────

fn builtin_regions() -> Vec<RegionInfo> {
    vec![
        RegionInfo {
            id: "eu".into(),
            name: "Europe".into(),
            location: "Helsinki, FI".into(),
            host: "eu.edge.rustunnel.com".into(),
            control_port: 4040,
        },
        RegionInfo {
            id: "us".into(),
            name: "US East".into(),
            location: "Hillsboro, OR".into(),
            host: "us.edge.rustunnel.com".into(),
            control_port: 4040,
        },
        RegionInfo {
            id: "ap".into(),
            name: "Asia Pacific".into(),
            location: "Singapore".into(),
            host: "ap.edge.rustunnel.com".into(),
            control_port: 4040,
        },
    ]
}

// ── cache ─────────────────────────────────────────────────────────────────────

fn cache_path() -> Option<PathBuf> {
    dirs::home_dir().map(|h| h.join(".rustunnel").join("regions.json"))
}

fn load_cache() -> Option<Vec<RegionInfo>> {
    let raw = std::fs::read_to_string(cache_path()?).ok()?;
    let cache: RegionCache = serde_json::from_str(&raw).ok()?;
    let age = Utc::now().signed_duration_since(cache.fetched_at);
    if age < chrono::Duration::hours(24) {
        Some(cache.regions)
    } else {
        None
    }
}

fn save_cache(regions: &[RegionInfo]) {
    let Some(path) = cache_path() else { return };
    let cache = RegionCache {
        fetched_at: Utc::now(),
        regions: regions.to_vec(),
    };
    if let Ok(json) = serde_json::to_string_pretty(&cache) {
        let _ = std::fs::write(path, json);
    }
}

// ── region list resolution ────────────────────────────────────────────────────

/// Load the region list: cache → API → built-in fallback.
async fn load_regions(bootstrap_host: &str, insecure: bool) -> Vec<RegionInfo> {
    if let Some(cached) = load_cache() {
        return cached;
    }
    match fetch_regions(bootstrap_host, insecure).await {
        Ok(regions) => {
            save_cache(&regions);
            regions
        }
        Err(_) => builtin_regions(),
    }
}

/// Fetch the region list from the dashboard API of the given host.
async fn fetch_regions(host: &str, insecure: bool) -> Result<Vec<RegionInfo>, reqwest::Error> {
    let url = format!("https://{host}:8443/api/regions");
    let client = reqwest::Client::builder()
        .danger_accept_invalid_certs(insecure)
        .timeout(Duration::from_secs(5))
        .build()?;
    let regions: Vec<ApiRegion> = client.get(&url).send().await?.json().await?;
    Ok(regions
        .into_iter()
        .filter(|r| r.active)
        .map(|r| RegionInfo {
            id: r.id,
            name: r.name,
            location: r.location,
            host: r.host,
            control_port: r.control_port,
        })
        .collect())
}

// ── latency probing ───────────────────────────────────────────────────────────

/// TCP-connect to host:port and return the round-trip time.
///
/// Returns `Some(rtt)` when the connection succeeds, and `None` when it times
/// out or is refused. Unreachable regions report `None` so the caller can
/// exclude them from auto-select entirely (rather than letting a sentinel
/// latency make a dead edge look merely "slow").
async fn probe_latency(host: &str, port: u16) -> Option<Duration> {
    let addr = format!("{host}:{port}");
    let start = Instant::now();
    match tokio::time::timeout(
        Duration::from_secs(3),
        tokio::net::TcpStream::connect(&addr),
    )
    .await
    {
        Ok(Ok(_)) => Some(start.elapsed()),
        _ => None,
    }
}

/// Pick the nearest *reachable* region from a set of probe results.
///
/// Regions whose probe returned `None` (timed out or refused) are excluded, so
/// an unreachable edge can never be selected. Returns an error when no region
/// was reachable, instead of silently handing back a dead edge.
fn pick_nearest<'a>(
    regions: &'a [RegionInfo],
    latencies: &[Option<Duration>],
) -> error::Result<(&'a RegionInfo, Duration)> {
    regions
        .iter()
        .zip(latencies.iter())
        .filter_map(|(r, &d)| d.map(|rtt| (r, rtt)))
        .min_by_key(|(_, rtt)| rtt.as_millis())
        .ok_or_else(|| {
            error::Error::Connection(
                "auto-select found no reachable region (all edges timed out or \
                 refused the connection); pass --server <host:port> or \
                 --region <eu|us|ap> to choose an edge manually"
                    .into(),
            )
        })
}

/// Probe all regions in parallel and return the server address of the nearest.
async fn auto_select(bootstrap_host: &str, insecure: bool) -> error::Result<String> {
    let regions = load_regions(bootstrap_host, insecure).await;

    eprint!("  Selecting nearest region…");

    let probes: Vec<_> = regions
        .iter()
        .map(|r| {
            let host = r.host.clone();
            let port = r.control_port;
            async move { probe_latency(&host, port).await }
        })
        .collect();

    let latencies = futures_util::future::join_all(probes).await;

    // Print all results on one line ("timeout" marks unreachable edges).
    for (r, d) in regions.iter().zip(latencies.iter()) {
        match d {
            Some(d) => eprint!(" {} {}ms ·", r.id, d.as_millis()),
            None => eprint!(" {} timeout ·", r.id),
        }
    }

    match pick_nearest(&regions, &latencies) {
        Ok((best, rtt)) => {
            eprintln!(" → {} ({}) {}ms", best.id, best.location, rtt.as_millis());
            Ok(format!("{}:{}", best.host, best.control_port))
        }
        Err(e) => {
            eprintln!(" → no reachable region");
            Err(e)
        }
    }
}

// ── public API ────────────────────────────────────────────────────────────────

/// Extract the hostname from a `host:port` string.
fn extract_host(server: &str) -> &str {
    server.split(':').next().unwrap_or(server)
}

/// Returns the server address (`host:port`) for a known managed region ID.
///
/// Looks up the built-in region list. Returns `None` for unknown IDs
/// (caller should prompt or probe).
pub fn server_for_region(region_id: &str) -> Option<String> {
    builtin_regions()
        .iter()
        .find(|r| r.id == region_id)
        .map(|r| format!("{}:{}", r.host, r.control_port))
}

/// Probe all regions and return the server address of the nearest one.
///
/// This is the same logic as `auto_select` but exposed for use by the setup
/// wizard (which doesn't have a bootstrap host from config yet).
pub async fn auto_select_nearest() -> error::Result<String> {
    // Use built-in regions directly — during setup there's no config to read.
    let regions = builtin_regions();

    eprint!("  Selecting nearest region…");

    let probes: Vec<_> = regions
        .iter()
        .map(|r| {
            let host = r.host.clone();
            let port = r.control_port;
            async move { probe_latency(&host, port).await }
        })
        .collect();

    let latencies = futures_util::future::join_all(probes).await;

    for (r, d) in regions.iter().zip(latencies.iter()) {
        match d {
            Some(d) => eprint!(" {} {}ms ·", r.id, d.as_millis()),
            None => eprint!(" {} timeout ·", r.id),
        }
    }

    match pick_nearest(&regions, &latencies) {
        Ok((best, rtt)) => {
            eprintln!(" → {} ({}) {}ms", best.id, best.location, rtt.as_millis());
            Ok(format!("{}:{}", best.host, best.control_port))
        }
        Err(e) => {
            eprintln!(" → no reachable region");
            Err(e)
        }
    }
}

/// Resolve the control-plane server address to connect to.
///
/// - `config_server`: current value of `ClientConfig::server` (e.g. `"eu.edge.rustunnel.com:4040"`)
/// - `region_flag`: value of `--region` CLI flag, if provided
/// - `config_region`: value of `region:` from config file, if set
/// - `insecure`: whether to skip TLS verification for the region API fetch
///
/// Returns a `"host:port"` string ready to pass to `control::connect`.
pub async fn resolve_server(
    config_server: &str,
    region_flag: Option<&str>,
    config_region: Option<&str>,
    insecure: bool,
) -> error::Result<String> {
    let effective = region_flag.or(config_region);

    match effective {
        // Explicit region ID: connect directly, skip probing
        Some(r) if r != "auto" => {
            let host = extract_host(config_server);
            let regions = load_regions(host, insecure).await;
            if let Some(info) = regions.iter().find(|ri| ri.id == r) {
                eprintln!("  Region: {} ({})", info.name, info.location);
                return Ok(format!("{}:{}", info.host, info.control_port));
            }
            // Unknown ID — warn and fall back to auto-select
            eprintln!("  Unknown region '{r}', falling back to auto-select");
            auto_select(host, insecure).await
        }

        // "auto" or any other value: probe and pick nearest
        Some(_) => {
            let host = extract_host(config_server);
            auto_select(host, insecure).await
        }

        // No preference: return config.server unchanged (backward compat)
        None => Ok(config_server.to_string()),
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn region(id: &str) -> RegionInfo {
        RegionInfo {
            id: id.into(),
            name: id.to_uppercase(),
            location: format!("{id}-loc"),
            host: format!("{id}.edge.rustunnel.com"),
            control_port: 4040,
        }
    }

    #[test]
    fn pick_nearest_errors_when_all_regions_unreachable() {
        let regions = vec![region("eu"), region("us"), region("ap")];
        let latencies = vec![None, None, None];

        let err = pick_nearest(&regions, &latencies).unwrap_err();
        assert!(matches!(err, error::Error::Connection(_)));
    }

    #[test]
    fn pick_nearest_skips_unreachable_regions() {
        // Only the middle region answered; the unreachable ones must never win.
        let regions = vec![region("eu"), region("us"), region("ap")];
        let latencies = vec![None, Some(Duration::from_millis(50)), None];

        let (best, rtt) = pick_nearest(&regions, &latencies).unwrap();
        assert_eq!(best.id, "us");
        assert_eq!(rtt, Duration::from_millis(50));
    }

    #[test]
    fn pick_nearest_picks_lowest_latency_reachable_region() {
        let regions = vec![region("eu"), region("us"), region("ap")];
        let latencies = vec![
            Some(Duration::from_millis(120)),
            Some(Duration::from_millis(30)),
            Some(Duration::from_millis(80)),
        ];

        let (best, _) = pick_nearest(&regions, &latencies).unwrap();
        assert_eq!(best.id, "us");
    }
}
