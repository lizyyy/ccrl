//! Database model types for dashboard persistence.

use chrono::{DateTime, Utc};
use serde::Serialize;
use sqlx::FromRow;
use uuid::Uuid;

/// A provisioned API token (hashed for storage).
#[derive(Debug, Clone, Serialize, FromRow)]
pub struct Token {
    pub id: String,
    /// SHA-256 hex digest of the raw token value.
    pub token_hash: String,
    /// Human-readable label for the token.
    pub label: String,
    pub created_at: DateTime<Utc>,
    pub last_used_at: Option<DateTime<Utc>>,
    /// Optional comma-separated list of subdomain patterns this token may use.
    /// `None` means unrestricted (token may register any subdomain / protocol).
    pub scope: Option<String>,

    // ── Platform billing fields (Phase 1) ─────────────────────────────────
    /// User that owns this token. `None` for admin and agent tokens (legacy).
    /// Limit checks are skipped when this is `None` for backwards compatibility.
    pub user_id: Option<Uuid>,
    /// Hard expiry timestamp. `None` means no expiry (human PAYG tokens).
    pub expires_at: Option<DateTime<Utc>>,
    /// Tier identifier: "free" | "payg" | "micro" | "standard" | "project".
    pub tier: Option<String>,
    /// Maximum number of simultaneously open tunnels. `None` means unlimited.
    pub tunnel_limit: Option<i32>,
    /// Token lifecycle status. `"active"` | `"suspended"` | `"revoked"`.
    pub status: String,
    /// When `true`: bypasses `expires_at` and `tunnel_limit` checks entirely.
    /// `status` is still enforced. Used for admin/testing/early-adopter tokens.
    pub unlimited: bool,
}

impl Token {
    /// Reason this token must be rejected at authentication time, or `None`
    /// if it is currently valid.
    ///
    /// Shared by every auth path (the control-plane WebSocket handshake and
    /// the dashboard HTTP API) so the rules stay consistent:
    /// - `status` must be `"active"`; any other value
    ///   (`"suspended"` / `"revoked"` / `"banned"`) is rejected. Enforced
    ///   even for `unlimited` tokens.
    /// - A past `expires_at` rejects the token — **unless** `unlimited` is
    ///   `true`, which bypasses expiry. This matches the `tokens.unlimited`
    ///   contract documented in migration 0006.
    pub fn auth_rejection_reason(&self) -> Option<&'static str> {
        if self.status != "active" {
            return Some("token is suspended or revoked");
        }
        if !self.unlimited {
            if let Some(exp) = self.expires_at {
                if Utc::now() > exp {
                    return Some("token has expired");
                }
            }
        }
        None
    }
}

/// One lifecycle record per tunnel registration.
#[derive(Debug, Clone, Serialize, FromRow)]
pub struct TunnelLog {
    pub id: String,
    pub tunnel_id: String,
    /// "http" or "tcp"
    pub protocol: String,
    /// Subdomain (HTTP) or port string (TCP).
    pub label: String,
    pub session_id: String,
    /// DB token ID that opened this tunnel; `None` for admin-token sessions.
    pub token_id: Option<String>,
    pub registered_at: DateTime<Utc>,
    pub unregistered_at: Option<DateTime<Utc>>,
}

/// A token record with its historical tunnel registration count.
#[derive(Debug, Clone, Serialize, FromRow)]
pub struct TokenWithCount {
    pub id: String,
    pub token_hash: String,
    pub label: String,
    pub created_at: DateTime<Utc>,
    pub last_used_at: Option<DateTime<Utc>>,
    pub scope: Option<String>,
    pub tunnel_count: i64,
    // Platform billing fields
    pub user_id: Option<Uuid>,
    pub expires_at: Option<DateTime<Utc>>,
    pub tier: Option<String>,
    pub tunnel_limit: Option<i32>,
    pub status: String,
    pub unlimited: bool,
}

/// A tunnel_log row joined with the owning token's label.
/// Returned by the `GET /api/history` endpoint.
#[derive(Debug, Clone, Serialize, FromRow)]
pub struct TunnelLogEntry {
    pub id: String,
    pub tunnel_id: String,
    /// "http" or "tcp"
    pub protocol: String,
    /// Subdomain (HTTP) or port string (TCP).
    pub label: String,
    pub session_id: String,
    /// DB token id — `None` for admin-token sessions.
    pub token_id: Option<String>,
    /// Human-readable label from the `tokens` table (populated by LEFT JOIN).
    pub token_label: Option<String>,
    pub registered_at: DateTime<Utc>,
    pub unregistered_at: Option<DateTime<Utc>>,
    /// Region that hosted this tunnel (e.g. "eu", "us"). `None` for pre-Phase-3 rows.
    pub region_id: Option<String>,
}

/// A plan row with its live subscriber count.
/// Returned by `GET /api/admin/plans`.
#[derive(Debug, Clone, Serialize, FromRow)]
pub struct AdminPlan {
    pub id: Uuid,
    pub name: String,
    pub billing_model: String,
    pub monthly_price_cents: i32,
    pub max_tunnels: Option<i32>,
    pub max_connections: i32,
    pub rate_limit_rps: i32,
    pub bandwidth_limit_gb: Option<i32>,
    pub history_days: i32,
    pub is_active: bool,
    /// Number of subscriptions with `status = 'active'` on this plan.
    pub subscriber_count: i64,
}

/// A tunnel_log row enriched with usage counters for admin inspection.
/// Extends `TunnelLogEntry` with `bytes_proxied`, `request_count`, and `user_id`.
/// Returned by `GET /api/admin/users/:id/tunnels`.
#[derive(Debug, Clone, Serialize, FromRow)]
pub struct AdminTunnelEntry {
    pub id: String,
    pub tunnel_id: String,
    pub protocol: String,
    pub label: String,
    pub session_id: String,
    pub token_id: Option<String>,
    pub token_label: Option<String>,
    pub registered_at: DateTime<Utc>,
    pub unregistered_at: Option<DateTime<Utc>>,
    pub region_id: Option<String>,
    pub bytes_proxied: i64,
    pub request_count: i64,
    pub user_id: Option<Uuid>,
}

/// A row from the `regions` table.
#[derive(Debug, Clone, Serialize, FromRow)]
pub struct Region {
    pub id: String,
    pub name: String,
    pub location: String,
    pub host: String,
    pub control_port: i32,
    pub active: bool,
}

/// A single captured HTTP request/response pair.
#[derive(Debug, Clone, Serialize, FromRow)]
pub struct CapturedRequest {
    pub id: String,
    pub tunnel_id: String,
    pub conn_id: String,
    pub method: String,
    pub path: String,
    pub status: i64,
    pub request_bytes: i64,
    pub response_bytes: i64,
    pub duration_ms: i64,
    pub captured_at: DateTime<Utc>,
    /// Full request headers + body stored as JSON (may be None for large bodies).
    pub request_body: Option<String>,
    /// Full response headers + body stored as JSON (may be None for large bodies).
    pub response_body: Option<String>,
}

impl CapturedRequest {
    /// Synthetic UUID from the id string field.
    pub fn uuid(&self) -> Option<Uuid> {
        self.id.parse().ok()
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use chrono::Duration;

    /// Build a `Token` with only the fields that `auth_rejection_reason`
    /// inspects; everything else is filler.
    fn token(status: &str, expires_at: Option<DateTime<Utc>>, unlimited: bool) -> Token {
        Token {
            id: "id".into(),
            token_hash: "hash".into(),
            label: "label".into(),
            created_at: Utc::now(),
            last_used_at: None,
            scope: None,
            user_id: None,
            expires_at,
            tier: None,
            tunnel_limit: None,
            status: status.into(),
            unlimited,
        }
    }

    #[test]
    fn active_token_is_accepted() {
        // No expiry.
        assert_eq!(token("active", None, false).auth_rejection_reason(), None);
        // Future expiry is still valid.
        assert_eq!(
            token("active", Some(Utc::now() + Duration::hours(1)), false).auth_rejection_reason(),
            None
        );
    }

    #[test]
    fn suspended_token_is_rejected() {
        assert_eq!(
            token("suspended", None, false).auth_rejection_reason(),
            Some("token is suspended or revoked")
        );
    }

    #[test]
    fn revoked_or_banned_token_is_rejected() {
        // Any non-"active" status is rejected with the same reason.
        for status in ["revoked", "banned", "disabled"] {
            assert_eq!(
                token(status, None, false).auth_rejection_reason(),
                Some("token is suspended or revoked"),
                "status {status:?} must be rejected"
            );
        }
    }

    #[test]
    fn expired_token_is_rejected() {
        assert_eq!(
            token("active", Some(Utc::now() - Duration::hours(1)), false).auth_rejection_reason(),
            Some("token has expired")
        );
    }

    #[test]
    fn unlimited_token_bypasses_expiry() {
        // Expired, but `unlimited` bypasses the expiry check.
        assert_eq!(
            token("active", Some(Utc::now() - Duration::hours(1)), true).auth_rejection_reason(),
            None
        );
    }

    #[test]
    fn unlimited_does_not_bypass_status() {
        // `status` is enforced even for unlimited tokens.
        assert_eq!(
            token("suspended", Some(Utc::now() + Duration::hours(1)), true).auth_rejection_reason(),
            Some("token is suspended or revoked")
        );
    }
}
