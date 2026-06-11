use std::str::FromStr;

use http::{Uri, uri::PathAndQuery};
use regex::Regex;

use crate::{Endpoint, Middleware, Request, Result};

/// Determines the behavior of the [`NormalizePath`] middleware.
#[derive(Debug, Clone, Copy, Default)]
pub enum TrailingSlash {
    /// Trim trailing slashes from the end of the path.
    #[default]
    Trim,

    /// Only merge any present multiple trailing slashes.
    MergeOnly,

    /// Always add a trailing slash to the end of the path.
    Always,
}

/// Middleware for normalizing a request's path so that routes can be matched
/// more flexibly.
///
/// # Example
///
/// ```
/// use poem::{
///     Endpoint, EndpointExt, Request, Route, get, handler,
///     http::{StatusCode, Uri},
///     middleware::{NormalizePath, TrailingSlash},
///     test::TestClient,
/// };
///
/// #[handler]
/// fn index() -> &'static str {
///     "hello"
/// }
///
/// let app = Route::new()
///     .at("/foo/bar", get(index))
///     .with(NormalizePath::new(TrailingSlash::Trim));
/// let cli = TestClient::new(app);
///
/// # tokio::runtime::Runtime::new().unwrap().block_on(async {
/// let resp = cli.get("/foo/bar/").send().await;
/// resp.assert_status_is_ok();
/// resp.assert_text("hello").await;
/// # });
/// ```
pub struct NormalizePath(TrailingSlash);

impl NormalizePath {
    /// Create new `NormalizePath` middleware with the specified trailing slash
    /// style.
    pub fn new(style: TrailingSlash) -> Self {
        Self(style)
    }
}

impl<E: Endpoint> Middleware<E> for NormalizePath {
    type Output = NormalizePathEndpoint<E>;

    fn transform(&self, ep: E) -> Self::Output {
        NormalizePathEndpoint {
            inner: ep,
            merge_slash: Regex::new("//+").unwrap(),
            style: self.0,
        }
    }
}

/// Endpoint for the NormalizePath middleware.
pub struct NormalizePathEndpoint<E> {
    inner: E,
    merge_slash: Regex,
    style: TrailingSlash,
}

impl<E: Endpoint> Endpoint for NormalizePathEndpoint<E> {
    type Output = E::Output;

    async fn call(&self, mut req: Request) -> Result<Self::Output> {
        let original_path = req
            .uri()
            .path_and_query()
            .map(|x| x.path())
            .unwrap_or_default();

        if !original_path.is_empty() {
            // Merge duplicate slashes first so that the trailing-slash policy
            // operates on a clean, canonical path rather than the raw input.
            let merged = self.merge_slash.replace_all(original_path, "/");
            let merged = if merged.is_empty() { "/" } else { merged.as_ref() };

            let path = match self.style {
                TrailingSlash::Always => {
                    if merged.ends_with('/') {
                        merged.to_string()
                    } else {
                        format!("{merged}/")
                    }
                }
                TrailingSlash::MergeOnly => merged.to_string(),
                TrailingSlash::Trim => merged.trim_end_matches('/').to_string(),
            };

            let path = if path.is_empty() { "/" } else { path.as_str() };

            if path != original_path {
                let (mut parts, body) = req.into_parts();
                let mut uri_parts = parts.uri.into_parts();
                // Preserve the original query string verbatim.
                let query = uri_parts.path_and_query.as_ref().and_then(|pq| pq.query());
                let path_and_query = match query {
                    Some(query) => format!("{path}?{query}"),
                    None => path.to_string(),
                };
                uri_parts.path_and_query =
                    Some(PathAndQuery::from_str(&path_and_query).unwrap());

                let new_uri = Uri::from_parts(uri_parts).unwrap();
                parts.uri = new_uri;

                req = Request::from_parts(parts, body);
            }
        }

        self.inner.call(req).await
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::{EndpointExt, Route, endpoint::make_sync, http::StatusCode, test::TestClient};

    #[tokio::test]
    async fn trim_trailing_slashes() {
        let ep = Route::new()
            .at("/", make_sync(|_| ()))
            .at("/v1/something", make_sync(|_| ()))
            .at(
                "/v2/something",
                make_sync(|req| {
                    assert_eq!(
                        req.uri().path_and_query().as_ref().and_then(|q| q.query()),
                        Some("query=test")
                    )
                }),
            )
            .with(NormalizePath::new(TrailingSlash::Trim));
        let cli = TestClient::new(ep);

        let test_uris = [
            "/",
            "///",
            "/v1/something",
            "/v1/something/",
            "/v1/something////",
            "//v1//something",
            "//v1//something//",
            "/v2/something?query=test",
            "/v2/something/?query=test",
            "/v2/something////?query=test",
            "//v2//something?query=test",
            "//v2//something//?query=test",
        ];

        for uri in test_uris {
            let resp = cli.get(uri).send().await;
            assert!(resp.0.status().is_success(), "Failed uri: {uri}");
        }
    }

    #[tokio::test]
    async fn trim_root_trailing_slashes_with_query() {
        let ep = Route::new()
            .at(
                "/",
                make_sync(|req| {
                    assert_eq!(
                        req.uri().path_and_query().as_ref().and_then(|q| q.query()),
                        Some("query=test")
                    )
                }),
            )
            .with(NormalizePath::new(TrailingSlash::Trim));
        let cli = TestClient::new(ep);
        let test_uris = ["/?query=test", "//?query=test", "///?query=test"];

        for uri in test_uris {
            let resp = cli.get(uri).send().await;
            assert!(resp.0.status().is_success(), "Failed uri: {uri}");
        }
    }

    #[tokio::test]
    async fn ensure_trailing_slash() {
        let ep = Route::new()
            .at("/", make_sync(|_| ()))
            .at("/v1/something/", make_sync(|_| ()))
            .at(
                "/v2/something/",
                make_sync(|req| {
                    assert_eq!(
                        req.uri().path_and_query().as_ref().and_then(|q| q.query()),
                        Some("query=test")
                    )
                }),
            )
            .with(NormalizePath::new(TrailingSlash::Always));
        let cli = TestClient::new(ep);

        let test_uris = [
            "/",
            "///",
            "/v1/something",
            "/v1/something/",
            "/v1/something////",
            "//v1//something",
            "//v1//something//",
            "/v2/something?query=test",
            "/v2/something/?query=test",
            "/v2/something////?query=test",
            "//v2//something?query=test",
            "//v2//something//?query=test",
        ];

        for uri in test_uris {
            let resp = cli.get(uri).send().await;
            assert!(resp.0.status().is_success(), "Failed uri: {uri}");
        }
    }

    #[tokio::test]
    async fn ensure_root_trailing_slash_with_query() {
        let ep = Route::new()
            .at(
                "/",
                make_sync(|req| {
                    assert_eq!(
                        req.uri().path_and_query().as_ref().and_then(|q| q.query()),
                        Some("query=test")
                    )
                }),
            )
            .with(NormalizePath::new(TrailingSlash::Always));
        let cli = TestClient::new(ep);

        let test_uris = ["/?query=test", "//?query=test", "///?query=test"];

        for uri in test_uris {
            let resp = cli.get(uri).send().await;
            assert!(resp.0.status().is_success(), "Failed uri: {uri}");
        }
    }

    #[tokio::test]
    async fn keep_trailing_slash_unchanged() {
        let ep = Route::new()
            .at("/", make_sync(|_| ()))
            .at("/v1/something", make_sync(|_| ()))
            .at("/v1/", make_sync(|_| ()))
            .at(
                "/v2/something",
                make_sync(|req| {
                    assert_eq!(
                        req.uri().path_and_query().as_ref().and_then(|q| q.query()),
                        Some("query=test")
                    )
                }),
            )
            .with(NormalizePath::new(TrailingSlash::MergeOnly));
        let cli = TestClient::new(ep);

        let test_uris = [
            ("/", true), // root paths should still work
            ("/?query=test", true),
            ("///", true),
            ("/v1/something////", false),
            ("/v1/something/", false),
            ("//v1//something", true),
            ("/v1/", true),
            ("/v1", false),
            ("/v1////", true),
            ("//v1//", true),
            ("///v1", false),
            ("/v2/something?query=test", true),
            ("/v2/something/?query=test", false),
            ("/v2/something//?query=test", false),
            ("//v2//something?query=test", true),
        ];

        for (uri, success) in test_uris {
            let resp = cli.get(uri).send().await;

            if success {
                assert_eq!(resp.0.status(), StatusCode::OK, "Failed uri: {uri}");
            } else {
                assert_eq!(resp.0.status(), StatusCode::NOT_FOUND, "Failed uri: {uri}");
            }
        }
    }

    /// Asserts the exact normalized path and query produced by each
    /// `TrailingSlash` mode for a path riddled with duplicate slashes and a
    /// query string. This is the canonical regression case for the
    /// "merge-first, then apply policy" normalization order.
    #[tokio::test]
    async fn double_slash_path_with_query_exact_normalized_path() {
        // (mode, expected_path_after_normalization)
        let cases: [(TrailingSlash, &str); 3] = [
            (TrailingSlash::Always, "/v1/items/?page=1"),
            (TrailingSlash::Trim, "/v1/items?page=1"),
            (TrailingSlash::MergeOnly, "/v1/items/?page=1"),
        ];

        for (style, expected_pq) in cases {
            let ep = Route::new()
                .at(
                    "/v1/items",
                    make_sync(|_| ()),
                )
                .at("/v1/items/", make_sync(|_| ()))
                .with(NormalizePath::new(style));
            let cli = TestClient::new(ep);

            let resp = cli.get("//v1//items//?page=1").send().await;
            assert_eq!(
                resp.0.status(),
                StatusCode::OK,
                "style={style:?} should route successfully"
            );

            // Now hit a handler that echoes back the internal path+query so
            // we can assert the *exact* normalized form.
            let ep2 = Route::new()
                .at(
                    "/v1/items",
                    make_sync(|req| {
                        let pq = req.uri().path_and_query().unwrap().clone();
                        (StatusCode::OK, pq.to_string())
                    }),
                )
                .at(
                    "/v1/items/",
                    make_sync(|req| {
                        let pq = req.uri().path_and_query().unwrap().clone();
                        (StatusCode::OK, pq.to_string())
                    }),
                )
                .with(NormalizePath::new(style));
            let cli2 = TestClient::new(ep2);

            let resp2 = cli2.get("//v1//items//?page=1").send().await;
            resp2.assert_status_is_ok();
            let body = resp2.0.into_body().into_string().await.unwrap();
            assert_eq!(
                body, expected_pq,
                "style={style:?}: expected normalized path+query {expected_pq:?}, got {body:?}"
            );
        }
    }

    /// Verifies that normalization is **idempotent**: feeding an
    /// already-normalized path back through the middleware produces the
    /// identical URI (no further rewrites).
    #[tokio::test]
    async fn normalization_is_stable_under_all_modes() {
        // Each input should normalize to the "expected" value. Running the
        // *expected* value back through the middleware must yield the same
        // path+query — proving stability.
        let cases: [(TrailingSlash, &[(&str, &str)]); 3] = [
            (
                TrailingSlash::Always,
                &[
                    ("//v1//items//?page=1", "/v1/items/?page=1"),
                    ("/v1/items?page=1", "/v1/items/?page=1"),
                    ("/v1/items/?page=1", "/v1/items/?page=1"),
                    ("///?q=1", "/?q=1"),
                    ("/?q=1", "/?q=1"),
                ],
            ),
            (
                TrailingSlash::Trim,
                &[
                    ("//v1//items//?page=1", "/v1/items?page=1"),
                    ("/v1/items/?page=1", "/v1/items?page=1"),
                    ("/v1/items?page=1", "/v1/items?page=1"),
                    ("///?q=1", "/?q=1"),
                    ("/?q=1", "/?q=1"),
                ],
            ),
            (
                TrailingSlash::MergeOnly,
                &[
                    ("//v1//items//?page=1", "/v1/items/?page=1"),
                    ("/v1/items?page=1", "/v1/items?page=1"),
                    ("/v1/items/?page=1", "/v1/items/?page=1"),
                    ("///?q=1", "/?q=1"),
                    ("/?q=1", "/?q=1"),
                ],
            ),
        ];

        for (style, pairs) in cases {
            for &(input, expected_pq) in pairs {
                // Build an endpoint that echoes the normalized path+query.
                let build_ep = || {
                    Route::new()
                        .at(
                            "/v1/items",
                            make_sync(|req| {
                                req.uri().path_and_query().unwrap().to_string()
                            }),
                        )
                        .at(
                            "/v1/items/",
                            make_sync(|req| {
                                req.uri().path_and_query().unwrap().to_string()
                            }),
                        )
                        .at(
                            "/",
                            make_sync(|req| {
                                req.uri().path_and_query().unwrap().to_string()
                            }),
                        )
                        .with(NormalizePath::new(style))
                };

                // First pass: input → expected_pq
                let cli = TestClient::new(build_ep());
                let resp = cli.get(input).send().await;
                assert_eq!(
                    resp.0.status(),
                    StatusCode::OK,
                    "style={style:?} input={input:?} should route"
                );
                let first_pass = resp.0.into_body().into_string().await.unwrap();
                assert_eq!(
                    first_pass, expected_pq,
                    "style={style:?}: {input:?} should normalize to {expected_pq:?}, got {first_pass:?}"
                );

                // Second pass: expected_pq → expected_pq (idempotent)
                let cli2 = TestClient::new(build_ep());
                let resp2 = cli2.get(expected_pq).send().await;
                assert_eq!(
                    resp2.0.status(),
                    StatusCode::OK,
                    "style={style:?} normalized={expected_pq:?} should still route"
                );
                let second_pass = resp2.0.into_body().into_string().await.unwrap();
                assert_eq!(
                    second_pass, expected_pq,
                    "style={style:?}: re-normalizing {expected_pq:?} must be stable, got {second_pass:?}"
                );
            }
        }
    }

    /// Query strings with special characters (encoded values, multiple
    /// parameters, empty values) must survive normalization verbatim.
    #[tokio::test]
    async fn query_string_preserved_verbatim_all_modes() {
        let queries = [
            "page=1&sort=asc",
            "q=hello%20world",
            "key=&other=val",
            "a=1&a=2&a=3",
            "filter=type%3Afoo",
        ];

        for style in [TrailingSlash::Always, TrailingSlash::Trim, TrailingSlash::MergeOnly] {
            for query in &queries {
                let uri = format!("//v1//items//?{query}");
                let ep = Route::new()
                    .at(
                        "/v1/items",
                        make_sync(|req| {
                            let actual = req
                                .uri()
                                .path_and_query()
                                .as_ref()
                                .and_then(|pq| pq.query())
                                .unwrap_or("")
                                .to_string();
                            (StatusCode::OK, actual)
                        }),
                    )
                    .at(
                        "/v1/items/",
                        make_sync(|req| {
                            let actual = req
                                .uri()
                                .path_and_query()
                                .as_ref()
                                .and_then(|pq| pq.query())
                                .unwrap_or("")
                                .to_string();
                            (StatusCode::OK, actual)
                        }),
                    )
                    .with(NormalizePath::new(style));
                let cli = TestClient::new(ep);

                let resp = cli.get(&uri).send().await;
                assert_eq!(
                    resp.0.status(),
                    StatusCode::OK,
                    "style={style:?} uri={uri:?} should route"
                );
                let body = resp.0.into_body().into_string().await.unwrap();
                assert_eq!(
                    body, *query,
                    "style={style:?}: query string mangled for uri {uri:?}: expected {query:?}, got {body:?}"
                );
            }
        }
    }

    /// `TrailingSlash::Always` must produce exactly one trailing slash even
    /// when the input already carries one (no double-slash artifacts).
    #[tokio::test]
    async fn always_produces_exactly_one_trailing_slash() {
        let ep = Route::new()
            .at(
                "/v1/items/",
                make_sync(|req| {
                    req.uri().path_and_query().unwrap().to_string()
                }),
            )
            .with(NormalizePath::new(TrailingSlash::Always));
        let cli = TestClient::new(ep);

        // All of these must normalize to `/v1/items/` — never `/v1/items//`.
        let inputs = [
            "/v1/items",
            "/v1/items/",
            "/v1/items//",
            "/v1/items////",
            "//v1//items",
            "//v1//items//",
        ];

        for input in inputs {
            let resp = cli.get(input).send().await;
            assert_eq!(
                resp.0.status(),
                StatusCode::OK,
                "input {input:?} should route to /v1/items/"
            );
            let body = resp.0.into_body().into_string().await.unwrap();
            assert_eq!(
                body, "/v1/items/",
                "input {input:?}: expected exactly /v1/items/, got {body:?}"
            );
        }
    }
}
