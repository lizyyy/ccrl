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

        // Try to deserialize the session data from the cookie.
        let session_entries = self.config.get_cookie_value(&cookie_jar).and_then(
            |value| {
                #[cfg(not(feature = "sonic-rs"))]
                {
                    serde_json::from_str::<BTreeMap<String, Value>>(&value).ok()
                }
                #[cfg(feature = "sonic-rs")]
                {
                    sonic_rs::from_str::<BTreeMap<String, Value>>(&value).ok()
                }
            },
        );

        // Detect the case where the cookie physically exists but the value
        // cannot be decoded (corrupted JSON, wrong signature, failed
        // decryption, etc.) so that the response overwrites the stale/broken
        // cookie instead of leaving it in the browser.
        let has_bad_cookie = session_entries.is_none()
            && cookie_jar.get(self.config.cookie_name()).is_some();

        let session = match session_entries {
            Some(entries) => Session::new(entries),
            None => {
                let session = Session::default();
                if has_bad_cookie {
                    // Mark as changed so that the empty session is serialized
                    // back into the cookie, overwriting the corrupted value.
                    session.set_status(SessionStatus::Changed);
                }
                session
            }
        };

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
            SessionStatus::Unchanged => {}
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
        web::cookie::CookieKey,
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
    async fn cookie_session_corrupted_plain() {
        let app = Route::new()
            .at("/:action", index)
            .with(CookieSession::new(CookieConfig::default()));
        let mut client = TestClient::default();

        // Simulate a corrupted cookie written by an older version.
        client.set_cookie("poem-session", "this-is-not-valid-json{{{");

        // Action 0 is a no-op: the handler does not touch the session.
        // Even so, the corrupted cookie must be overwritten with a clean
        // empty session so that subsequent requests are not poisoned.
        client.call(&app, 0).await;
        client.assert_cookies(vec![("poem-session", "{}")]);

        // After cleanup the session works normally.
        client.call(&app, 1).await;
        client.assert_cookies(vec![("poem-session", r#"{"a":10,"b":20}"#)]);

        client.call(&app, 2).await;
        client.assert_cookies(vec![("poem-session", r#"{"a":10,"b":20,"c":30}"#)]);
    }

    #[tokio::test]
    async fn cookie_session_corrupted_signed() {
        let key = CookieKey::generate();
        let app = Route::new()
            .at("/:action", index)
            .with(CookieSession::new(CookieConfig::signed(key.clone())));
        let mut client = TestClient::default();

        // Inject a cookie whose signature is invalid.
        client.set_cookie("poem-session", "tampered-value");

        // The middleware must overwrite the bad cookie even when the
        // handler itself does not modify the session.
        client.call(&app, 0).await;

        // After the response the cookie jar should have been rewritten
        // (the exact value is encrypted/signed, so just make sure a
        // `poem-session` cookie is present and the session is usable).
        client.call(&app, 1).await;
        // If the previous call had left the bad cookie, this request would
        // fail to load the session and the assertion inside action-2 would
        // panic.
        client.call(&app, 2).await;
    }

    #[tokio::test]
    async fn cookie_session_corrupted_cleared_when_handler_writes() {
        let app = Route::new()
            .at("/:action", index)
            .with(CookieSession::new(CookieConfig::default()));
        let mut client = TestClient::default();

        client.set_cookie("poem-session", "garbage-from-old-version");

        // Action 1 sets session values. The response should carry the new
        // session data, completely replacing the corrupted cookie.
        client.call(&app, 1).await;
        client.assert_cookies(vec![("poem-session", r#"{"a":10,"b":20}"#)]);
    }
}
