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

"""Unit tests for the DocManager simulator.

These tests validate that the simulator faithfully reproduces the query
semantics of the real Mongo DocManager -- in particular the time-window
filtering used during rollback.
"""

import sys

sys.path[0:0] = [""]  # noqa

from mongo_connector.doc_managers.doc_manager_simulator import DocManager
from tests import unittest


class TestDocManagerSimulator(unittest.TestCase):
    """Unit tests for the simulator DocManager."""

    def setUp(self):
        self.docman = DocManager()

    # -- search() time-window filtering ---------------------------------------

    def _insert_docs_at_timestamps(self, timestamps):
        """Helper: upsert one document per timestamp, using the timestamp as
        the ``_id`` so we can easily check which documents came back."""
        for ts in timestamps:
            self.docman.upsert(
                {"_id": ts, "name": "doc_%d" % ts}, "test.mc", ts
            )

    def _search_ids(self, start_ts, end_ts):
        """Return the sorted list of ``_id`` values from search()."""
        return sorted(r["_id"] for r in self.docman.search(start_ts, end_ts))

    def test_search_returns_only_docs_within_window(self):
        """search(start, end) must exclude documents outside [start, end]."""
        # Documents at timestamps 10, 20, 30, 40, 50
        self._insert_docs_at_timestamps([10, 20, 30, 40, 50])

        # Window [20, 40] should return only 20, 30, 40
        result = self._search_ids(20, 40)
        self.assertEqual(result, [20, 30, 40])

    def test_search_excludes_earlier_docs(self):
        """Documents with ts < start_ts must not be returned."""
        self._insert_docs_at_timestamps([1, 2, 3, 100, 200])

        result = self._search_ids(100, 200)
        self.assertEqual(result, [100, 200])

    def test_search_excludes_later_docs(self):
        """Documents with ts > end_ts must not be returned."""
        self._insert_docs_at_timestamps([1, 2, 3, 100, 200])

        result = self._search_ids(1, 3)
        self.assertEqual(result, [1, 2, 3])

    def test_search_inclusive_boundaries(self):
        """Boundaries are inclusive: documents at exactly start_ts or end_ts
        must be returned (matches Mongo's $gte / $lte)."""
        self._insert_docs_at_timestamps([5, 10, 15])

        result = self._search_ids(5, 15)
        self.assertEqual(result, [5, 10, 15])

        # Window that starts and ends at the same timestamp
        result = self._search_ids(10, 10)
        self.assertEqual(result, [10])

    def test_search_empty_window(self):
        """A window that matches no documents returns nothing."""
        self._insert_docs_at_timestamps([10, 20, 30])

        result = self._search_ids(40, 50)
        self.assertEqual(result, [])

    def test_search_window_before_all_docs(self):
        """A window entirely before all documents returns nothing."""
        self._insert_docs_at_timestamps([100, 200, 300])

        result = self._search_ids(1, 50)
        self.assertEqual(result, [])

    def test_search_single_document(self):
        """A window covering exactly one document returns only that one."""
        self._insert_docs_at_timestamps([10, 20, 30, 40, 50])

        result = self._search_ids(25, 35)
        self.assertEqual(result, [30])

    def test_search_with_large_bson_like_timestamps(self):
        """Verify correct filtering with large BSON-style timestamps, as used
        in real rollback scenarios."""
        ts_a = 5767301236327972865
        ts_b = 5767301236327972866
        ts_c = 5767301236327972870
        self._insert_docs_at_timestamps([ts_a, ts_b, ts_c])

        # Window covering only ts_a and ts_b
        result = self._search_ids(ts_a, ts_b)
        self.assertEqual(result, [ts_a, ts_b])

        # Window covering only ts_c
        result = self._search_ids(ts_c, ts_c)
        self.assertEqual(result, [ts_c])

        # Window covering nothing
        result = self._search_ids(ts_a, ts_a - 1)
        self.assertEqual(result, [])

    def test_search_after_remove_within_window(self):
        """A removed document whose tombstone ts falls in the window should
        still be returned (its doc is None but the entry remains, with its ts
        updated to the remove-timestamp)."""
        self._insert_docs_at_timestamps([10, 20, 30])
        # Remove doc _id=20, which updates its entry's ts to 25
        self.docman.remove(20, "test.mc", 25)

        # The removed entry now has ts=25, so it falls in [20, 30]
        result = self._search_ids(20, 30)
        self.assertEqual(result, [20, 30])

        # But it should NOT appear in a window that misses ts=25
        result = self._search_ids(10, 15)
        self.assertEqual(result, [10])

    def test_search_matches_mongo_doc_manager_semantics(self):
        """Regression: the old simulator bug used ``or`` instead of ``and``
        and an inverted comparison, causing search() to return almost every
        document. This test directly targets that failure mode."""
        # Documents spread across a wide range
        self._insert_docs_at_timestamps([1, 50, 100, 150, 200])

        # A narrow window in the middle -- the old buggy code would return
        # *all* documents because ``ts <= end_ts or ts >= start_ts`` is true
        # for every value when start_ts < end_ts.
        result = self._search_ids(75, 125)
        self.assertEqual(
            result,
            [100],
            "search() returned documents outside the requested time window; "
            "the simulator filter is likely still using OR semantics.",
        )


if __name__ == "__main__":
    unittest.main()
