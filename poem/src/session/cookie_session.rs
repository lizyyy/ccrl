use std::{collections::BTreeMap, sync::Arc};

use serde_json::Value;

use crate::{
    Endpoint, Middleware, Request, Result,
    middleware::{CookieJarManager, CookieJarManagerEndpoint},
    session::{CookieConfig, Session, SessionStatus},
};

/// Middleware for client-side(cookie) session.
pub struct CookieSession {
    config: Arc<CookieConfig>,
}

impl CookieSession {
    /// Create a `CookieSession` middleware.
    ///
    /// It stores the session data in a single cookie, and the serialized
    /// session data cannot exceed 4k bytes.
    pub fn new(config: CookieConfig) -> Self {
        Self {
            config: Arc::new(config),
        }
    }
}

impl<E: Endpoint> Middleware<E> for CookieSession {
    type Output = CookieJarManagerEndpoint<CookieSessionEndpoint<E>>;

    fn transform(&self, ep: E) -> Self::Output {
        CookieJarManager::new().transform(CookieSessionEndpoint {
            inner: ep,
            config: self.config.clone(),
        })
    }
}

/// Endpoint for `CookieSession` middleware.
pub struct CookieSessionEndpoint<E> {
    inner: E,
    config: Arc<CookieConfig>,
}

impl<E: Endpoint> Endpoint for CookieSessionEndpoint<E> {
    type Output = E::Output;

    async fn call(&self, mut req: Request) -> Result<Self::Output> {
        let cookie_jar = req.cookie().clone();
        let raw_value = self.config.get_cookie_value(&cookie_jar);
        let entries = raw_value.as_deref().and_then(|value| {
            #[cfg(not(feature = "sonic-rs"))]
            {
                serde_json::from_str::<BTreeMap<String, Value>>(value).ok()
            }
            #[cfg(feature = "sonic-rs")]
            {
                sonic_rs::from_str::<BTreeMap<String, Value>>(value).ok()
            }
        });
        // The cookie is present but could not be deserialized (for example, it
        // was written by an older, incompatible version). Treat it as corrupted
        // so it can be cleared from the client even when the session is
        // otherwise left untouched during this request.
        let corrupted = raw_value.is_some() && entries.is_none();
        let session = entries.map(Session::new).unwrap_or_default();

        req.extensions_mut().insert(session.clone());
        let resp = self.inner.call(req).await?;

        match session.status() {
            SessionStatus::Changed | SessionStatus::Renewed => {
                let value = {
                    #[cfg(not(feature = "sonic-rs"))]
                    {
                        serde_json::to_string(&session.entries()).unwrap_or_default()
                    }
                    #[cfg(feature = "sonic-rs")]
                    {
                        sonic_rs::to_string(&session.entries()).unwrap_or_default()
                    }
                };
                self.config.set_cookie_value(&cookie_jar, &value);
            }
            SessionStatus::Purged => {
                self.config.remove_cookie(&cookie_jar);
            }
            SessionStatus::Unchanged => {
                if corrupted {
                    self.config.remove_cookie(&cookie_jar);
                }
            }
        };

        Ok(resp)
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::{
        EndpointExt, Route,
        session::test_harness::{TestClient, index},
    };

    #[tokio::test]
    async fn cookie_session() {
        let app = Route::new()
            .at("/:action", index)
            .with(CookieSession::new(CookieConfig::default()));
        let mut client = TestClient::default();

        client.call(&app, 0).await;
        client.assert_cookies(vec![]);

        client.call(&app, 1).await;
        client.assert_cookies(vec![("poem-session", r#"{"a":10,"b":20}"#)]);

        client.call(&app, 2).await;
        client.assert_cookies(vec![("poem-session", r#"{"a":10,"b":20,"c":30}"#)]);

        client.call(&app, 7).await;

        client.call(&app, 6).await;
        client.assert_cookies(vec![("poem-session", r#"{"a":10,"b":20,"c":30}"#)]);

        client.call(&app, 3).await;
        client.assert_cookies(vec![("poem-session", r#"{"a":10,"c":30}"#)]);

        client.call(&app, 4).await;
        client.assert_cookies(vec![("poem-session", r#"{}"#)]);

        client.call(&app, 5).await;
        client.assert_cookies(vec![]);
    }

    #[tokio::test]
    async fn corrupted_cookie_is_cleared() {
        let app = Route::new()
            .at("/:action", index)
            .with(CookieSession::new(CookieConfig::default()));
        let mut client = TestClient::default();

        // A session cookie left over from an older, incompatible version that
        // can no longer be deserialized.
        client.set_raw_cookie("poem-session", "not-a-valid-session");

        // The request does not touch the session, but the corrupted cookie must
        // still be cleared from the client instead of lingering forever.
        client.call(&app, 0).await;
        client.assert_cookies(vec![]);
    }

    #[tokio::test]
    async fn corrupted_cookie_is_overwritten() {
        let app = Route::new()
            .at("/:action", index)
            .with(CookieSession::new(CookieConfig::default()));
        let mut client = TestClient::default();

        client.set_raw_cookie("poem-session", "not-a-valid-session");

        // Writing to the session replaces the corrupted cookie with a fresh,
        // valid value.
        client.call(&app, 1).await;
        client.assert_cookies(vec![("poem-session", r#"{"a":10,"b":20}"#)]);
    }
}
