# Copyright 2015 MongoDB, Inc.
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
# http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.

import sys

sys.path[0:0] = [""]  # noqa

from tests import unittest

try:
    from unittest import mock
except ImportError:
    import mock


class TestKillAll(unittest.TestCase):
    """Verify kill_all sends DELETEs to the correct mongo-orchestration URLs."""

    @mock.patch("mongo_connector.test_utils.requests")
    def test_kill_all_deletes_correct_resources(self, mock_requests):
        from mongo_connector.test_utils import kill_all

        mock_requests.get.return_value.json.side_effect = [
            {"sharded_clusters": [{"id": "c1"}]},
            {"replica_sets": [{"id": "rs1"}, {"id": "rs2"}]},
            {"servers": [{"id": "s1"}]},
        ]

        kill_all()

        get_urls = [call[0][0] for call in mock_requests.get.call_args_list]
        self.assertIn("sharded_clusters", get_urls[0])
        self.assertIn("replica_sets", get_urls[1])
        self.assertIn("servers", get_urls[2])

        delete_urls = [call[0][0] for call in mock_requests.delete.call_args_list]
        self.assertEqual(len(delete_urls), 4)
        self.assertIn("/sharded_clusters/c1", delete_urls[0])
        self.assertIn("/replica_sets/rs1", delete_urls[1])
        self.assertIn("/replica_sets/rs2", delete_urls[2])
        self.assertIn("/servers/s1", delete_urls[3])

        for url in delete_urls:
            self.assertNotIn("relica_sets", url)

    @mock.patch("mongo_connector.test_utils.requests")
    def test_kill_all_continues_after_failure(self, mock_requests):
        """If one resource type fails, the others still get cleaned up."""
        from mongo_connector.test_utils import kill_all

        mock_resp_rs = mock.Mock()
        mock_resp_rs.json.return_value = {"replica_sets": [{"id": "rs1"}]}
        mock_resp_servers = mock.Mock()
        mock_resp_servers.json.return_value = {"servers": [{"id": "s1"}]}

        mock_requests.get.side_effect = [
            Exception("connection refused"),
            mock_resp_rs,
            mock_resp_servers,
        ]

        kill_all()

        delete_urls = [call[0][0] for call in mock_requests.delete.call_args_list]
        self.assertEqual(len(delete_urls), 2)
        self.assertIn("/replica_sets/rs1", delete_urls[0])
        self.assertIn("/servers/s1", delete_urls[1])


if __name__ == "__main__":
    unittest.main()
