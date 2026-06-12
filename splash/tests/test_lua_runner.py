# -*- coding: utf-8 -*-
"""
Unit tests for splash/lua_runner.py — focusing on late-arriving
async results after the runner has been stopped or cleared.
"""
import unittest
from unittest.mock import MagicMock

import pytest

lupa = pytest.importorskip("lupa")

from splash.lua_runner import BaseScriptRunner, AsyncCommand
from splash.lua import PyResult
from splash.errors import InternalError


# ---------------------------------------------------------------------------
# Helpers
# ---------------------------------------------------------------------------

def _make_log():
    """Return a no-op log function that accepts any kwargs."""
    def log(msg, min_level=None):
        pass
    return log


def _make_lua():
    """Return a minimal mock Lua runtime."""
    lua = MagicMock()
    lua.python2lua = lambda x: x
    lua.lua2python = lambda x: x
    lua.instruction_count = lambda: 0
    return lua


class _RecordingRunner(BaseScriptRunner):
    """Concrete BaseScriptRunner that records callback invocations."""

    def __init__(self, lua, strict=False):
        super().__init__(
            lua=lua,
            log=_make_log(),
            sandboxed=False,
            strict=strict,
        )
        self.results = []
        self.async_commands = []

    def on_result(self, result):
        self.results.append(result)

    def on_async_command(self, cmd):
        self.async_commands.append(cmd)


def _coroutine_yielding_async():
    """
    Return a coroutine function whose body yields one AsyncCommand,
    then returns 'done'.
    """
    def coro_func():
        cmd = AsyncCommand("wait", {})
        received = yield cmd          # runner sends back PyResult
        return "done"
    return coro_func


def _coroutine_returning_immediately():
    """Coroutine that returns a value without yielding any async command."""
    def coro_func():
        return "immediate"
    return coro_func


# ---------------------------------------------------------------------------
# Tests: BaseScriptRunner._is_stopped guard
# ---------------------------------------------------------------------------

class TestDispatchAfterStop(unittest.TestCase):

    def _start_runner_waiting(self, strict=False):
        """Start a runner that yields one AsyncCommand and pauses."""
        lua = _make_lua()
        runner = _RecordingRunner(lua, strict=strict)
        runner.start(_coroutine_yielding_async())
        # Runner is now waiting for the async command result.
        assert len(runner.async_commands) == 1
        assert runner._is_stopped is False
        return runner, runner.async_commands[0]

    def test_dispatch_after_stop_is_ignored(self):
        """Late dispatch with matching cmd_id after stop() must be dropped."""
        runner, cmd = self._start_runner_waiting()
        runner.stop()

        # Late result arrives for the exact cmd_id the runner was waiting for.
        runner.dispatch(cmd.id, PyResult.return_("late"))

        # on_result must NOT have been called (the coroutine must not resume).
        self.assertEqual(runner.results, [])

    def test_dispatch_after_stop_strict_no_error(self):
        """Strict mode must NOT raise InternalError for late results after stop()."""
        runner, cmd = self._start_runner_waiting(strict=True)
        runner.stop()

        # This must not raise.
        runner.dispatch(cmd.id, PyResult.return_("late"))
        self.assertEqual(runner.results, [])

    def test_dispatch_after_stop_mismatched_id_no_error(self):
        """Late dispatch with mismatched cmd_id after stop() must also be dropped."""
        runner, cmd = self._start_runner_waiting(strict=True)
        runner.stop()

        # Different cmd_id — would be out-of-order, but stopped guard fires first.
        runner.dispatch(cmd.id + 999, PyResult.return_("late"))
        self.assertEqual(runner.results, [])

    def test_normal_dispatch_still_works_before_stop(self):
        """Sanity: dispatch works normally when runner is not stopped."""
        runner, cmd = self._start_runner_waiting()

        # Deliver the expected result — coroutine should finish.
        runner.dispatch(cmd.id, PyResult.return_("ok"))

        # Coroutine returns 'done'.
        self.assertEqual(runner.results, ["done"])


# ---------------------------------------------------------------------------
# Tests: Strict mode still catches genuine out-of-order results
# ---------------------------------------------------------------------------

class TestStrictModeGenuineDisorder(unittest.TestCase):

    def test_strict_mode_catches_out_of_order_while_active(self):
        """
        When the runner is active (not stopped) and a result arrives for
        a different cmd_id, strict mode must raise InternalError.
        """
        lua = _make_lua()
        runner = _RecordingRunner(lua, strict=True)
        runner.start(_coroutine_yielding_async())

        assert len(runner.async_commands) == 1
        real_id = runner.async_commands[0].id

        # Deliver a result with a WRONG cmd_id while runner is active.
        with self.assertRaises(InternalError):
            runner.dispatch(real_id + 999, PyResult.return_("wrong"))

    def test_non_strict_silently_drops_out_of_order(self):
        """Non-strict mode silently drops out-of-order results."""
        lua = _make_lua()
        runner = _RecordingRunner(lua, strict=False)
        runner.start(_coroutine_yielding_async())

        real_id = runner.async_commands[0].id

        # Must not raise.
        runner.dispatch(real_id + 999, PyResult.return_("wrong"))

        # Coroutine should still be waiting (no result delivered).
        self.assertEqual(runner.results, [])


# ---------------------------------------------------------------------------
# Tests: SplashCoroutineRunner._exited guard
# ---------------------------------------------------------------------------

class TestSplashCoroutineRunnerClear(unittest.TestCase):
    """
    Test that SplashCoroutineRunner.dispatch() is a no-op after clear().
    """

    def _make_splash_runner(self, strict=False):
        from splash.qtrender_lua import SplashCoroutineRunner
        lua = _make_lua()
        splash = MagicMock()
        runner = SplashCoroutineRunner(
            lua=lua,
            splash=splash,
            log=_make_log(),
            sandboxed=False,
            strict=strict,
        )
        return runner

    def test_dispatch_after_clear_is_ignored(self):
        """dispatch() after clear() must be silently dropped."""
        runner = self._make_splash_runner()
        runner.start(_coroutine_yielding_async())

        assert len(runner.async_commands) == 1
        cmd = runner.async_commands[0]

        runner.clear()  # sets _exited = True

        # Late result — must not raise, must not call on_result.
        runner.dispatch(cmd.id, PyResult.return_("late"))
        # return_result is the default do_nothing lambda, so nothing to assert
        # except that no exception was raised.

    def test_dispatch_after_clear_strict_no_error(self):
        """Strict mode must NOT raise InternalError after clear()."""
        runner = self._make_splash_runner(strict=True)
        runner.start(_coroutine_yielding_async())

        cmd = runner.async_commands[0]
        runner.clear()

        # Must not raise InternalError.
        runner.dispatch(cmd.id, PyResult.return_("late"))

    def test_dispatch_after_clear_mismatched_id_strict_no_error(self):
        """
        Strict mode must NOT raise InternalError for mismatched cmd_id
        after clear().
        """
        runner = self._make_splash_runner(strict=True)
        runner.start(_coroutine_yielding_async())

        cmd = runner.async_commands[0]
        runner.clear()

        # Mismatched cmd_id — would be out-of-order, but _exited guard fires.
        runner.dispatch(cmd.id + 999, PyResult.return_("late"))


# ---------------------------------------------------------------------------
# Tests: with_timeout interaction (sub-runner stop is safe)
# ---------------------------------------------------------------------------

class TestWithTimeoutSubRunner(unittest.TestCase):
    """
    Simulate the with_timeout pattern: a sub-runner is stopped and then
    its async command result is delivered. Verify no crash.
    """

    def test_sub_runner_stop_then_dispatch_no_crash(self):
        """
        In with_timeout, stop() is called then cmd.return_result() is called.
        The sub-runner's dispatch must handle this gracefully.
        """
        lua = _make_lua()
        runner = _RecordingRunner(lua, strict=False)
        runner.start(_coroutine_yielding_async())

        cmd = runner.async_commands[0]

        # Simulate with_timeout timer callback:
        runner.stop()
        cmd.return_result(None, "timeout_over")

        # on_result may or may not be called (implementation detail),
        # but no exception must be raised.
        # The key assertion is that we get here without error.

    def test_sub_runner_stop_then_dispatch_strict_no_crash(self):
        """Same as above but in strict mode."""
        lua = _make_lua()
        runner = _RecordingRunner(lua, strict=True)
        runner.start(_coroutine_yielding_async())

        cmd = runner.async_commands[0]

        runner.stop()
        cmd.return_result(None, "timeout_over")
        # No exception raised — test passes.


if __name__ == "__main__":
    unittest.main()
