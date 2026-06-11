//! Metadata related types

use std::str::FromStr;

use base64::engine::{Engine, general_purpose::STANDARD_NO_PAD};
use http::HeaderName;
use poem::http::{HeaderMap, HeaderValue};

/// Normalize a binary metadata key by ensuring it ends with the `-bin` suffix.
///
/// If the key already ends with `-bin`, it is returned unchanged; otherwise
/// `-bin` is appended. This prevents double-suffixing when callers pass a key
/// that already includes the suffix.
#[inline]
fn bin_key(key: &str) -> String {
    if key.ends_with("-bin") {
        key.to_owned()
    } else {
        format!("{}-bin", key)
    }
}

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
            .get(bin_key(key.as_ref()))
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
                .get_all(bin_key(key.as_ref()))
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
        self.headers.contains_key(bin_key(key.as_ref()))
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
            HeaderName::from_str(&bin_key(key.as_ref())).expect("valid name"),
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
            HeaderName::from_str(&bin_key(key.as_ref())).expect("valid name"),
            HeaderValue::from_maybe_shared(STANDARD_NO_PAD.encode(value)).expect("valid value"),
        );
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

    // ── bin_key helper ──────────────────────────────────────────────

    #[test]
    fn bin_key_appends_suffix_when_missing() {
        assert_eq!(bin_key("foo"), "foo-bin");
        assert_eq!(bin_key("my-key"), "my-key-bin");
    }

    #[test]
    fn bin_key_does_not_double_suffix() {
        assert_eq!(bin_key("foo-bin"), "foo-bin");
        assert_eq!(bin_key("my-key-bin"), "my-key-bin");
    }

    // ── insert_bin / get_bin ─────────────────────────────────────────

    #[test]
    fn insert_bin_and_get_bin_with_plain_key() {
        let mut md = Metadata::new();
        md.insert_bin("token", b"\x00\x01\x02");
        assert_eq!(md.get_bin("token").unwrap(), b"\x00\x01\x02");
        // Reading with the suffixed key must also work.
        assert_eq!(md.get_bin("token-bin").unwrap(), b"\x00\x01\x02");
    }

    #[test]
    fn insert_bin_and_get_bin_with_suffixed_key() {
        let mut md = Metadata::new();
        md.insert_bin("token-bin", b"\xDE\xAD");
        // Must be readable via either form.
        assert_eq!(md.get_bin("token").unwrap(), b"\xDE\xAD");
        assert_eq!(md.get_bin("token-bin").unwrap(), b"\xDE\xAD");
    }

    #[test]
    fn insert_bin_does_not_create_double_suffix_header() {
        let mut md = Metadata::new();
        md.insert_bin("key-bin", b"data");
        // The underlying header must be exactly "key-bin", not "key-bin-bin".
        assert!(md.headers.contains_key("key-bin"));
        assert!(!md.headers.contains_key("key-bin-bin"));
    }

    #[test]
    fn insert_bin_overwrites_previous_value() {
        let mut md = Metadata::new();
        md.insert_bin("k", b"first");
        md.insert_bin("k-bin", b"second");
        // Both keys refer to the same entry; the second insert must win.
        assert_eq!(md.get_bin("k").unwrap(), b"second");
        assert_eq!(md.len(), 1);
    }

    // ── append_bin ───────────────────────────────────────────────────

    #[test]
    fn append_bin_accumulates_values_under_same_key() {
        let mut md = Metadata::new();
        md.append_bin("tag", b"a");
        md.append_bin("tag-bin", b"b");
        // Both appends should land on the same header "tag-bin".
        let values: Vec<Vec<u8>> = md.get_bin_all("tag").collect();
        assert_eq!(values.len(), 2);
        assert_eq!(values[0], b"a");
        assert_eq!(values[1], b"b");
    }

    // ── contains_bin_key ─────────────────────────────────────────────

    #[test]
    fn contains_bin_key_with_both_forms() {
        let mut md = Metadata::new();
        md.insert_bin("x", b"v");
        assert!(md.contains_bin_key("x"));
        assert!(md.contains_bin_key("x-bin"));
        assert!(!md.contains_bin_key("y"));
    }

    // ── get_bin_all ──────────────────────────────────────────────────

    #[test]
    fn get_bin_all_with_both_forms() {
        let mut md = Metadata::new();
        md.append_bin("multi", b"1");
        md.append_bin("multi", b"2");
        let via_plain: Vec<Vec<u8>> = md.get_bin_all("multi").collect();
        let via_suffixed: Vec<Vec<u8>> = md.get_bin_all("multi-bin").collect();
        assert_eq!(via_plain, via_suffixed);
        assert_eq!(via_plain.len(), 2);
    }

    // ── ASCII methods are not affected ───────────────────────────────

    #[test]
    fn ascii_insert_and_get_no_bin_suffix_added() {
        let mut md = Metadata::new();
        md.insert("content-type", "application/grpc");
        assert_eq!(md.get("content-type").unwrap(), "application/grpc");
        // No "-bin" header should exist.
        assert!(!md.headers.contains_key("content-type-bin"));
    }

    #[test]
    fn ascii_contains_key() {
        let mut md = Metadata::new();
        md.insert("authorization", "Bearer tok");
        assert!(md.contains_key("authorization"));
        assert!(!md.contains_key("authorization-bin"));
    }

    // ── Status trailers compatibility ────────────────────────────────

    #[test]
    fn binary_metadata_does_not_interfere_with_status_headers() {
        let mut md = Metadata::new();
        md.insert_bin("custom-bin", b"\x00\xff");
        md.insert("grpc-status", "0");
        // grpc-status must remain readable as-is, untouched by bin_key logic.
        assert_eq!(md.get("grpc-status").unwrap(), "0");
        assert_eq!(md.get_bin("custom").unwrap(), b"\x00\xff");
    }

    // ── Edge cases ───────────────────────────────────────────────────

    #[test]
    fn key_that_is_exactly_bin() {
        // A key literally equal to "-bin" should become "-bin" (no extra suffix).
        let mut md = Metadata::new();
        md.insert_bin("-bin", b"edge");
        // bin_key("-bin") == "-bin", so the header name is "-bin".
        assert!(md.headers.contains_key("-bin"));
        assert!(!md.headers.contains_key("-bin-bin"));
        assert_eq!(md.get_bin("-bin").unwrap(), b"edge");
    }

    #[test]
    fn key_containing_bin_not_as_suffix() {
        // "bin-key" does NOT end with "-bin", so suffix must be appended.
        let mut md = Metadata::new();
        md.insert_bin("bin-key", b"v");
        assert!(md.headers.contains_key("bin-key-bin"));
        assert!(!md.headers.contains_key("bin-key"));
        assert_eq!(md.get_bin("bin-key").unwrap(), b"v");
    }

    #[test]
    fn get_bin_returns_none_for_missing_key() {
        let md = Metadata::new();
        assert!(md.get_bin("nonexistent").is_none());
        assert!(md.get_bin("nonexistent-bin").is_none());
    }
}
