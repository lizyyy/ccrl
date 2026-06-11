import io

import pytest

from falcon.stream import BoundedStream
from falcon.util.deprecation import DeprecatedWarning


@pytest.fixture
def bounded_stream():
    return BoundedStream(io.BytesIO(), 1024)


def test_not_writable(bounded_stream):
    assert not bounded_stream.writable()

    with pytest.raises(OSError):
        bounded_stream.write(b'something something')


def test_exhausted():
    bs = BoundedStream(io.BytesIO(b'foobar'), 6)
    assert not bs.eof
    with pytest.warns(DeprecatedWarning, match='Use `eof` instead'):
        assert not bs.is_exhausted
    assert bs.read() == b'foobar'
    assert bs.eof
    with pytest.warns(DeprecatedWarning, match='Use `eof` instead'):
        assert bs.is_exhausted


def test_readlines_with_hint_consumes_whole_line():
    # A single 101-byte line. readlines(hint=1) reads whole lines until the
    # cumulative size reaches the hint, so it consumes the entire line (101
    # bytes) even though only 1 byte was hinted. The remaining-byte count
    # must track the bytes actually read, not the hint.
    data = b'x' * 100 + b'\n'
    bs = BoundedStream(io.BytesIO(data), len(data))

    assert bs.readlines(1) == [data]
    assert bs._bytes_remaining == 0
    assert bs.eof
    assert bs.read() == b''


def test_readlines_with_hint_then_read_remaining():
    # Four 5-byte lines (20 bytes total). readlines(hint=7) reads whole lines
    # until cumulative >= 7, i.e. the first two lines (10 bytes).
    data = b'aaaa\nbbbb\ncccc\ndddd\n'
    bs = BoundedStream(io.BytesIO(data), len(data))

    assert bs.readlines(7) == [b'aaaa\n', b'bbbb\n']
    # Decremented by the 10 bytes actually read, not by the hint (7).
    assert bs._bytes_remaining == 10
    assert not bs.eof

    # The follow-up read must return exactly the unread remainder.
    assert bs.read() == b'cccc\ndddd\n'
    assert bs._bytes_remaining == 0
    assert bs.eof
    assert bs.read() == b''


def test_readlines_without_hint_reaches_eof():
    data = b'aaaa\nbbbb\ncccc\n'
    bs = BoundedStream(io.BytesIO(data), len(data))

    assert bs.readlines() == [b'aaaa\n', b'bbbb\n', b'cccc\n']
    assert bs._bytes_remaining == 0
    assert bs.eof
    assert bs.read() == b''


def test_readline_then_read_no_data_loss():
    # readline() with no limit stops at the first newline (6 bytes) rather
    # than consuming all remaining bytes, so the remaining count must not be
    # zeroed out -- otherwise the trailing data is lost on the next read().
    data = b'line1\n' + b'rest-no-newline'
    bs = BoundedStream(io.BytesIO(data), len(data))

    assert bs.readline() == b'line1\n'
    assert bs._bytes_remaining == len(b'rest-no-newline')
    assert not bs.eof

    assert bs.read() == b'rest-no-newline'
    assert bs.eof
