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

"""Test replication of commands
"""

import sys

sys.path[0:0] = [""]  # noqa

import pymongo

from mongo_connector.namespace_config import NamespaceConfig
from mongo_connector.command_helper import CommandHelper
from mongo_connector.doc_managers.doc_manager_base import DocManagerBase
from mongo_connector.locking_dict import LockingDict
from mongo_connector.oplog_manager import OplogThread
from mongo_connector.test_utils import assert_soon, close_client, ReplicaSetSingle
from tests import unittest


class CommandLoggerDocManager(DocManagerBase):
    def __init__(self, url=None, **kwargs):
        self.commands = []
        self.command_helper = None

    def stop(self):
        pass

    def upsert(self, doc, namespace, timestamp):
        pass

    def remove(self, document_id, namespace, timestamp):
        pass

    def commit(self):
        pass

    def handle_command(self, doc, namespace, timestamp):
        db, _ = namespace.split(".", 1)
        if doc.get("dropDatabase"):
            if self.command_helper.map_db(db):
                self.commands.append(doc)

        if doc.get("renameCollection"):
            mapped_from = self.command_helper.map_namespace(
                doc["renameCollection"]
            )
            if mapped_from:
                mapped_from_db = mapped_from.split(".", 1)[0]
                to_coll = doc["to"].split(".", 1)[1]
                mapped_to = mapped_from_db + "." + to_coll
                mapped_doc = {"renameCollection": mapped_from, "to": mapped_to}
                if doc.get("dropTarget") is True:
                    mapped_doc["dropTarget"] = True
                self.commands.append(mapped_doc)

        if doc.get("create"):
            new_db, coll = self.command_helper.map_collection(db, doc["create"])
            if new_db:
                self.commands.append({"create": coll})

        if doc.get("drop"):
            new_db, coll = self.command_helper.map_collection(db, doc["drop"])
            if new_db:
                self.commands.append({"drop": coll})


class TestCommandReplication(unittest.TestCase):
    def setUp(self):
        self.repl_set = ReplicaSetSingle().start()
        self.primary_conn = self.repl_set.client()
        self.oplog_progress = LockingDict()
        self.opman = None

    def tearDown(self):
        try:
            if self.opman:
                self.opman.join()
        except RuntimeError:
            pass
        close_client(self.primary_conn)
        self.repl_set.stop()

    def initOplogThread(self, namespace_set=None, namespace_options=None):
        self.docman = CommandLoggerDocManager()
        namespace_config = NamespaceConfig(
            namespace_set=namespace_set,
            namespace_options=namespace_options,
        )

        self.docman.command_helper = CommandHelper(namespace_config)
        self.opman = OplogThread(
            primary_client=self.primary_conn,
            doc_managers=(self.docman,),
            oplog_progress_dict=self.oplog_progress,
            namespace_config=namespace_config,
            collection_dump=False,
        )
        self.opman.start()

    def test_command_helper(self):

        mapping = {"a.x": "b.x", "a.y": "c.y"}

        helper = CommandHelper(
            NamespaceConfig(
                namespace_set=list(mapping) + ["a.z"], namespace_options=mapping
            )
        )

        self.assertEqual(set(helper.map_db("a")), set(["a", "b", "c"]))
        self.assertEqual(helper.map_db("d"), [])

        self.assertEqual(helper.map_namespace("a.x"), "b.x")
        self.assertEqual(helper.map_namespace("a.z"), "a.z")
        self.assertEqual(helper.map_namespace("d.x"), None)

        self.assertEqual(helper.map_collection("a", "x"), ("b", "x"))
        self.assertEqual(helper.map_collection("a", "z"), ("a", "z"))
        self.assertEqual(helper.map_collection("d", "x"), (None, None))

    def test_create_collection(self):
        self.initOplogThread()
        pymongo.collection.Collection(self.primary_conn["test"], "test", create=True)
        assert_soon(lambda: self.docman.commands)
        command = self.docman.commands[0]
        self.assertEqual(command["create"], "test")

    def test_create_collection_skipped(self):
        self.initOplogThread(["test.test"])

        pymongo.collection.Collection(self.primary_conn["test2"], "test2", create=True)
        pymongo.collection.Collection(self.primary_conn["test"], "test", create=True)

        assert_soon(lambda: self.docman.commands)
        self.assertEqual(len(self.docman.commands), 1)
        command = self.docman.commands[0]
        self.assertEqual(command["create"], "test")

    def test_drop_collection(self):
        self.initOplogThread()
        coll = pymongo.collection.Collection(
            self.primary_conn["test"], "test", create=True
        )
        coll.drop()
        assert_soon(lambda: len(self.docman.commands) == 2)
        self.assertEqual(self.docman.commands[1], {"drop": "test"})

    def test_drop_database(self):
        self.initOplogThread()
        pymongo.collection.Collection(self.primary_conn["test"], "test", create=True)
        self.primary_conn.drop_database("test")
        assert_soon(lambda: len(self.docman.commands) == 2)
        self.assertEqual(self.docman.commands[1], {"dropDatabase": 1})

    def test_rename_collection(self):
        self.initOplogThread()
        coll = pymongo.collection.Collection(
            self.primary_conn["test"], "test", create=True
        )
        coll.rename("test2")
        assert_soon(lambda: len(self.docman.commands) == 2)
        self.assertEqual(self.docman.commands[1].get("renameCollection"), "test.test")
        self.assertEqual(self.docman.commands[1].get("to"), "test.test2")

    def test_rename_collection_with_mapping(self):
        """renameCollection should map the source namespace and derive the
        target from the mapped DB + the user's intended collection name."""
        self.initOplogThread(
            namespace_set=["test.foo"],
            namespace_options={"test.foo": "test_db.mapped_foo"},
        )
        coll = pymongo.collection.Collection(
            self.primary_conn["test"], "foo", create=True
        )
        coll.rename("bar")
        assert_soon(lambda: len(self.docman.commands) >= 1)
        rename_cmd = None
        for cmd in self.docman.commands:
            if "renameCollection" in cmd:
                rename_cmd = cmd
                break
        self.assertIsNotNone(rename_cmd)
        self.assertEqual(rename_cmd["renameCollection"], "test_db.mapped_foo")
        self.assertEqual(rename_cmd["to"], "test_db.bar")

    def test_rename_collection_cross_db(self):
        """Cross-DB rename on source should stay within the mapped
        destination DB."""
        self.initOplogThread(
            namespace_set=["db1.col"],
            namespace_options={"db1.col": "db2.new_col"},
        )
        pymongo.collection.Collection(
            self.primary_conn["db1"], "col", create=True
        )
        # Use admin command directly for cross-DB rename.
        self.primary_conn.admin.command(
            "renameCollection", "db1.col", to="db3.renamed"
        )
        assert_soon(lambda: len(self.docman.commands) >= 1)
        rename_cmd = None
        for cmd in self.docman.commands:
            if "renameCollection" in cmd:
                rename_cmd = cmd
                break
        self.assertIsNotNone(rename_cmd)
        self.assertEqual(rename_cmd["renameCollection"], "db2.new_col")
        # Target DB is db2 (from mapping), not db3 (from source command).
        self.assertEqual(rename_cmd["to"], "db2.renamed")

    def test_rename_collection_drop_target(self):
        """dropTarget option should be forwarded to the target rename."""
        self.initOplogThread(
            namespace_set=["test.foo"],
            namespace_options={"test.foo": "test_db.mapped_foo"},
        )
        coll = pymongo.collection.Collection(
            self.primary_conn["test"], "foo", create=True
        )
        # Create the target collection so dropTarget is meaningful.
        pymongo.collection.Collection(
            self.primary_conn["test"], "bar", create=True
        )
        coll.rename("bar", dropTarget=True)
        assert_soon(lambda: len(self.docman.commands) >= 1)
        rename_cmd = None
        for cmd in self.docman.commands:
            if "renameCollection" in cmd:
                rename_cmd = cmd
                break
        self.assertIsNotNone(rename_cmd)
        self.assertTrue(rename_cmd.get("dropTarget"))

    def test_rename_collection_not_in_mapping(self):
        """Rename of a collection not in the mapping should be skipped."""
        self.initOplogThread(
            namespace_set=["test.foo"],
            namespace_options={"test.foo": "test_db.mapped_foo"},
        )
        # Create and rename a collection that is NOT in the mapping.
        coll = pymongo.collection.Collection(
            self.primary_conn["test"], "unmapped", create=True
        )
        coll.rename("unmapped2")
        # Give some time for the oplog to be processed.
        import time
        time.sleep(2)
        for cmd in self.docman.commands:
            self.assertNotIn("renameCollection", cmd)

    def test_drop_collection_with_mapping(self):
        """drop collection should work with namespace mapping."""
        self.initOplogThread(
            namespace_set=["test.foo"],
            namespace_options={"test.foo": "test_db.mapped_foo"},
        )
        coll = pymongo.collection.Collection(
            self.primary_conn["test"], "foo", create=True
        )
        coll.drop()
        assert_soon(lambda: len(self.docman.commands) >= 1)
        drop_cmd = None
        for cmd in self.docman.commands:
            if "drop" in cmd:
                drop_cmd = cmd
                break
        self.assertIsNotNone(drop_cmd)
        self.assertEqual(drop_cmd["drop"], "mapped_foo")

    def test_create_collection_with_mapping(self):
        """create collection should work with namespace mapping."""
        self.initOplogThread(
            namespace_set=["test.foo"],
            namespace_options={"test.foo": "test_db.mapped_foo"},
        )
        pymongo.collection.Collection(
            self.primary_conn["test"], "foo", create=True
        )
        assert_soon(lambda: len(self.docman.commands) >= 1)
        create_cmd = None
        for cmd in self.docman.commands:
            if "create" in cmd:
                create_cmd = cmd
                break
        self.assertIsNotNone(create_cmd)
        self.assertEqual(create_cmd["create"], "mapped_foo")


class TestHandleCommandMapping(unittest.TestCase):
    """Unit tests for handle_command mapping logic using a mock MongoDB
    client.  These tests do not require a running replica set."""

    def _make_docman(self, namespace_set=None, namespace_options=None):
        from unittest.mock import MagicMock
        from mongo_connector.doc_managers.mongo_doc_manager import DocManager

        dm = DocManager.__new__(DocManager)
        dm.mongo = MagicMock()
        dm.command_helper = CommandHelper(
            NamespaceConfig(
                namespace_set=namespace_set,
                namespace_options=namespace_options,
            )
        )
        return dm

    def test_rename_mapping_same_db(self):
        dm = self._make_docman(
            namespace_set=["src.foo"],
            namespace_options={"src.foo": "dst.mapped_foo"},
        )
        dm.handle_command(
            {"renameCollection": "src.foo", "to": "src.bar"}, "admin.$cmd", 1
        )
        dm.mongo.admin.command.assert_called_once_with(
            "renameCollection", "dst.mapped_foo", to="dst.bar"
        )

    def test_rename_mapping_cross_db(self):
        dm = self._make_docman(
            namespace_set=["db1.col"],
            namespace_options={"db1.col": "db2.new_col"},
        )
        dm.handle_command(
            {"renameCollection": "db1.col", "to": "db3.renamed"},
            "admin.$cmd",
            1,
        )
        dm.mongo.admin.command.assert_called_once_with(
            "renameCollection", "db2.new_col", to="db2.renamed"
        )

    def test_rename_drop_target_forwarded(self):
        dm = self._make_docman(
            namespace_set=["src.foo"],
            namespace_options={"src.foo": "dst.mapped_foo"},
        )
        dm.handle_command(
            {
                "renameCollection": "src.foo",
                "to": "src.bar",
                "dropTarget": True,
            },
            "admin.$cmd",
            1,
        )
        dm.mongo.admin.command.assert_called_once_with(
            "renameCollection",
            "dst.mapped_foo",
            to="dst.bar",
            dropTarget=True,
        )

    def test_rename_not_in_mapping_skipped(self):
        dm = self._make_docman(
            namespace_set=["src.foo"],
            namespace_options={"src.foo": "dst.mapped_foo"},
        )
        dm.handle_command(
            {"renameCollection": "src.other", "to": "src.other2"},
            "admin.$cmd",
            1,
        )
        dm.mongo.admin.command.assert_not_called()

    def test_rename_no_mapping_identity(self):
        """Without any namespace config, rename passes through as-is."""
        dm = self._make_docman()
        dm.handle_command(
            {"renameCollection": "test.foo", "to": "test.bar"},
            "admin.$cmd",
            1,
        )
        dm.mongo.admin.command.assert_called_once_with(
            "renameCollection", "test.foo", to="test.bar"
        )

    def test_drop_mapping(self):
        dm = self._make_docman(
            namespace_set=["src.foo"],
            namespace_options={"src.foo": "dst.mapped_foo"},
        )
        dm.handle_command({"drop": "foo"}, "src.$cmd", 1)
        dm.mongo.__getitem__.assert_called_with("dst")
        dm.mongo.__getitem__.return_value.drop_collection.assert_called_once_with(
            "mapped_foo"
        )

    def test_create_mapping(self):
        dm = self._make_docman(
            namespace_set=["src.foo"],
            namespace_options={"src.foo": "dst.mapped_foo"},
        )
        dm.handle_command({"create": "foo"}, "src.$cmd", 1)
        dm.mongo.__getitem__.assert_called_with("dst")
        dm.mongo.__getitem__.return_value.create_collection.assert_called_once_with(
            "mapped_foo"
        )


if __name__ == "__main__":
    unittest.main()
