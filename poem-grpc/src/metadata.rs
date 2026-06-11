//! Metadata related types

use std::{borrow::Cow, str::FromStr};

use base64::engine::{Engine, general_purpose::STANDARD_NO_PAD};
use http::HeaderName;
use poem::http::{HeaderMap, HeaderValue};

/// A metadata map
#[derive(Debug, Clone, Default)]
pub struct Metadata {
    pub(crate) headers: HeaderMap,
}

impl Metadata {
    /// Create an new `Metadata`
    #[inline]
    pub fn new() -> Self {
        Self {
            headers: Default::default(),
        }
    }

    /// Create an empty `Metadata` with the specified capacity.
    pub fn with_capacity(capacity: usize) -> Self {
        Self {
            headers: HeaderMap::with_capacity(capacity),
        }
    }

    /// Returns the number of entries stored in the map.
    #[inline]
    pub fn len(&self) -> usize {
        self.headers.len()
    }

    /// Returns the number of keys stored in the metadata.
    #[inline]
    pub fn keys_len(&self) -> usize {
        self.headers.keys_len()
    }

    /// Returns `true` if the metadata contains no elements.
    #[inline]
    pub fn is_empty(&self) -> bool {
        self.headers.is_empty()
    }

    /// Clears the metadata, removing all entries.
    #[inline]
    pub fn clear(&mut self) {
        self.headers.clear();
    }

    /// Returns the number of entries the map can hold without reallocating.
    #[inline]
    pub fn capacity(&self) -> usize {
        self.headers.capacity()
    }

    /// Reserves capacity for at least additional more entries to be inserted
    /// into the `Metadata`.
    #[inline]
    pub fn reserve(&mut self, additional: usize) {
        self.headers.reserve(additional);
    }

    /// Returns a reference to the ascii value associated with the key.
    pub fn get(&self, key: impl AsRef<str>) -> Option<&str> {
        self.headers
            .get(key.as_ref())
            .and_then(|value| value.to_str().ok())
    }

    /// Returns a decoded binary value associated with the key.
    pub fn get_bin(&self, key: impl AsRef<str>) -> Option<Vec<u8>> {
        self.headers
            .get(&*binary_key(key.as_ref()))
            .and_then(|value| STANDARD_NO_PAD.decode(value.as_bytes()).ok())
    }

    /// Returns a view of all ascii values associated with a key.
    #[inline]
    pub fn get_all(&self, key: impl AsRef<str>) -> GetAll<'_> {
        GetAll {
            iter: self.headers.get_all(key.as_ref()).into_iter(),
        }
    }

    /// Returns a view of all binary values associated with a key.
    #[inline]
    pub fn get_bin_all(&self, key: impl AsRef<str>) -> GetBinaryAll<'_> {
        GetBinaryAll {
            iter: self
                .headers
                .get_all(&*binary_key(key.as_ref()))
                .into_iter(),
        }
    }

    /// Returns `true` if the metadata contains a ascii value for the specified
    /// key.
    #[inline]
    pub fn contains_key(&self, key: impl AsRef<str>) -> bool {
        self.headers.contains_key(key.as_ref())
    }

    /// Returns `true` if the metadata contains a ascii value for the specified
    /// key.
    #[inline]
    pub fn contains_bin_key(&self, key: impl AsRef<str>) -> bool {
        self.headers.contains_key(&*binary_key(key.as_ref()))
    }

    /// Appends a ascii entry into the metadata.
    pub fn append(&mut self, key: impl AsRef<str>, value: impl Into<String>) {
        self.headers.append(
            HeaderName::from_str(key.as_ref()).expect("valid name"),
            HeaderValue::from_maybe_shared(value.into()).expect("valid value"),
        );
    }

    /// Appends a binary entry into the metadata.
    pub fn append_bin(&mut self, key: impl AsRef<str>, value: impl AsRef<[u8]>) {
        self.headers.append(
            HeaderName::from_str(&binary_key(key.as_ref())).expect("valid name"),
            HeaderValue::from_maybe_shared(STANDARD_NO_PAD.encode(value)).expect("valid value"),
        );
    }

    /// Inserts a ascii entry into the metadata.
    pub fn insert(&mut self, key: impl AsRef<str>, value: impl Into<String>) {
        self.headers.insert(
            HeaderName::from_str(key.as_ref()).expect("valid name"),
            HeaderValue::from_maybe_shared(value.into()).expect("valid value"),
        );
    }

    /// Inserts a binary entry into the metadata.
    pub fn insert_bin(&mut self, key: impl AsRef<str>, value: impl AsRef<[u8]>) {
        self.headers.insert(
            HeaderName::from_str(&binary_key(key.as_ref())).expect("valid name"),
            HeaderValue::from_maybe_shared(STANDARD_NO_PAD.encode(value)).expect("valid value"),
        );
    }
}

const BINARY_KEY_SUFFIX: &str = "-bin";

/// Normalizes a binary metadata key so that it ends with exactly one `-bin`
/// suffix.
///
/// gRPC requires binary metadata keys to carry a `-bin` suffix. Callers may
/// pass either the logical name (`trace`) or an already-suffixed key
/// (`trace-bin`); both must map to the same `trace-bin` header rather than
/// producing a `trace-bin-bin` key. The comparison is case-insensitive because
/// HTTP header names are, and the function is idempotent, i.e.
/// `binary_key(binary_key(k)) == binary_key(k)`.
fn binary_key(key: &str) -> Cow<'_, str> {
    let bytes = key.as_bytes();
    let suffix = BINARY_KEY_SUFFIX.as_bytes();
    if bytes.len() >= suffix.len() && bytes[bytes.len() - suffix.len()..].eq_ignore_ascii_case(suffix)
    {
        Cow::Borrowed(key)
    } else {
        Cow::Owned(format!("{key}{BINARY_KEY_SUFFIX}"))
    }
}

/// A view to all ascii values stored in a single entry.
pub struct GetAll<'a> {
    iter: poem::http::header::ValueIter<'a, HeaderValue>,
}

impl<'a> Iterator for GetAll<'a> {
    type Item = &'a str;

    fn next(&mut self) -> Option<Self::Item> {
        for value in &mut self.iter {
            if let Ok(value) = value.to_str() {
                return Some(value);
            }
        }
        None
    }
}

/// A view to all binary values stored in a single entry.
pub struct GetBinaryAll<'a> {
    iter: poem::http::header::ValueIter<'a, HeaderValue>,
}

impl Iterator for GetBinaryAll<'_> {
    type Item = Vec<u8>;

    fn next(&mut self) -> Option<Self::Item> {
        for value in &mut self.iter {
            if let Ok(value) = STANDARD_NO_PAD.decode(value.as_bytes()) {
                return Some(value);
            }
        }
        None
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::{Code, Status};

    #[test]
    fn binary_key_appends_suffix_when_missing() {
        assert_eq!(&*binary_key("trace"), "trace-bin");
        assert_eq!(&*binary_key("x-trace"), "x-trace-bin");
    }

    #[test]
    fn binary_key_does_not_double_suffix() {
        assert_eq!(&*binary_key("trace-bin"), "trace-bin");
        assert_eq!(&*binary_key("x-trace-bin"), "x-trace-bin");
    }

    #[test]
    fn binary_key_suffix_check_is_case_insensitive() {
        // The suffix is preserved as-is; HeaderName lowercasing happens later.
        assert_eq!(&*binary_key("Trace-Bin"), "Trace-Bin");
        assert_eq!(&*binary_key("trace-BIN"), "trace-BIN");
    }

    #[test]
    fn binary_key_is_idempotent() {
        let once = binary_key("trace");
        assert_eq!(&*binary_key(&once), &*once);
    }

    #[test]
    fn ascii_keys_are_stored_verbatim() {
        let mut md = Metadata::new();
        md.insert("name", "value");
        md.append("name", "value2");

        assert_eq!(md.get("name"), Some("value"));
        assert_eq!(
            md.get_all("name").collect::<Vec<_>>(),
            vec!["value", "value2"]
        );
        assert!(md.contains_key("name"));
        // ascii metadata must not gain a `-bin` suffix.
        assert!(md.headers.contains_key("name"));
        assert!(!md.headers.contains_key("name-bin"));
    }

    #[test]
    fn binary_roundtrip_with_plain_key() {
        let mut md = Metadata::new();
        md.insert_bin("trace", b"\x00\x01\x02");

        // Stored under the `-bin` suffixed header name.
        assert!(md.headers.contains_key("trace-bin"));
        // Retrievable via the plain key.
        assert_eq!(md.get_bin("trace"), Some(vec![0, 1, 2]));
        assert!(md.contains_bin_key("trace"));
    }

    #[test]
    fn binary_key_with_existing_suffix_is_not_doubled() {
        let mut md = Metadata::new();
        // Caller already supplies the `-bin` suffix.
        md.insert_bin("trace-bin", b"hello");

        // The header must be `trace-bin`, never `trace-bin-bin`.
        assert!(md.headers.contains_key("trace-bin"));
        assert!(!md.headers.contains_key("trace-bin-bin"));
        assert_eq!(md.keys_len(), 1);

        // Retrievable whether or not the caller includes the suffix.
        assert_eq!(md.get_bin("trace-bin"), Some(b"hello".to_vec()));
        assert_eq!(md.get_bin("trace"), Some(b"hello".to_vec()));
        assert!(md.contains_bin_key("trace-bin"));
        assert!(md.contains_bin_key("trace"));
    }

    #[test]
    fn binary_uppercase_suffix_is_not_doubled() {
        let mut md = Metadata::new();
        md.insert_bin("Trace-Bin", b"x");

        assert!(md.headers.contains_key("trace-bin"));
        assert!(!md.headers.contains_key("trace-bin-bin"));
        assert_eq!(md.get_bin("trace"), Some(b"x".to_vec()));
    }

    #[test]
    fn append_bin_collects_all_values_under_one_key() {
        let mut md = Metadata::new();
        // Mixing the plain and suffixed key targets the same header.
        md.append_bin("trace", b"a");
        md.append_bin("trace-bin", b"b");

        assert_eq!(md.keys_len(), 1);
        let all: Vec<_> = md.get_bin_all("trace").collect();
        assert_eq!(all, vec![b"a".to_vec(), b"b".to_vec()]);
    }

    #[test]
    fn status_trailer_metadata_roundtrips() {
        // Binary metadata carried by a Status is delivered as gRPC trailers;
        // the suffix fix must not disturb the ascii or binary entries.
        let mut status = Status::new(Code::Ok);
        status.metadata_mut().insert_bin("trace-bin", b"trailer");
        status.metadata_mut().insert("reason", "done");

        assert_eq!(
            status.metadata().get_bin("trace"),
            Some(b"trailer".to_vec())
        );
        assert_eq!(status.metadata().get("reason"), Some("done"));
        assert!(status.metadata().headers.contains_key("trace-bin"));
        assert!(!status.metadata().headers.contains_key("trace-bin-bin"));
    }
}
