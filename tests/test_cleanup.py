"""Tests for mongo-orchestration cleanup logic in test_utils.

These tests verify that the atexit kill_all() handler and per-object stop()
methods correctly clean up MongoDB resources without requiring a running
MongoDB or mongo-orchestration instance.
"""
import sys
import unittest
from unittest.mock import MagicMock, patch

from mongo_connector import test_utils


class KillAllTest(unittest.TestCase):
    """Tests for the atexit kill_all() cleanup handler."""

    def _make_mock_requests(self, sharded=None, replica_sets=None, servers=None):
        """Create a mock requests module with configured GET/DELETE responses."""
        mock = MagicMock()
        get_responses = {}
        if sharded is not None:
            get_responses["sharded_clusters"] = {"sharded_clusters": sharded}
        if replica_sets is not None:
            get_responses["replica_sets"] = {"replica_sets": replica_sets}
        if servers is not None:
            get_responses["servers"] = {"servers": servers}

        def mock_get(url):
            resp = MagicMock()
            for key, data in get_responses.items():
                if key in url:
                    resp.json.return_value = data
                    break
            return resp

        mock.get.side_effect = mock_get
        return mock

    @patch.object(test_utils, "requests")
    def test_kill_all_sends_delete_to_correct_resources(self, mock_requests):
        """kill_all() should DELETE each resource at its correct URL."""
        mock_req = self._make_mock_requests(
            sharded=[{"id": "shard-1"}],
            replica_sets=[{"id": "rs-1"}],
            servers=[{"id": "srv-1"}],
        )
        mock_requests.get = mock_req.get
        mock_requests.delete = MagicMock()

        test_utils.kill_all()

        # Verify DELETE was called for each resource with correct URL
        delete_urls = [call.args[0] for call in mock_requests.delete.call_args_list]
        self.assertEqual(len(delete_urls), 3)
        # Key assertion: replica_sets URL must be spelled correctly (not "relica_sets")
        self.assertTrue(any("replica_sets/rs-1" in url for url in delete_urls))
        self.assertTrue(any("sharded_clusters/shard-1" in url for url in delete_urls))
        self.assertTrue(any("servers/srv-1" in url for url in delete_urls))

    @patch.object(test_utils, "requests")
    def test_kill_all_cleans_all_types_even_if_one_fails(self, mock_requests):
        """If deleting one resource type fails, others should still be cleaned."""
        mock_req = self._make_mock_requests(
            sharded=[{"id": "shard-1"}],
            replica_sets=[{"id": "rs-1"}],
            servers=[{"id": "srv-1"}],
        )
        mock_requests.get = mock_req.get

        # Make sharded_clusters DELETE raise an exception
        def mock_delete(url):
            if "sharded_clusters" in url:
                raise ConnectionError("simulated failure")

        mock_requests.delete = MagicMock(side_effect=mock_delete)

        # Should not raise
        test_utils.kill_all()

        # replica_sets and servers DELETE should still have been called
        delete_urls = [call.args[0] for call in mock_requests.delete.call_args_list]
        self.assertTrue(any("replica_sets/rs-1" in url for url in delete_urls))
        self.assertTrue(any("servers/srv-1" in url for url in delete_urls))

    @patch.object(test_utils, "requests")
    def test_kill_all_handles_no_resources(self, mock_requests):
        """kill_all() should work when no resources exist."""
        mock_req = self._make_mock_requests(sharded=[], replica_sets=[], servers=[])
        mock_requests.get = mock_req.get
        mock_requests.delete = MagicMock()

        # Should not raise and should not call delete
        test_utils.kill_all()
        mock_requests.delete.assert_not_called()


class StopCleanupTest(unittest.TestCase):
    """Tests for per-object stop() cleanup methods."""

    @patch.object(test_utils, "requests")
    def test_stop_does_not_raise_on_request_failure(self, mock_requests):
        """stop() should not propagate exceptions from failed DELETE requests."""
        mock_requests.delete = MagicMock(
            side_effect=ConnectionError("simulated failure")
        )
        rs = test_utils.ReplicaSet(id="test-rs", uri="localhost:27017")
        # Should not raise
        rs.stop()

    @patch.object(test_utils, "requests")
    def test_server_stop_destroy_does_not_raise(self, mock_requests):
        """Server.stop(destroy=True) should not propagate exceptions."""
        mock_requests.delete = MagicMock(
            side_effect=ConnectionError("simulated failure")
        )
        server = test_utils.Server(id="test-srv", uri="localhost:27017")
        # Should not raise
        server.stop(destroy=True)

    @patch.object(test_utils, "requests")
    def test_server_stop_no_destroy_does_not_raise(self, mock_requests):
        """Server.stop(destroy=False) should not propagate exceptions."""
        mock_requests.post = MagicMock(
            side_effect=ConnectionError("simulated failure")
        )
        server = test_utils.Server(id="test-srv", uri="localhost:27017")
        # Should not raise
        server.stop(destroy=False)


if __name__ == "__main__":
    unittest.main()
