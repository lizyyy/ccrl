use std::{collections::HashSet, str::FromStr};

use headers::HeaderMap;

use crate::{
    Body, Endpoint, IntoResponse, Middleware, Request, Response, Result,
    http::header,
    web::{Compress, CompressionAlgo, CompressionLevel},
};

#[derive(Clone, Copy, PartialEq, Eq)]
enum ContentCoding {
    Brotli,
    Deflate,
    Gzip,
    Identity,
    Star,
    Zstd,
}

impl FromStr for ContentCoding {
    type Err = ();

    fn from_str(s: &str) -> Result<Self, Self::Err> {
        if s.eq_ignore_ascii_case("deflate") {
            Ok(ContentCoding::Deflate)
        } else if s.eq_ignore_ascii_case("gzip") {
            Ok(ContentCoding::Gzip)
        } else if s.eq_ignore_ascii_case("br") {
            Ok(ContentCoding::Brotli)
        } else if s.eq_ignore_ascii_case("identity") {
            Ok(ContentCoding::Identity)
        } else if s == "*" {
            Ok(ContentCoding::Star)
        } else if s.eq_ignore_ascii_case("zstd") {
            Ok(ContentCoding::Zstd)
        } else {
            Err(())
        }
    }
}

impl ContentCoding {
    #[inline]
    fn priority(&self) -> u8 {
        match *self {
            ContentCoding::Deflate => 1,
            ContentCoding::Gzip => 2,
            ContentCoding::Brotli => 3,
            ContentCoding::Zstd => 4,
            _ => 0,
        }
    }

    #[inline]
    fn to_compression_algo(
        &self,
        enabled_algorithms: &HashSet<CompressionAlgo>,
        forbidden: &[ContentCoding],
    ) -> Option<CompressionAlgo> {
        match *self {
            ContentCoding::Gzip => Some(CompressionAlgo::GZIP),
            ContentCoding::Deflate => Some(CompressionAlgo::DEFLATE),
            ContentCoding::Brotli => Some(CompressionAlgo::BR),
            ContentCoding::Zstd => Some(CompressionAlgo::ZSTD),
            ContentCoding::Star => {
                let candidates = [
                    (ContentCoding::Zstd, CompressionAlgo::ZSTD),
                    (ContentCoding::Brotli, CompressionAlgo::BR),
                    (ContentCoding::Gzip, CompressionAlgo::GZIP),
                    (ContentCoding::Deflate, CompressionAlgo::DEFLATE),
                ];
                for (coding, algo) in &candidates {
                    if forbidden.contains(coding) {
                        continue;
                    }
                    if enabled_algorithms.is_empty() || enabled_algorithms.contains(algo) {
                        return Some(*algo);
                    }
                }
                None
            }
            ContentCoding::Identity => None,
        }
    }
}

fn parse_accept_encoding(
    headers: &HeaderMap,
    enabled_algorithms: &HashSet<CompressionAlgo>,
) -> Option<CompressionAlgo> {
    let parsed: Vec<(ContentCoding, i32)> = headers
        .get_all(header::ACCEPT_ENCODING)
        .iter()
        .filter_map(|hval| hval.to_str().ok())
        .flat_map(|s| s.split(',').map(str::trim))
        .filter_map(|v| {
            let (e, q) = match v.split_once(";q=") {
                Some((e, q)) => (e, (q.parse::<f32>().ok()? * 1000.0) as i32),
                None => (v, 1000),
            };
            let coding: ContentCoding = e.parse().ok()?;
            Some((coding, q))
        })
        .collect();

    // Per RFC 7231 §5.3.1: a q-value of 0 means the encoding is "not acceptable".
    // Collect these so that wildcard (`*`) resolution can skip them.
    let forbidden: Vec<ContentCoding> = parsed
        .iter()
        .filter(|(_, q)| *q == 0)
        .map(|(coding, _)| *coding)
        .collect();

    parsed
        .into_iter()
        .filter(|(_, q)| *q > 0) // drop "not acceptable" entries
        .filter(|(encoding, _)| {
            if !enabled_algorithms.is_empty() {
                match encoding {
                    ContentCoding::Brotli => enabled_algorithms.contains(&CompressionAlgo::BR),
                    ContentCoding::Deflate => {
                        enabled_algorithms.contains(&CompressionAlgo::DEFLATE)
                    }
                    ContentCoding::Gzip => enabled_algorithms.contains(&CompressionAlgo::GZIP),
                    ContentCoding::Zstd => enabled_algorithms.contains(&CompressionAlgo::ZSTD),
                    _ => true,
                }
            } else {
                true
            }
        })
        .max_by_key(|(coding, q)| (*q, coding.priority()))
        .map(|(coding, _)| coding)
        .and_then(|coding| coding.to_compression_algo(enabled_algorithms, &forbidden))
}

/// Middleware to decompress the request body and compress the response body.
///
/// The decompression algorithm is selected according to the request
/// `Content-Encoding` header, and the compression algorithm is selected
/// according to the request `Accept-Encoding` header.
#[cfg_attr(docsrs, doc(cfg(feature = "compression")))]
#[derive(Default)]
pub struct Compression {
    level: Option<CompressionLevel>,
    algorithms: HashSet<CompressionAlgo>,
}

impl Compression {
    /// Creates a new `Compression` middleware.
    #[must_use]
    pub fn new() -> Self {
        Self::default()
    }

    /// Specify the compression level
    #[must_use]
    #[inline]
    pub fn with_quality(self, level: CompressionLevel) -> Self {
        Self {
            level: Some(level),
            ..self
        }
    }

    /// Specify the enabled algorithms (defaults to all)
    #[must_use]
    #[inline]
    pub fn algorithms(self, algorithms: impl IntoIterator<Item = CompressionAlgo>) -> Self {
        Self {
            algorithms: algorithms.into_iter().collect(),
            ..self
        }
    }
}

impl<E: Endpoint> Middleware<E> for Compression {
    type Output = CompressionEndpoint<E>;

    fn transform(&self, ep: E) -> Self::Output {
        CompressionEndpoint {
            ep,
            level: self.level,
            algorithms: self.algorithms.clone(),
        }
    }
}

/// Endpoint for the Compression middleware.
#[cfg_attr(docsrs, doc(cfg(feature = "compression")))]
pub struct CompressionEndpoint<E: Endpoint> {
    ep: E,
    level: Option<CompressionLevel>,
    algorithms: HashSet<CompressionAlgo>,
}

impl<E: Endpoint> Endpoint for CompressionEndpoint<E> {
    type Output = Response;

    async fn call(&self, mut req: Request) -> Result<Self::Output> {
        // decompress request body
        if let Some(algo) = req
            .headers()
            .get(header::CONTENT_ENCODING)
            .and_then(|value| value.to_str().ok())
            .and_then(|value| CompressionAlgo::from_str(value).ok())
        {
            let new_body = algo.decompress(req.take_body().into_async_read());
            req.set_body(Body::from_async_read(new_body));
        }

        // negotiate content-encoding
        let compress_algo = parse_accept_encoding(req.headers(), &self.algorithms);

        let resp = self.ep.call(req).await?;
        match compress_algo {
            Some(algo) => {
                let mut compress = Compress::new(resp, algo);
                if let Some(level) = self.level {
                    compress = compress.with_quality(level);
                }
                Ok(compress.into_response())
            }
            None => Ok(resp.into_response()),
        }
    }
}

#[cfg(test)]
mod tests {
    use tokio::io::AsyncReadExt;

    use super::*;
    use crate::{EndpointExt, handler, test::TestClient};

    const DATA: &str = "abcdefghijklmnopqrstuvwxyz1234567890";
    const DATA_REV: &str = "0987654321zyxwvutsrqponmlkjihgfedcba";

    #[handler(internal)]
    async fn index(data: String) -> String {
        String::from_utf8(data.into_bytes().into_iter().rev().collect()).unwrap()
    }

    async fn test_algo(algo: CompressionAlgo) {
        let ep = index.with(Compression::default());
        let cli = TestClient::new(ep);

        let resp = cli
            .post("/")
            .header("Content-Encoding", algo.as_str())
            .header("Accept-Encoding", algo.as_str())
            .body(Body::from_async_read(algo.compress(DATA.as_bytes(), None)))
            .send()
            .await;

        resp.assert_status_is_ok();
        resp.assert_header("Content-Encoding", algo.as_str());

        let mut data = Vec::new();
        let mut reader = algo.decompress(resp.0.into_body().into_async_read());
        reader.read_to_end(&mut data).await.unwrap();
        assert_eq!(data, DATA_REV.as_bytes());
    }

    #[tokio::test]
    async fn test_compression() {
        test_algo(CompressionAlgo::BR).await;
        test_algo(CompressionAlgo::DEFLATE).await;
        test_algo(CompressionAlgo::GZIP).await;
    }

    #[tokio::test]
    async fn test_negotiate() {
        let ep = index.with(Compression::default());
        let cli = TestClient::new(ep);

        let resp = cli
            .post("/")
            .header("Accept-Encoding", "identity; q=0.5, gzip;q=1.0, br;q=0.3")
            .body(DATA)
            .send()
            .await;
        resp.assert_status_is_ok();
        resp.assert_header("Content-Encoding", "gzip");

        let mut data = Vec::new();
        let mut reader = CompressionAlgo::GZIP.decompress(resp.0.into_body().into_async_read());
        reader.read_to_end(&mut data).await.unwrap();
        assert_eq!(data, DATA_REV.as_bytes());
    }

    #[tokio::test]
    async fn test_identity_preferred() {
        let ep = index.with(Compression::default());
        let cli = TestClient::new(ep);

        let resp = cli
            .post("/")
            .header("Accept-Encoding", "identity;q=1.0, gzip;q=0.3, br;q=0.1")
            .body(DATA)
            .send()
            .await;
        resp.assert_status_is_ok();
        resp.assert_header_is_not_exist("Content-Encoding");

        let mut data = Vec::new();
        let mut reader = resp.0.into_body().into_async_read();
        reader.read_to_end(&mut data).await.unwrap();
        assert_eq!(data, DATA_REV.as_bytes());
    }

    #[tokio::test]
    async fn test_star() {
        let ep = index.with(Compression::default());
        let cli = TestClient::new(ep);

        let resp = cli
            .post("/")
            .header("Accept-Encoding", "identity; q=0.5, *;q=1.0, br;q=0.3")
            .body(DATA)
            .send()
            .await;
        resp.assert_status_is_ok();
        resp.assert_header("Content-Encoding", "zstd");

        let mut data = Vec::new();
        let mut reader = CompressionAlgo::ZSTD.decompress(resp.0.into_body().into_async_read());
        reader.read_to_end(&mut data).await.unwrap();
        assert_eq!(data, DATA_REV.as_bytes());
    }

    #[tokio::test]
    async fn test_star_with_enabled_algorithms() {
        let ep = index.with(Compression::default().algorithms([CompressionAlgo::GZIP]));
        let cli = TestClient::new(ep);

        let resp = cli
            .post("/")
            .header("Accept-Encoding", "*")
            .body(DATA)
            .send()
            .await;
        resp.assert_status_is_ok();
        resp.assert_header("Content-Encoding", "gzip");

        let mut data = Vec::new();
        let mut reader = CompressionAlgo::GZIP.decompress(resp.0.into_body().into_async_read());
        reader.read_to_end(&mut data).await.unwrap();
        assert_eq!(data, DATA_REV.as_bytes());
    }

    #[tokio::test]
    async fn test_coding_priority() {
        let ep = index.with(Compression::default());
        let cli = TestClient::new(ep);

        let resp = cli
            .post("/")
            .header("Accept-Encoding", "gzip, deflate, br")
            .body(DATA)
            .send()
            .await;
        resp.assert_status_is_ok();
        resp.assert_header("Content-Encoding", "br");

        let mut data = Vec::new();
        let mut reader = CompressionAlgo::BR.decompress(resp.0.into_body().into_async_read());
        reader.read_to_end(&mut data).await.unwrap();
        assert_eq!(data, DATA_REV.as_bytes());
    }

    #[tokio::test]
    async fn test_enabled_algorithms() {
        let ep = index.with(Compression::default().algorithms([CompressionAlgo::GZIP]));
        let cli = TestClient::new(ep);

        let resp = cli
            .post("/")
            .header("Accept-Encoding", "gzip, deflate, br")
            .body(DATA)
            .send()
            .await;
        resp.assert_status_is_ok();
        resp.assert_header("Content-Encoding", "gzip");

        let ep = index.with(Compression::default().algorithms([CompressionAlgo::BR]));
        let cli = TestClient::new(ep);

        let resp = cli
            .post("/")
            .header("Accept-Encoding", "gzip, deflate, br")
            .body(DATA)
            .send()
            .await;
        resp.assert_status_is_ok();
        resp.assert_header("Content-Encoding", "br");
    }

    // ---- RFC 7231 q=0 tests ----

    /// `q=0` means "not acceptable" — a disabled encoding must not be selected
    /// even when it is the only one listed.
    #[tokio::test]
    async fn test_q0_disables_encoding() {
        let ep = index.with(Compression::default());
        let cli = TestClient::new(ep);

        // gzip is explicitly forbidden with q=0, br is acceptable.
        let resp = cli
            .post("/")
            .header("Accept-Encoding", "gzip;q=0, br")
            .body(DATA)
            .send()
            .await;
        resp.assert_status_is_ok();
        resp.assert_header("Content-Encoding", "br");
    }

    /// When the only listed encoding has `q=0`, no compression should be applied.
    #[tokio::test]
    async fn test_q0_only_encoding_falls_back_to_identity() {
        let ep = index.with(Compression::default());
        let cli = TestClient::new(ep);

        let resp = cli
            .post("/")
            .header("Accept-Encoding", "gzip;q=0")
            .body(DATA)
            .send()
            .await;
        resp.assert_status_is_ok();
        resp.assert_header_is_not_exist("Content-Encoding");
    }

    /// When every listed encoding has `q=0`, no compression should be applied.
    #[tokio::test]
    async fn test_all_q0_falls_back_to_identity() {
        let ep = index.with(Compression::default());
        let cli = TestClient::new(ep);

        let resp = cli
            .post("/")
            .header("Accept-Encoding", "gzip;q=0, br;q=0, deflate;q=0")
            .body(DATA)
            .send()
            .await;
        resp.assert_status_is_ok();
        resp.assert_header_is_not_exist("Content-Encoding");
    }

    /// `identity;q=0` means the client does not want an uncompressed response.
    /// The server should pick a compressed encoding.
    #[tokio::test]
    async fn test_identity_q0() {
        let ep = index.with(Compression::default());
        let cli = TestClient::new(ep);

        let resp = cli
            .post("/")
            .header("Accept-Encoding", "identity;q=0, gzip")
            .body(DATA)
            .send()
            .await;
        resp.assert_status_is_ok();
        resp.assert_header("Content-Encoding", "gzip");
    }

    // ---- Star wildcard + q=0 tests ----

    /// `*;q=0` means "no encoding is acceptable except those explicitly listed".
    /// With an explicit gzip entry, gzip should be selected.
    #[tokio::test]
    async fn test_star_q0_with_explicit_encoding() {
        let ep = index.with(Compression::default());
        let cli = TestClient::new(ep);

        let resp = cli
            .post("/")
            .header("Accept-Encoding", "*;q=0, gzip")
            .body(DATA)
            .send()
            .await;
        resp.assert_status_is_ok();
        resp.assert_header("Content-Encoding", "gzip");
    }

    /// `*;q=0` alone means the client accepts nothing — fall back to identity.
    #[tokio::test]
    async fn test_star_q0_alone() {
        let ep = index.with(Compression::default());
        let cli = TestClient::new(ep);

        let resp = cli
            .post("/")
            .header("Accept-Encoding", "*;q=0")
            .body(DATA)
            .send()
            .await;
        resp.assert_status_is_ok();
        resp.assert_header_is_not_exist("Content-Encoding");
    }

    /// `gzip;q=0, *` — star should resolve to the best available algorithm
    /// that is NOT forbidden (i.e., not gzip).
    #[tokio::test]
    async fn test_star_resolves_around_forbidden() {
        let ep = index.with(Compression::default());
        let cli = TestClient::new(ep);

        let resp = cli
            .post("/")
            .header("Accept-Encoding", "gzip;q=0, *")
            .body(DATA)
            .send()
            .await;
        resp.assert_status_is_ok();
        // star should skip gzip (forbidden) and pick zstd (highest priority)
        resp.assert_header("Content-Encoding", "zstd");
    }

    /// `gzip;q=0, *` with only gzip enabled on the server — star cannot
    /// resolve to anything, so no compression is applied.
    #[tokio::test]
    async fn test_star_q0_with_only_forbidden_algo_enabled() {
        let ep = index.with(Compression::default().algorithms([CompressionAlgo::GZIP]));
        let cli = TestClient::new(ep);

        let resp = cli
            .post("/")
            .header("Accept-Encoding", "gzip;q=0, *")
            .body(DATA)
            .send()
            .await;
        resp.assert_status_is_ok();
        resp.assert_header_is_not_exist("Content-Encoding");
    }

    /// `gzip;q=0, *` with gzip and br enabled — star should resolve to br
    /// because gzip is forbidden.
    #[tokio::test]
    async fn test_star_resolves_with_forbidden_and_enabled_algorithms() {
        let ep = index.with(
            Compression::default().algorithms([CompressionAlgo::GZIP, CompressionAlgo::BR]),
        );
        let cli = TestClient::new(ep);

        let resp = cli
            .post("/")
            .header("Accept-Encoding", "gzip;q=0, *")
            .body(DATA)
            .send()
            .await;
        resp.assert_status_is_ok();
        resp.assert_header("Content-Encoding", "br");
    }

    /// Mixed q-values with q=0: `br;q=0, gzip;q=0.5, deflate;q=0.3`
    /// — gzip should win (br is forbidden, gzip has highest remaining q).
    #[tokio::test]
    async fn test_mixed_q_values_with_q0() {
        let ep = index.with(Compression::default());
        let cli = TestClient::new(ep);

        let resp = cli
            .post("/")
            .header("Accept-Encoding", "br;q=0, gzip;q=0.5, deflate;q=0.3")
            .body(DATA)
            .send()
            .await;
        resp.assert_status_is_ok();
        resp.assert_header("Content-Encoding", "gzip");
    }
}
