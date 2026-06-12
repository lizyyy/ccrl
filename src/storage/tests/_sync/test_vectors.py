import json
from unittest.mock import Mock

import pytest
from storage3._sync.vectors import SyncVectorBucketScope


@pytest.fixture
def mock_request():
    req = Mock()
    resp = Mock()
    resp.content = json.dumps({"indexes": [], "nextToken": None}).encode()
    req.send.return_value = resp
    return req


def test_list_indexes_sends_camel_case_keys(mock_request):
    scope = SyncVectorBucketScope(mock_request, "my-bucket")
    scope.list_indexes(next_token="tok123", max_results=10, prefix="idx-")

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
