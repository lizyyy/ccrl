use std::net::{IpAddr, SocketAddr};

use http::uri::Scheme;
use http_body_util::combinators::BoxBody;
use poem::{
    Request,
    web::{LocalAddr, RemoteAddr},
};
use worker::{HttpRequest, Result};

pub fn build_poem_req(req: HttpRequest) -> Result<poem::Request> {
    let headers = req.headers();

    let local_addr = if let Some(client_ip) = headers.get("cf-connecting-ip") {
        let client_ip = client_ip
            .to_str()
            .map_err(|e| worker::Error::RustError(format!("{e}")))?;

        let ip_addr = client_ip
            .parse::<IpAddr>()
            .map_err(|e| worker::Error::RustError(format!("{e}")))?;

        let addr = SocketAddr::new(ip_addr, 0);

        LocalAddr(poem::Addr::SocketAddr(addr))
    } else {
        LocalAddr::default()
    };

    let remote_addr = RemoteAddr(poem::Addr::Custom("worker", "".into()));
    let scheme = Scheme::HTTPS;

    let (parts, body) = req.into_parts();
    let body = crate::body::WorkerBody(body);
    let boxed_body = BoxBody::new(body);

    let body = poem::Body::from(boxed_body);
    let request_parts = poem::RequestParts::from((parts, local_addr, remote_addr, scheme));

    Ok(Request::from_parts(request_parts, body))
}

/// Copy all headers from `src` into the response `builder`, correctly
/// handling multi-value headers (e.g. `Set-Cookie`).
///
/// `http::HeaderMap::into_iter()` yields `Some(name)` only for the first
/// value of each header name; subsequent values for the same name get
/// `None`.  The previous implementation dropped those `None` entries,
/// silently losing every duplicate header value.
pub(crate) fn copy_headers(
    src: http::HeaderMap,
    mut builder: http::response::Builder,
) -> http::response::Builder {
    let mut last_key: Option<http::header::HeaderName> = None;
    for (key, value) in src {
        match key {
            Some(k) => {
                builder = builder.header(&k, value);
                last_key = Some(k);
            }
            None => {
                // Same header name as the previous entry — append the
                // additional value rather than replacing.
                if let Some(ref k) = last_key {
                    builder = builder.header(k, value);
                }
            }
        }
    }
    builder
}

pub fn build_worker_resp(resp: poem::Response) -> Result<worker::HttpResponse> {
    let (parts, body) = resp.into_parts();
    let body = crate::body::build_worker_body(body)?;

    let builder = http::Response::builder()
        .status(parts.status)
        .version(parts.version)
        .extension(parts.extensions);

    let builder = copy_headers(parts.headers, builder);
    let resp = builder.body(body)?;

    Ok(resp)
}

#[cfg(test)]
mod tests {
    use super::*;
    use http::{HeaderValue, Response};

    /// Helper: build an `http::Response<()>` from a `HeaderMap` using
    /// the same `copy_headers` logic as `build_worker_resp`.
    fn build_test_resp(headers: http::HeaderMap) -> http::Response<()> {
        let builder = Response::builder().status(200);
        let builder = copy_headers(headers, builder);
        builder.body(()).unwrap()
    }

    #[test]
    fn preserves_single_headers() {
        let mut headers = http::HeaderMap::new();
        headers.insert("content-type", HeaderValue::from_static("text/plain"));
        headers.insert("x-request-id", HeaderValue::from_static("abc123"));

        let resp = build_test_resp(headers);

        assert_eq!(resp.headers().get("content-type").unwrap(), "text/plain");
        assert_eq!(resp.headers().get("x-request-id").unwrap(), "abc123");
    }

    #[test]
    fn preserves_duplicate_set_cookie() {
        let mut headers = http::HeaderMap::new();
        headers.append("set-cookie", HeaderValue::from_static("a=1; Path=/"));
        headers.append("set-cookie", HeaderValue::from_static("b=2; Path=/"));
        headers.append("set-cookie", HeaderValue::from_static("c=3; Path=/"));

        let resp = build_test_resp(headers);

        let cookies: Vec<&str> = resp
            .headers()
            .get_all("set-cookie")
            .iter()
            .map(|v| v.to_str().unwrap())
            .collect();
        assert_eq!(
            cookies,
            vec!["a=1; Path=/", "b=2; Path=/", "c=3; Path=/"],
            "all Set-Cookie values must be preserved"
        );
    }

    #[test]
    fn preserves_mixed_single_and_duplicate_headers() {
        let mut headers = http::HeaderMap::new();
        headers.insert("content-type", HeaderValue::from_static("text/html"));
        headers.append("set-cookie", HeaderValue::from_static("sid=xyz"));
        headers.append("set-cookie", HeaderValue::from_static("lang=en"));
        headers.insert("x-custom", HeaderValue::from_static("one"));

        let resp = build_test_resp(headers);

        assert_eq!(resp.headers().get("content-type").unwrap(), "text/html");
        assert_eq!(resp.headers().get("x-custom").unwrap(), "one");

        let cookies: Vec<&str> = resp
            .headers()
            .get_all("set-cookie")
            .iter()
            .map(|v| v.to_str().unwrap())
            .collect();
        assert_eq!(cookies, vec!["sid=xyz", "lang=en"]);
    }

    #[test]
    fn empty_headers_produces_empty_response() {
        let headers = http::HeaderMap::new();
        let resp = build_test_resp(headers);
        assert!(resp.headers().is_empty());
    }
}
