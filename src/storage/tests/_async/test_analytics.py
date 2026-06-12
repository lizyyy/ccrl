from __future__ import annotations

import sys
from types import ModuleType
from unittest.mock import MagicMock, patch

import pytest
from httpx import Headers
from yarl import URL

from storage3._async.analytics import AsyncStorageAnalyticsClient
from storage3._async.request import AsyncRequestBuilder

BASE_URL = URL("http://localhost:5432/storage/v1/iceberg")
FAKE_KEY = "test-api-key-value"


def _make_client(headers: dict[str, str] | None = None) -> AsyncStorageAnalyticsClient:
    request = MagicMock(spec=AsyncRequestBuilder)
    request._base_url = BASE_URL
    request.headers = Headers(headers or {})
    return AsyncStorageAnalyticsClient(request=request)


@pytest.fixture()
def _pyiceberg_modules():
    mock_catalog_cls = MagicMock()
    mock_rest = ModuleType("pyiceberg.catalog.rest")
    mock_rest.RestCatalog = mock_catalog_cls  # type: ignore[attr-defined]

    modules = {
        "pyiceberg": ModuleType("pyiceberg"),
        "pyiceberg.catalog": ModuleType("pyiceberg.catalog"),
        "pyiceberg.catalog.rest": mock_rest,
    }
    with patch.dict(sys.modules, modules):
        yield mock_catalog_cls


class TestCatalogMissingPyiceberg:
    def test_raises_import_error_with_install_hint(self) -> None:
        client = _make_client({"apiKey": FAKE_KEY})
        with patch.dict(sys.modules, {"pyiceberg": None}):
            with pytest.raises(ImportError, match=r"pip install storage3\[iceberg\]"):
                client.catalog("cat", "ak", "sk")

    def test_import_error_preserves_cause(self) -> None:
        client = _make_client({"apiKey": FAKE_KEY})
        with patch.dict(sys.modules, {"pyiceberg": None}):
            with pytest.raises(ImportError) as exc_info:
                client.catalog("cat", "ak", "sk")
            assert exc_info.value.__cause__ is not None


class TestCatalogMissingApiKey:
    def test_raises_value_error_when_key_absent(
        self, _pyiceberg_modules: MagicMock
    ) -> None:
        client = _make_client()
        with pytest.raises(ValueError, match="Missing apiKey"):
            client.catalog("cat", "ak", "sk")

    def test_raises_value_error_when_key_empty(
        self, _pyiceberg_modules: MagicMock
    ) -> None:
        client = _make_client({"apiKey": ""})
        with pytest.raises(ValueError, match="Missing apiKey"):
            client.catalog("cat", "ak", "sk")

    def test_error_does_not_leak_credentials(
        self, _pyiceberg_modules: MagicMock
    ) -> None:
        secret_access = "MY-SUPER-SECRET-ACCESS-KEY"
        client = _make_client()
        with pytest.raises(ValueError) as exc_info:
            client.catalog("cat", "ak", secret_access)
        msg = str(exc_info.value)
        assert secret_access not in msg
        assert "ak" not in msg


class TestCatalogSuccess:
    def test_returns_rest_catalog(self, _pyiceberg_modules: MagicMock) -> None:
        mock_cls = _pyiceberg_modules
        client = _make_client({"apiKey": FAKE_KEY})
        result = client.catalog("my_warehouse", "access-id", "secret-key")

        mock_cls.assert_called_once()
        assert result is mock_cls.return_value

    def test_passes_correct_arguments(self, _pyiceberg_modules: MagicMock) -> None:
        mock_cls = _pyiceberg_modules
        client = _make_client({"apiKey": FAKE_KEY})
        client.catalog("my_warehouse", "access-id", "secret-key")

        args, kwargs = mock_cls.call_args
        assert args == ("my_warehouse",)
        assert kwargs["warehouse"] == "my_warehouse"
        assert kwargs["uri"] == str(BASE_URL)
        assert kwargs["token"] == FAKE_KEY
        assert kwargs["s3.access-key-id"] == "access-id"
        assert kwargs["s3.secret-access-key"] == "secret-key"
        assert kwargs["s3.endpoint"] == str(BASE_URL.parent.joinpath("s3"))

    def test_does_not_leak_token_in_exception_on_import_error(self) -> None:
        client = _make_client({"apiKey": FAKE_KEY})
        with patch.dict(sys.modules, {"pyiceberg": None}):
            with pytest.raises(ImportError) as exc_info:
                client.catalog("cat", "ak", "sk")
            assert FAKE_KEY not in str(exc_info.value)
