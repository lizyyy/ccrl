use std::{collections::HashSet, str::FromStr};

use headers::HeaderMap;

use crate::{
    Body, Endpoint, IntoResponse, Middleware, Request, Response, Result,
    http::header,
    web::{Compress, CompressionAlgo, CompressionLevel},
};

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

/// Candidate compression algorithms in our order of preference. Used to expand
/// `*` into a concrete algorithm.
const ALL_ALGOS: [CompressionAlgo; 4] = [
    CompressionAlgo::ZSTD,
    CompressionAlgo::BR,
    CompressionAlgo::GZIP,
    CompressionAlgo::DEFLATE,
];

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

    /// The concrete compression algorithm this coding names, or `None` for
    /// `identity` and `*` which do not map to a single algorithm.
    #[inline]
    fn algo(&self) -> Option<CompressionAlgo> {
        match *self {
            ContentCoding::Gzip => Some(CompressionAlgo::GZIP),
            ContentCoding::Deflate => Some(CompressionAlgo::DEFLATE),
            ContentCoding::Brotli => Some(CompressionAlgo::BR),
            ContentCoding::Zstd => Some(CompressionAlgo::ZSTD),
            ContentCoding::Identity | ContentCoding::Star => None,
        }
    }
}

/// Negotiate the response content-encoding from the request `Accept-Encoding`
/// header(s).
///
/// Returns the chosen [`CompressionAlgo`], or `None` to send the response
/// uncompressed (`identity`).
///
/// This follows the quality-value rules from RFC 7231 §5.3.4:
///
/// * An entry with `q=0` means the coding is *not* acceptable and must never be
///   selected, even if it is the only one offered.
/// * `*` matches any coding not listed explicitly; `*;q=0` rejects every coding
///   that was not listed explicitly.
/// * Codings disabled via [`Compression::algorithms`] are never selected.
fn negotiate_content_encoding(
    headers: &HeaderMap,
    enabled_algorithms: &HashSet<CompressionAlgo>,
) -> Option<CompressionAlgo> {
    // Parse every entry from all `Accept-Encoding` headers into
    // `(coding, q * 1000)` pairs. Unparseable codings and malformed q-values are
    // dropped.
    let entries: Vec<(ContentCoding, i32)> = headers
        .get_all(header::ACCEPT_ENCODING)
        .iter()
        .filter_map(|hval| hval.to_str().ok())
        .flat_map(|s| s.split(','))
        .map(str::trim)
        .filter_map(|v| {
            let (coding, q) = match v.split_once(";q=") {
                Some((coding, q)) => (
                    coding.trim(),
                    (q.trim().parse::<f32>().ok()? * 1000.0) as i32,
                ),
                None => (v, 1000),
            };
            Some((coding.parse::<ContentCoding>().ok()?, q))
        })
        .collect();

    // A concrete algorithm is allowed by the middleware when the enabled set is
    // empty (meaning "all") or explicitly contains it.
    let is_enabled =
        |algo: &CompressionAlgo| enabled_algorithms.is_empty() || enabled_algorithms.contains(algo);

    // Algorithms the client explicitly rejected with `q=0`.
    let mut rejected: HashSet<CompressionAlgo> = entries
        .iter()
        .filter(|(_, q)| *q == 0)
        .filter_map(|(coding, _)| coding.algo())
        .collect();

    // `*;q=0` rejects every algorithm that was not listed explicitly.
    if entries
        .iter()
        .any(|(coding, q)| matches!(coding, ContentCoding::Star) && *q == 0)
    {
        for algo in ALL_ALGOS {
            let listed = entries
                .iter()
                .any(|(coding, _)| coding.algo() == Some(algo));
            if !listed {
                rejected.insert(algo);
            }
        }
    }

    // Pick the acceptable entry with the highest quality value, breaking ties by
    // our codec priority. Entries with `q=0` are never acceptable; a concrete
    // algorithm must additionally be enabled and not rejected. `identity` and
    // `*` are resolved once the winner is known.
    let (best, _) = entries
        .iter()
        .filter(|(_, q)| *q > 0)
        .filter(|(coding, _)| match coding.algo() {
            Some(algo) => is_enabled(&algo) && !rejected.contains(&algo),
            None => true,
        })
        .max_by_key(|(coding, q)| (*q, coding.priority()))?;

    match best {
        // The client prefers the uncompressed response.
        ContentCoding::Identity => None,
        // `*`: pick the most preferred algorithm that is enabled and not
        // rejected.
        ContentCoding::Star => ALL_ALGOS
            .into_iter()
            .find(|algo| is_enabled(algo) && !rejected.contains(algo)),
        // A concrete algorithm we already validated as acceptable.
        other => other.algo(),
    }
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
        let compress_algo = negotiate_content_encoding(req.headers(), &self.algorithms);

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

    /// Negotiate against `index` with the given `Accept-Encoding` value, assert
    /// the response body round-trips, and return the selected algorithm (or
    /// `None` if the response was sent uncompressed).
    async fn negotiate(compression: Compression, accept_encoding: &str) -> Option<CompressionAlgo> {
        let cli = TestClient::new(index.with(compression));
        let resp = cli
            .post("/")
            .header("Accept-Encoding", accept_encoding)
            .body(DATA)
            .send()
            .await;
        resp.assert_status_is_ok();

        let algo = resp
            .0
            .headers()
            .get("Content-Encoding")
            .map(|v| CompressionAlgo::from_str(v.to_str().unwrap()).unwrap());

        let mut data = Vec::new();
        match algo {
            Some(algo) => {
                algo.decompress(resp.0.into_body().into_async_read())
                    .read_to_end(&mut data)
                    .await
                    .unwrap();
            }
            None => {
                resp.0
                    .into_body()
                    .into_async_read()
                    .read_to_end(&mut data)
                    .await
                    .unwrap();
            }
        }
        assert_eq!(data, DATA_REV.as_bytes());
        algo
    }

    #[tokio::test]
    async fn test_q0_disables_single_encoding() {
        // `gzip;q=0` is the only offer: it must be rejected and the response
        // sent uncompressed instead of being gzip-compressed.
        assert_eq!(negotiate(Compression::default(), "gzip;q=0").await, None);
    }

    #[tokio::test]
    async fn test_q0_disables_all_offered() {
        // Every offered coding is rejected -> uncompressed.
        assert_eq!(
            negotiate(Compression::default(), "gzip;q=0, br;q=0, zstd;q=0").await,
            None
        );
    }

    #[tokio::test]
    async fn test_q0_skipped_in_favor_of_acceptable() {
        // A rejected coding must be skipped even though it has higher priority
        // than the acceptable one.
        assert_eq!(
            negotiate(Compression::default(), "br;q=0, gzip;q=1.0").await,
            Some(CompressionAlgo::GZIP)
        );
    }

    #[tokio::test]
    async fn test_star_excludes_q0_rejected() {
        // `*` must not expand to an algorithm the client explicitly rejected.
        // `zstd;q=0, *` -> zstd is excluded, next preferred is br.
        assert_eq!(
            negotiate(Compression::default(), "zstd;q=0, *").await,
            Some(CompressionAlgo::BR)
        );
    }

    #[tokio::test]
    async fn test_star_q0_rejects_unlisted() {
        // `*;q=0` rejects every coding not listed explicitly, so only the
        // explicitly listed gzip remains acceptable.
        assert_eq!(
            negotiate(Compression::default(), "gzip, *;q=0").await,
            Some(CompressionAlgo::GZIP)
        );
    }

    #[tokio::test]
    async fn test_star_q0_only_is_uncompressed() {
        // `*;q=0` with nothing else acceptable -> uncompressed.
        assert_eq!(negotiate(Compression::default(), "*;q=0").await, None);
    }

    #[tokio::test]
    async fn test_identity_q0_only_is_uncompressed() {
        // `identity;q=0` rejects the uncompressed response, but no algorithm is
        // offered, so we fall back to sending it uncompressed.
        assert_eq!(
            negotiate(Compression::default(), "identity;q=0").await,
            None
        );
    }

    #[tokio::test]
    async fn test_q0_and_star_with_enabled_algorithms() {
        // Combination of `algorithms(...)`, `q=0` and `*`: enabled = {gzip, br},
        // the client rejects br and accepts anything else via `*`. zstd is not
        // enabled and br is rejected, leaving gzip.
        assert_eq!(
            negotiate(
                Compression::default().algorithms([CompressionAlgo::GZIP, CompressionAlgo::BR]),
                "br;q=0, *"
            )
            .await,
            Some(CompressionAlgo::GZIP)
        );
    }
}
