# Copyright 2013-2014 MongoDB, Inc.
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

from mongo_connector.doc_managers.doc_manager_simulator import DocManager
from tests import unittest


class TestDocManagerSimulatorSearch(unittest.TestCase):
    """Regression tests for DocManager simulator search() time-window filtering.

    The simulator must match the real Mongo DocManager's inclusive range
    semantics: only return documents whose _ts is in [start_ts, end_ts].
    """

    def setUp(self):
        self.dm = DocManager()
        self.dm.upsert({"_id": "before"}, "test.test", 100)
        self.dm.upsert({"_id": "start"}, "test.test", 200)
        self.dm.upsert({"_id": "middle"}, "test.test", 300)
        self.dm.upsert({"_id": "end"}, "test.test", 400)
        self.dm.upsert({"_id": "after"}, "test.test", 500)

    def _search_ids(self, start_ts, end_ts):
        return sorted(doc["_id"] for doc in self.dm.search(start_ts, end_ts))

    def test_search_excludes_documents_before_window(self):
        ids = self._search_ids(200, 400)
        self.assertNotIn("before", ids)

    def test_search_excludes_documents_after_window(self):
        ids = self._search_ids(200, 400)
        self.assertNotIn("after", ids)

    def test_search_includes_boundary_documents(self):
        ids = self._search_ids(200, 400)
        self.assertIn("start", ids)
        self.assertIn("end", ids)

    def test_search_includes_interior_documents(self):
        ids = self._search_ids(200, 400)
        self.assertIn("middle", ids)

    def test_search_full_range(self):
        ids = self._search_ids(200, 400)
        self.assertEqual(ids, ["end", "middle", "start"])

    def test_search_single_point(self):
        ids = self._search_ids(300, 300)
        self.assertEqual(ids, ["middle"])

    def test_search_empty_range(self):
        ids = self._search_ids(150, 175)
        self.assertEqual(ids, [])

    def test_search_includes_removed_documents(self):
        self.dm.remove("middle", "test.test", 300)
        ids = self._search_ids(200, 400)
        self.assertIn("middle", ids)


if __name__ == "__main__":
    unittest.main()
