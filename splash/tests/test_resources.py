# -*- coding: utf-8 -*-
"""
Unit tests for splash.resources, focused on BaseRenderResource._log_stats.

These tests don't need a running Splash/QT stack: they drive _log_stats with
lightweight fakes and capture the ``events`` log entry it emits.
"""
import json
import time

from twisted.python import log

from splash.resources import BaseRenderResource


class _FakeQueue:
    pending = []


class _FakePool:
    js_profiles_path = None
    active = []
    queue = _FakeQueue()


class _FakeClient:
    host = "127.0.0.1"


class _FakeRequest:
    """Minimal stand-in for a twisted.web Request, enough for _log_stats."""

    def __init__(self, user_agent, path=b"/render.html", method=b"GET",
                 code=200):
        self.path = path
        self.method = method
        self.code = code
        self.starttime = time.time()
        self.client = _FakeClient()
        self._user_agent = user_agent

    def getHeader(self, name):
        if name.lower() == b"user-agent":
            return self._user_agent
        return None


def _make_resource(dont_log_args=()):
    return BaseRenderResource(
        pool=_FakePool(),
        max_timeout=60,
        argument_cache=None,
        browser_engines_enabled=["webkit"],
        dont_log_args=dont_log_args,
    )


def _capture_log_stats(resource, request, options=None):
    """Call _log_stats and return the decoded JSON of its ``events`` log line.

    Raises AssertionError if _log_stats does not emit an events message
    (e.g. because it raised before reaching log.msg).
    """
    events = []
    log.addObserver(events.append)
    try:
        resource._log_stats(request, options or {})
    finally:
        log.removeObserver(events.append)

    for event in events:
        if event.get("system") != "events":
            continue
        message = event.get("message")
        if not message:
            continue
        return json.loads(message[0].decode("utf-8"))
    raise AssertionError("_log_stats did not emit an 'events' log message")


def test_log_stats_handles_non_utf8_user_agent():
    # 0xff/0xfe are never valid UTF-8 lead bytes; this is the kind of header
    # that used to raise UnicodeDecodeError and break _finish_request.
    resource = _make_resource()
    request = _FakeRequest(user_agent=b"Mozilla/5.0 \xff\xfe bad-bytes")

    # The key assertion: this must not raise.
    logged = _capture_log_stats(resource, request)

    # Bad bytes are replaced rather than dropped, and valid parts survive.
    assert logged["user-agent"].startswith("Mozilla/5.0 ")
    assert logged["user-agent"].endswith(" bad-bytes")
    assert "\ufffd" in logged["user-agent"]


def test_log_stats_keeps_valid_user_agent_unchanged():
    resource = _make_resource()
    ua = u"Mozilla/5.0 (Wïndòws) Späsh/1.0"
    request = _FakeRequest(user_agent=ua.encode("utf-8"))

    logged = _capture_log_stats(resource, request)

    # errors="replace" is a no-op for valid UTF-8: behaviour is unchanged.
    assert logged["user-agent"] == ua


def test_log_stats_missing_user_agent_is_none():
    resource = _make_resource()
    request = _FakeRequest(user_agent=None)

    logged = _capture_log_stats(resource, request)

    assert logged["user-agent"] is None


def test_log_stats_empty_user_agent_is_none():
    # An empty header value historically logged as None, not "".
    resource = _make_resource()
    request = _FakeRequest(user_agent=b"")

    logged = _capture_log_stats(resource, request)

    assert logged["user-agent"] is None


def test_log_stats_masks_sensitive_args_with_bad_user_agent():
    # Sensitive-arg masking must keep working even when the UA is invalid.
    resource = _make_resource(dont_log_args={"secret"})
    request = _FakeRequest(user_agent=b"\xff\xfe")

    logged = _capture_log_stats(
        resource, request,
        options={"url": "http://example.com", "secret": "p4ssw0rd"},
    )

    assert logged["args"]["url"] == "http://example.com"
    assert logged["args"]["secret"] == "***"
