import re
from typing import Dict
from unittest.mock import AsyncMock, Mock, patch

import pytest
from httpx import AsyncClient, Client, Headers, Response, Timeout
from storage3 import AsyncStorageClient, SyncStorageClient
from storage3._async.file_api import AsyncBucketProxy
from storage3._sync.file_api import SyncBucketProxy
from storage3.constants import DEFAULT_TIMEOUT
from yarl import URL

_LIST_V2_RESPONSE = b'{"hasNext": false, "folders": [], "objects": []}'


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


def _make_sync_proxy() -> SyncBucketProxy:
    return SyncBucketProxy(
        id="test-bucket",
        _base_url=URL("https://example.com/storage/v1"),
        _headers=Headers({"authorization": "Bearer tok"}),
        _client=Mock(spec=Client),
    )


def _make_async_proxy() -> AsyncBucketProxy:
    return AsyncBucketProxy(
        id="test-bucket",
        _base_url=URL("https://example.com/storage/v1"),
        _headers=Headers({"authorization": "Bearer tok"}),
        _client=Mock(spec=AsyncClient),
    )


def _fake_response() -> Mock:
    resp = Mock(spec=Response)
    resp.content = _LIST_V2_RESPONSE
    return resp


def test_sync_list_v2_sends_withDelimiter() -> None:
    proxy = _make_sync_proxy()
    with patch.object(proxy, "_request", return_value=_fake_response()) as mock_req:
        proxy.list_v2({"with_delimiter": True, "prefix": "folder/"})

    mock_req.assert_called_once()
    body = mock_req.call_args.kwargs.get("json") or mock_req.call_args[1].get("json")
    assert "withDelimiter" in body
    assert "with_delimiter" not in body
    assert body["withDelimiter"] is True
    assert body["prefix"] == "folder/"


@pytest.mark.asyncio
async def test_async_list_v2_sends_withDelimiter() -> None:
    proxy = _make_async_proxy()
    with patch.object(
        proxy, "_request", new_callable=AsyncMock, return_value=_fake_response()
    ) as mock_req:
        await proxy.list_v2({"with_delimiter": True, "prefix": "folder/"})

    mock_req.assert_called_once()
    body = mock_req.call_args.kwargs.get("json") or mock_req.call_args[1].get("json")
    assert "withDelimiter" in body
    assert "with_delimiter" not in body
    assert body["withDelimiter"] is True
    assert body["prefix"] == "folder/"


def test_sync_list_v2_without_delimiter() -> None:
    proxy = _make_sync_proxy()
    with patch.object(proxy, "_request", return_value=_fake_response()) as mock_req:
        proxy.list_v2({"prefix": "folder/", "limit": 10})

    body = mock_req.call_args.kwargs.get("json") or mock_req.call_args[1].get("json")
    assert "withDelimiter" not in body
    assert "with_delimiter" not in body
    assert body == {"prefix": "folder/", "limit": 10}


@pytest.mark.asyncio
async def test_async_list_v2_without_delimiter() -> None:
    proxy = _make_async_proxy()
    with patch.object(
        proxy, "_request", new_callable=AsyncMock, return_value=_fake_response()
    ) as mock_req:
        await proxy.list_v2({"prefix": "folder/", "limit": 10})

    body = mock_req.call_args.kwargs.get("json") or mock_req.call_args[1].get("json")
    assert "withDelimiter" not in body
    assert "with_delimiter" not in body
    assert body == {"prefix": "folder/", "limit": 10}
