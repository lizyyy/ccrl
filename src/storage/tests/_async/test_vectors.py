from __future__ import annotations

import json
from unittest.mock import AsyncMock

import pytest
from httpx import Headers, Response
from storage3._async.vectors import AsyncVectorBucketScope
from yarl import URL


@pytest.fixture
def mock_request() -> AsyncMock:
    mock = AsyncMock()
    mock.send = AsyncMock(
        return_value=Response(
            status_code=200,
            content=json.dumps({"indexes": [], "nextToken": None}),
        )
    )
    return mock


@pytest.fixture
def bucket_scope(mock_request: AsyncMock) -> AsyncVectorBucketScope:
    return AsyncVectorBucketScope(mock_request, "test-bucket")


async def test_list_indexes_sends_camel_case_pagination_keys(
    bucket_scope: AsyncVectorBucketScope,
    mock_request: AsyncMock,
) -> None:
    """next_token / max_results Python params must become nextToken / maxResults in JSON."""
    await bucket_scope.list_indexes(next_token="tok_abc", max_results=10)

    mock_request.send.assert_called_once()
    call_kwargs = mock_request.send.call_args.kwargs
    body = call_kwargs["body"]

    # Must use camelCase keys the server understands
    assert "nextToken" in body
    assert "maxResults" in body
    assert body["nextToken"] == "tok_abc"
    assert body["maxResults"] == 10

    # Must NOT leak snake_case keys
    assert "next_token" not in body
    assert "max_results" not in body


async def test_list_indexes_omits_none_pagination_params(
    bucket_scope: AsyncVectorBucketScope,
    mock_request: AsyncMock,
) -> None:
    """When pagination params are not provided they must not appear in the body."""
    await bucket_scope.list_indexes()

    mock_request.send.assert_called_once()
    body = mock_request.send.call_args.kwargs["body"]

    assert "nextToken" not in body
    assert "maxResults" not in body
    assert "next_token" not in body
    assert "max_results" not in body


async def test_list_indexes_includes_prefix(
    bucket_scope: AsyncVectorBucketScope,
    mock_request: AsyncMock,
) -> None:
    await bucket_scope.list_indexes(prefix="my-prefix")

    mock_request.send.assert_called_once()
    body = mock_request.send.call_args.kwargs["body"]

    assert body["prefix"] == "my-prefix"
    assert body["vectorBucketName"] == "test-bucket"
