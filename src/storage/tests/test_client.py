import re
from typing import Dict
from unittest.mock import AsyncMock, MagicMock, patch

import pytest
from httpx import AsyncClient, Client, Response, Timeout
from storage3 import AsyncStorageClient, SyncStorageClient
from storage3.constants import DEFAULT_TIMEOUT


@pytest.fixture
def valid_url() -> str:
    return "https://example.com/storage/v1"


@pytest.fixture
def valid_headers() -> Dict[str, str]:
    return {"Authorization": "Bearer test_token", "apikey": "test_api_key"}


_X_CLIENT_INFO_PATTERN = re.compile(
    r"^supabase-py/storage3 v[\d.]+; platform=.+; platform-version=.+; runtime=python; runtime-version=\S+$"
)


def test_async_x_client_info_structured_format(valid_url, valid_headers) -> None:
    client = AsyncStorageClient(url=valid_url, headers=valid_headers)
    x_client_info = client._client.headers.get("X-Client-Info")
    assert x_client_info is not None
    assert _X_CLIENT_INFO_PATTERN.match(x_client_info), (
        f"X-Client-Info format is wrong: {x_client_info}"
    )


def test_sync_x_client_info_structured_format(valid_url, valid_headers) -> None:
    client = SyncStorageClient(url=valid_url, headers=valid_headers)
    x_client_info = client._client.headers.get("X-Client-Info")
    assert x_client_info is not None
    assert _X_CLIENT_INFO_PATTERN.match(x_client_info), (
        f"X-Client-Info format is wrong: {x_client_info}"
    )


def test_create_async_client(valid_url, valid_headers) -> None:
    client = AsyncStorageClient(url=valid_url, headers=valid_headers)

    assert isinstance(client, AsyncStorageClient)
    assert all(
        client._client.headers[key] == value for key, value in valid_headers.items()
    )
    assert client._client.timeout == Timeout(DEFAULT_TIMEOUT)


def test_create_sync_client(valid_url, valid_headers) -> None:
    client = SyncStorageClient(url=valid_url, headers=valid_headers)

    assert isinstance(client, SyncStorageClient)
    assert all(
        client._client.headers[key] == value for key, value in valid_headers.items()
    )
    assert client._client.timeout == Timeout(DEFAULT_TIMEOUT)


def test_async_storage_client(valid_url, valid_headers) -> None:
    headers = {"x-user-agent": "my-app/0.0.1"}
    http_client = AsyncClient(headers=headers)
    client = AsyncStorageClient(
        url=valid_url, headers=valid_headers, http_client=http_client
    )

    assert isinstance(client, AsyncStorageClient)
    assert all(client._headers[key] == value for key, value in valid_headers.items())
    assert client._client.headers.get("x-user-agent") == "my-app/0.0.1"
    assert client._client.timeout == Timeout(5.0)


def test_sync_storage_client(valid_url, valid_headers) -> None:
    headers = {"x-user-agent": "my-app/0.0.1"}
    http_client = Client(headers=headers)
    client = SyncStorageClient(
        url=valid_url, headers=valid_headers, http_client=http_client
    )

    assert isinstance(client, SyncStorageClient)
    assert all(client._headers[key] == value for key, value in valid_headers.items())
    assert client._client.headers.get("x-user-agent") == "my-app/0.0.1"
    assert client._client.timeout == Timeout(5.0)


def test_async_storage_client_with_httpx(valid_url, valid_headers) -> None:
    client = AsyncStorageClient(url=valid_url, headers=valid_headers)

    assert isinstance(client, AsyncStorageClient)
    assert all(
        client._client.headers[key] == value for key, value in valid_headers.items()
    )
    assert client._client.timeout == Timeout(DEFAULT_TIMEOUT)


def test_sync_storage_client_with_httpx(valid_url, valid_headers) -> None:
    client = SyncStorageClient(url=valid_url, headers=valid_headers)

    assert isinstance(client, SyncStorageClient)
    assert all(
        client._client.headers[key] == value for key, value in valid_headers.items()
    )
    assert client._client.timeout == Timeout(DEFAULT_TIMEOUT)


def test_custom_timeout(valid_url, valid_headers) -> None:
    custom_timeout = 30

    async_client = AsyncStorageClient(
        url=valid_url, headers=valid_headers, timeout=custom_timeout
    )
    assert async_client._client.timeout == Timeout(custom_timeout)

    sync_client = SyncStorageClient(
        url=valid_url, headers=valid_headers, timeout=custom_timeout
    )
    assert sync_client._client.timeout == Timeout(custom_timeout)


# ---------------------------------------------------------------------------
# Tests: upload methods must include auth headers even when a shared
# httpx client (without auth headers on its .headers) is used.
# See: https://github.com/supabase/supabase-py/issues/1244
# ---------------------------------------------------------------------------


@pytest.fixture
def mock_response() -> MagicMock:
    resp = MagicMock(spec=Response)
    resp.status_code = 200
    resp.json.return_value = {"Key": "bucket/file.txt"}
    resp.raise_for_status = MagicMock()
    return resp


async def test_async_upload_headers_include_auth_with_shared_client(
    valid_url: str, valid_headers: Dict[str, str], mock_response: MagicMock
) -> None:
    """When a custom httpx client without auth headers is shared with the
    storage client, file-upload requests must still carry apiKey and
    Authorization via the storage-level ``_headers``."""
    # Shared httpx client has NO auth headers of its own
    shared_httpx = AsyncClient()

    client = AsyncStorageClient(
        url=valid_url, headers=valid_headers, http_client=shared_httpx
    )
    proxy = client.from_("bucket")

    with patch.object(shared_httpx, "request", new_callable=AsyncMock) as mock_req:
        mock_req.return_value = mock_response

        await proxy.upload(
            "file.txt",
            b"hello",
            {"content-type": "text/plain"},
        )

        # The headers kwarg passed to httpx.request must contain auth info
        _, kwargs = mock_req.call_args
        sent_headers = kwargs["headers"]
        # self._headers is httpx.Headers which yields lowercase keys on **unpack
        assert sent_headers.get("authorization") == "Bearer test_token", (
            f"Authorization missing from upload headers: {sent_headers}"
        )
        assert sent_headers.get("apikey") == "test_api_key", (
            f"apikey missing from upload headers: {sent_headers}"
        )

    # Shared httpx client must NOT have been mutated
    assert shared_httpx.headers.get("Authorization") is None
    assert shared_httpx.headers.get("apikey") is None


async def test_async_upload_to_signed_url_headers_include_auth_with_shared_client(
    valid_url: str, valid_headers: Dict[str, str], mock_response: MagicMock
) -> None:
    """upload_to_signed_url must also carry auth headers when a shared
    httpx client is used."""
    shared_httpx = AsyncClient()

    client = AsyncStorageClient(
        url=valid_url, headers=valid_headers, http_client=shared_httpx
    )
    proxy = client.from_("bucket")

    with patch.object(shared_httpx, "request", new_callable=AsyncMock) as mock_req:
        mock_req.return_value = mock_response

        await proxy.upload_to_signed_url(
            "file.txt",
            token="fake-token",
            file=b"hello",
            file_options={"content-type": "text/plain"},
        )

        _, kwargs = mock_req.call_args
        sent_headers = kwargs["headers"]
        assert sent_headers.get("authorization") == "Bearer test_token", (
            f"Authorization missing from upload_to_signed_url headers: {sent_headers}"
        )
        assert sent_headers.get("apikey") == "test_api_key", (
            f"apikey missing from upload_to_signed_url headers: {sent_headers}"
        )


def test_sync_upload_headers_include_auth_with_shared_client(
    valid_url: str, valid_headers: Dict[str, str], mock_response: MagicMock
) -> None:
    """Sync counterpart: file-upload requests must carry auth headers even
    when the shared httpx client has none."""
    shared_httpx = Client()

    client = SyncStorageClient(
        url=valid_url, headers=valid_headers, http_client=shared_httpx
    )
    proxy = client.from_("bucket")

    with patch.object(shared_httpx, "request") as mock_req:
        mock_req.return_value = mock_response

        proxy.upload(
            "file.txt",
            b"hello",
            {"content-type": "text/plain"},
        )

        _, kwargs = mock_req.call_args
        sent_headers = kwargs["headers"]
        assert sent_headers.get("authorization") == "Bearer test_token", (
            f"Authorization missing from upload headers: {sent_headers}"
        )
        assert sent_headers.get("apikey") == "test_api_key", (
            f"apikey missing from upload headers: {sent_headers}"
        )

    # Shared httpx client must NOT have been mutated
    assert shared_httpx.headers.get("Authorization") is None
    assert shared_httpx.headers.get("apikey") is None


def test_sync_upload_to_signed_url_headers_include_auth_with_shared_client(
    valid_url: str, valid_headers: Dict[str, str], mock_response: MagicMock
) -> None:
    """Sync counterpart: upload_to_signed_url must carry auth headers when
    a shared httpx client is used."""
    shared_httpx = Client()

    client = SyncStorageClient(
        url=valid_url, headers=valid_headers, http_client=shared_httpx
    )
    proxy = client.from_("bucket")

    with patch.object(shared_httpx, "request") as mock_req:
        mock_req.return_value = mock_response

        proxy.upload_to_signed_url(
            "file.txt",
            token="fake-token",
            file=b"hello",
            file_options={"content-type": "text/plain"},
        )

        _, kwargs = mock_req.call_args
        sent_headers = kwargs["headers"]
        assert sent_headers.get("authorization") == "Bearer test_token", (
            f"Authorization missing from upload_to_signed_url headers: {sent_headers}"
        )
        assert sent_headers.get("apikey") == "test_api_key", (
            f"apikey missing from upload_to_signed_url headers: {sent_headers}"
        )
