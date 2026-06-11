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

pub fn build_worker_resp(resp: poem::Response) -> Result<worker::HttpResponse> {
    let (parts, body) = resp.into_parts();
    let body = crate::body::build_worker_body(body)?;

    let builder = http::Response::builder()
        .status(parts.status)
        .version(parts.version)
        .extension(parts.extensions);
    let builder = apply_response_headers(builder, parts.headers);

    let resp = builder.body(body)?;

    Ok(resp)
}

/// Applies a `HeaderMap` onto a response builder, preserving headers that carry
/// multiple values (e.g. several `Set-Cookie` entries).
///
/// The whole map is moved into the builder rather than re-inserted value by
/// value: iterating a `HeaderMap` yields `None` as the key for every value
/// after the first one of a given name, so naively skipping `None` keys would
/// silently drop the repeated values.
fn apply_response_headers(
    mut builder: http::response::Builder,
    headers: http::HeaderMap,
) -> http::response::Builder {
    if let Some(dst) = builder.headers_mut() {
        *dst = headers;
    }
    builder
}

#[cfg(test)]
mod tests {
    use http::header::{CONTENT_TYPE, HeaderValue, SET_COOKIE};

    use super::apply_response_headers;

    #[test]
    fn preserves_multiple_values_for_one_header() {
        let mut headers = http::HeaderMap::new();
        headers.append(SET_COOKIE, HeaderValue::from_static("a=1"));
        headers.append(SET_COOKIE, HeaderValue::from_static("b=2"));
        headers.append(SET_COOKIE, HeaderValue::from_static("c=3"));

        let builder = apply_response_headers(http::Response::builder(), headers);
        let resp = builder.body(()).unwrap();

        let cookies: Vec<&str> = resp
            .headers()
            .get_all(SET_COOKIE)
            .iter()
            .map(|v| v.to_str().unwrap())
            .collect();
        assert_eq!(cookies, ["a=1", "b=2", "c=3"]);
    }

    #[test]
    fn keeps_single_value_headers_intact() {
        let mut headers = http::HeaderMap::new();
        headers.insert(CONTENT_TYPE, HeaderValue::from_static("application/json"));
        headers.append(SET_COOKIE, HeaderValue::from_static("a=1"));
        headers.append(SET_COOKIE, HeaderValue::from_static("b=2"));

        let builder = apply_response_headers(http::Response::builder(), headers);
        let resp = builder.body(()).unwrap();

        assert_eq!(
            resp.headers().get(CONTENT_TYPE).unwrap(),
            "application/json"
        );
        assert_eq!(resp.headers().get_all(SET_COOKIE).iter().count(), 2);
    }
}
