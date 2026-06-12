import json
from unittest.mock import AsyncMock, Mock

import pytest
from storage3._async.vectors import AsyncVectorBucketScope


@pytest.fixture
def mock_request():
    req = AsyncMock()
    resp = Mock()
    resp.content = json.dumps({"indexes": [], "nextToken": None}).encode()
    req.send.return_value = resp
    return req


async def test_list_indexes_sends_camel_case_keys(mock_request):
    scope = AsyncVectorBucketScope(mock_request, "my-bucket")
    await scope.list_indexes(next_token="tok123", max_results=10, prefix="idx-")

    mock_request.send.assert_called_once()
    body = mock_request.send.call_args[1]["body"]

    assert body == {
        "vectorBucketName": "my-bucket",
        "nextToken": "tok123",
        "maxResults": 10,
        "prefix": "idx-",
    }
    assert "next_token" not in body
    assert "max_results" not in body
