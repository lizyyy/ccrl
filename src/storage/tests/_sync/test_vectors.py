from unittest.mock import Mock

import pytest
from storage3._sync.vectors import SyncStorageVectorsClient, SyncVectorBucketScope
from storage3.exceptions import StorageApiError


@pytest.fixture
def mock_request() -> Mock:
    return Mock()


@pytest.fixture
def vectors_client(mock_request: Mock) -> SyncStorageVectorsClient:
    client = SyncStorageVectorsClient.__new__(SyncStorageVectorsClient)
    client._request = mock_request
    return client


@pytest.fixture
def bucket_scope(mock_request: Mock) -> SyncVectorBucketScope:
    return SyncVectorBucketScope(mock_request, "test-bucket")


class TestGetBucket:
    def test_returns_none_on_404(self, vectors_client, mock_request) -> None:
        mock_request.send.side_effect = StorageApiError(
            message="Not Found", code="NotFound", status=404
        )
        assert vectors_client.get_bucket("missing") is None

    @pytest.mark.parametrize(
        "status,code",
        [
            (401, "Unauthorized"),
            (403, "Forbidden"),
            (429, "TooManyRequests"),
            (500, "InternalServerError"),
        ],
    )
    def test_raises_on_non_404(self, vectors_client, mock_request, status, code) -> None:
        mock_request.send.side_effect = StorageApiError(
            message="fail", code=code, status=status
        )
        with pytest.raises(StorageApiError) as exc_info:
            vectors_client.get_bucket("any")
        assert exc_info.value.status == status


class TestGetIndex:
    def test_returns_none_on_404(self, bucket_scope, mock_request) -> None:
        mock_request.send.side_effect = StorageApiError(
            message="Not Found", code="NotFound", status=404
        )
        assert bucket_scope.get_index("missing") is None

    @pytest.mark.parametrize(
        "status,code",
        [
            (401, "Unauthorized"),
            (403, "Forbidden"),
            (429, "TooManyRequests"),
            (500, "InternalServerError"),
        ],
    )
    def test_raises_on_non_404(self, bucket_scope, mock_request, status, code) -> None:
        mock_request.send.side_effect = StorageApiError(
            message="fail", code=code, status=status
        )
        with pytest.raises(StorageApiError) as exc_info:
            bucket_scope.get_index("any")
        assert exc_info.value.status == status
