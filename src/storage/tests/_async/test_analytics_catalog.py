"""Tests for AsyncStorageAnalyticsClient.catalog() error handling.

These tests do NOT require a real pyiceberg installation or a live Supabase
backend.  They verify that the two failure modes (missing optional dependency
and missing apiKey) produce clear, actionable exceptions that never leak
secret material.
"""

from __future__ import annotations

import sys
from unittest.mock import Mock, patch

import pytest
from httpx import Headers
from storage3._async.analytics import AsyncStorageAnalyticsClient
from storage3._async.request import AsyncRequestBuilder
from storage3.exceptions import AnalyticsCatalogError
from yarl import URL

BASE_URL = URL("https://example.supabase.co/storage/v1/iceberg")
FAKE_API_KEY = "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.secret-payload"
FAKE_ACCESS_KEY = "AKIAIOSFODNN7EXAMPLE"
FAKE_SECRET_KEY = "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY"


def _make_client(headers: dict[str, str] | None = None) -> AsyncStorageAnalyticsClient:
    """Build an analytics client backed by a mock HTTP session."""
    mock_session = Mock()
    httpx_headers = Headers(headers or {})
    request = AsyncRequestBuilder(
        session=mock_session,
        base_url=BASE_URL,
        headers=httpx_headers,
    )
    return AsyncStorageAnalyticsClient(request=request)


def _block_pyiceberg():
    """Context manager that makes importing pyiceberg raise ImportError."""
    # Setting a module to None in sys.modules causes Python's import
    # machinery to raise ImportError when it is imported.
    return patch.dict(sys.modules, {"pyiceberg": None, "pyiceberg.catalog": None, "pyiceberg.catalog.rest": None})


# ---------------------------------------------------------------------------
# pyiceberg not installed
# ---------------------------------------------------------------------------


class TestCatalogPyicebergMissing:
    """catalog() should raise AnalyticsCatalogError when pyiceberg is absent."""

    def test_raises_analytics_catalog_error(self) -> None:
        client = _make_client({"apiKey": FAKE_API_KEY})
        with _block_pyiceberg():
            with pytest.raises(AnalyticsCatalogError):
                client.catalog("test_catalog", FAKE_ACCESS_KEY, FAKE_SECRET_KEY)

    def test_message_mentions_pyiceberg(self) -> None:
        client = _make_client({"apiKey": FAKE_API_KEY})
        with _block_pyiceberg():
            with pytest.raises(AnalyticsCatalogError, match="pyiceberg"):
                client.catalog("test_catalog", FAKE_ACCESS_KEY, FAKE_SECRET_KEY)

    def test_message_mentions_install_hint(self) -> None:
        client = _make_client({"apiKey": FAKE_API_KEY})
        with _block_pyiceberg():
            with pytest.raises(AnalyticsCatalogError, match="supabase\\[iceberg\\]"):
                client.catalog("test_catalog", FAKE_ACCESS_KEY, FAKE_SECRET_KEY)

    def test_does_not_leak_credentials_in_message(self) -> None:
        client = _make_client({"apiKey": FAKE_API_KEY})
        with _block_pyiceberg():
            with pytest.raises(AnalyticsCatalogError) as exc_info:
                client.catalog("test_catalog", FAKE_ACCESS_KEY, FAKE_SECRET_KEY)

        msg = str(exc_info.value)
        assert FAKE_API_KEY not in msg
        assert FAKE_ACCESS_KEY not in msg
        assert FAKE_SECRET_KEY not in msg

    def test_original_import_error_is_chained(self) -> None:
        client = _make_client({"apiKey": FAKE_API_KEY})
        with _block_pyiceberg():
            with pytest.raises(AnalyticsCatalogError) as exc_info:
                client.catalog("test_catalog", FAKE_ACCESS_KEY, FAKE_SECRET_KEY)

        assert exc_info.value.__cause__ is not None
        assert isinstance(exc_info.value.__cause__, ImportError)


# ---------------------------------------------------------------------------
# apiKey missing from headers
# ---------------------------------------------------------------------------


class TestCatalogApiKeyMissing:
    """catalog() should raise AnalyticsCatalogError when apiKey is absent."""

    def _require_pyiceberg(self) -> None:
        pytest.importorskip("pyiceberg")

    def test_raises_when_headers_empty(self) -> None:
        self._require_pyiceberg()
        client = _make_client()
        with pytest.raises(AnalyticsCatalogError):
            client.catalog("test_catalog", FAKE_ACCESS_KEY, FAKE_SECRET_KEY)

    def test_raises_when_api_key_empty_string(self) -> None:
        self._require_pyiceberg()
        client = _make_client({"apiKey": ""})
        with pytest.raises(AnalyticsCatalogError):
            client.catalog("test_catalog", FAKE_ACCESS_KEY, FAKE_SECRET_KEY)

    def test_message_mentions_api_key(self) -> None:
        self._require_pyiceberg()
        client = _make_client()
        with pytest.raises(AnalyticsCatalogError, match="apiKey"):
            client.catalog("test_catalog", FAKE_ACCESS_KEY, FAKE_SECRET_KEY)

    def test_message_mentions_headers(self) -> None:
        self._require_pyiceberg()
        client = _make_client()
        with pytest.raises(AnalyticsCatalogError, match="headers"):
            client.catalog("test_catalog", FAKE_ACCESS_KEY, FAKE_SECRET_KEY)

    def test_does_not_leak_credentials_in_message(self) -> None:
        self._require_pyiceberg()
        client = _make_client()
        with pytest.raises(AnalyticsCatalogError) as exc_info:
            client.catalog("test_catalog", FAKE_ACCESS_KEY, FAKE_SECRET_KEY)

        msg = str(exc_info.value)
        assert FAKE_API_KEY not in msg
        assert FAKE_ACCESS_KEY not in msg
        assert FAKE_SECRET_KEY not in msg


# ---------------------------------------------------------------------------
# assert is no longer used for runtime validation
# ---------------------------------------------------------------------------


class TestNoAssertUsed:
    """Ensure the old ``assert`` was replaced with a proper exception.

    ``assert`` statements are stripped when Python runs with ``-O``, which
    would silently skip validation.  The new code must always raise.
    """

    def test_no_assertion_error_when_api_key_missing(self) -> None:
        self._require_pyiceberg()
        client = _make_client()
        # Must raise AnalyticsCatalogError, never AssertionError.
        with pytest.raises(AnalyticsCatalogError):
            client.catalog("test_catalog", FAKE_ACCESS_KEY, FAKE_SECRET_KEY)

    @staticmethod
    def _require_pyiceberg() -> None:
        pytest.importorskip("pyiceberg")
