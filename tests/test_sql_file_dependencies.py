"""Tests for _SQLCommand._run_with_file_dependencies (used by ExecuteSQL and Copy).

These tests use mocks only — no real database is required.
"""
from unittest.mock import MagicMock, patch

import pytest

from mara_pipelines.commands.sql import ExecuteSQL, Copy


# ---------------------------------------------------------------------------
# Helpers
# ---------------------------------------------------------------------------

def _make_command(cmd_cls, *, file_dependencies=None, sql_statement='SELECT 1'):
    """Build a command instance wired into a minimal parent chain."""
    if cmd_cls is ExecuteSQL:
        cmd = cmd_cls(sql_statement=sql_statement, file_dependencies=file_dependencies)
    else:  # Copy
        cmd = cmd_cls(
            source_db_alias='src',
            target_table='t',
            sql_statement=sql_statement,
            file_dependencies=file_dependencies,
        )

    # Build a parent chain: Task -> Pipeline (with base_path)
    task_node = MagicMock()
    pipeline_node = MagicMock()
    pipeline_node.base_path.return_value = '/tmp/pipeline'
    task_node.parent = pipeline_node
    cmd.parent = task_node
    # node_path returns a list used as the DB key
    task_node.path.return_value = ['pipeline', 'task']
    return cmd


# ---------------------------------------------------------------------------
# ExecuteSQL.run — file_dependencies branches
# ---------------------------------------------------------------------------

class TestExecuteSQLFileDependencies:
    """Exercise ExecuteSQL.run() with the four relevant file-dependency branches."""

    @patch('mara_pipelines.commands.sql.shell.run_shell_command', return_value=True)
    def test_no_file_dependencies_success(self, _run_shell):
        """Without file_dependencies the command simply runs and returns True on success."""
        cmd = _make_command(ExecuteSQL)
        assert cmd.run() is True

    @patch('mara_pipelines.commands.sql.shell.run_shell_command', return_value=False)
    def test_no_file_dependencies_failure(self, _run_shell):
        """Without file_dependencies the command simply runs and returns False on failure."""
        cmd = _make_command(ExecuteSQL)
        assert cmd.run() is False

    @patch('mara_pipelines.commands.sql.file_dependencies')
    @patch('mara_pipelines.commands.sql.shell.run_shell_command')
    def test_not_modified_short_circuits(self, run_shell, fd):
        """When files have not changed the command is skipped (returns True, no shell call)."""
        fd.is_modified.return_value = False
        cmd = _make_command(ExecuteSQL, file_dependencies=['a.sql'])

        assert cmd.run() is True
        fd.is_modified.assert_called_once()
        fd.delete.assert_not_called()
        fd.update.assert_not_called()
        run_shell.assert_not_called()

    @patch('mara_pipelines.commands.sql.file_dependencies')
    @patch('mara_pipelines.commands.sql.shell.run_shell_command', return_value=True)
    def test_modified_run_succeeds_updates_hash(self, run_shell, fd):
        """When files changed and the run succeeds, delete is called first, then update."""
        fd.is_modified.return_value = True
        cmd = _make_command(ExecuteSQL, file_dependencies=['a.sql'])

        assert cmd.run() is True
        fd.delete.assert_called_once()
        fd.update.assert_called_once()
        # delete must happen before update — verify call order via the mock list
        calls = [c for c in fd.mock_calls if c[0] in ('delete', 'update')]
        assert calls[0][0] == 'delete'
        assert calls[1][0] == 'update'

    @patch('mara_pipelines.commands.sql.file_dependencies')
    @patch('mara_pipelines.commands.sql.shell.run_shell_command', return_value=False)
    def test_modified_run_fails_no_hash_update(self, run_shell, fd):
        """When files changed but the run fails, delete is called but update is NOT.

        This is the critical rollback-safety guarantee: no stale hash survives.
        """
        fd.is_modified.return_value = True
        cmd = _make_command(ExecuteSQL, file_dependencies=['a.sql'])

        assert cmd.run() is False
        fd.delete.assert_called_once()
        fd.update.assert_not_called()


# ---------------------------------------------------------------------------
# Copy.run — same four branches, confirming the shared helper is used
# ---------------------------------------------------------------------------

class TestCopyFileDependencies:

    @patch('mara_pipelines.commands.sql.shell.run_shell_command', return_value=True)
    def test_no_file_dependencies_success(self, _run_shell):
        cmd = _make_command(Copy)
        assert cmd.run() is True

    @patch('mara_pipelines.commands.sql.file_dependencies')
    @patch('mara_pipelines.commands.sql.shell.run_shell_command')
    def test_not_modified_short_circuits(self, run_shell, fd):
        fd.is_modified.return_value = False
        cmd = _make_command(Copy, file_dependencies=['a.sql'])

        assert cmd.run() is True
        fd.is_modified.assert_called_once()
        fd.delete.assert_not_called()
        fd.update.assert_not_called()
        run_shell.assert_not_called()

    @patch('mara_pipelines.commands.sql.file_dependencies')
    @patch('mara_pipelines.commands.sql.shell.run_shell_command', return_value=True)
    def test_modified_run_succeeds_updates_hash(self, run_shell, fd):
        fd.is_modified.return_value = True
        cmd = _make_command(Copy, file_dependencies=['a.sql'])

        assert cmd.run() is True
        fd.delete.assert_called_once()
        fd.update.assert_called_once()
        calls = [c for c in fd.mock_calls if c[0] in ('delete', 'update')]
        assert calls[0][0] == 'delete'
        assert calls[1][0] == 'update'

    @patch('mara_pipelines.commands.sql.file_dependencies')
    @patch('mara_pipelines.commands.sql.shell.run_shell_command', return_value=False)
    def test_modified_run_fails_no_hash_update(self, run_shell, fd):
        fd.is_modified.return_value = True
        cmd = _make_command(Copy, file_dependencies=['a.sql'])

        assert cmd.run() is False
        fd.delete.assert_called_once()
        fd.update.assert_not_called()


# ---------------------------------------------------------------------------
# dependency_type string correctness
# ---------------------------------------------------------------------------

class TestDependencyTypeStrings:
    """Ensure the dependency_type passed to file_dependencies functions is correct."""

    @patch('mara_pipelines.commands.sql.file_dependencies')
    @patch('mara_pipelines.commands.sql.shell.run_shell_command', return_value=True)
    def test_execute_sql_uses_correct_dependency_type(self, _run_shell, fd):
        fd.is_modified.return_value = True
        cmd = _make_command(ExecuteSQL, file_dependencies=['a.sql'], sql_statement='SELECT 1')
        cmd.run()

        dep_type = fd.is_modified.call_args[0][1]
        assert dep_type == 'ExecuteSQL SELECT 1'

    @patch('mara_pipelines.commands.sql.file_dependencies')
    @patch('mara_pipelines.commands.sql.shell.run_shell_command', return_value=True)
    def test_copy_uses_correct_dependency_type(self, _run_shell, fd):
        fd.is_modified.return_value = True
        cmd = _make_command(Copy, file_dependencies=['a.sql'], sql_statement='SELECT * FROM t')
        cmd.run()

        dep_type = fd.is_modified.call_args[0][1]
        assert dep_type == 'Copy SELECT * FROM t'
