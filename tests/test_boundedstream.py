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


class TestReadlinesMultiLine:
    """Verify readlines() correctly tracks _bytes_remaining for multi-line bodies."""

    def test_readlines_then_read(self):
        """readlines() followed by read() should return remaining data."""
        body = b'line1\nline2\nline3\n'
        bs = BoundedStream(io.BytesIO(body), len(body))

        # readlines with hint=7: 'line1\n' is 6 bytes (< 7), so it reads
        # the next line too: 'line2\n' (6 more = 12 total >= 7)
        lines = bs.readlines(7)
        assert lines == [b'line1\n', b'line2\n']

        # Remaining: b'line3\n' (6 bytes)
        rest = bs.read()
        assert rest == b'line3\n'
        assert bs.eof

    def test_readlines_no_hint(self):
        """readlines() without hint reads all remaining lines."""
        body = b'a\nb\nc\n'
        bs = BoundedStream(io.BytesIO(body), len(body))

        lines = bs.readlines()
        assert lines == [b'a\n', b'b\n', b'c\n']
        assert bs.eof
        assert bs.read() == b''

    def test_readlines_large_hint(self):
        """readlines() with hint larger than body reads everything."""
        body = b'x\ny\n'
        bs = BoundedStream(io.BytesIO(body), len(body))

        lines = bs.readlines(1000)
        assert lines == [b'x\n', b'y\n']
        assert bs.eof

    def test_readline_short_line(self):
        """readline() with limit larger than actual line tracks remaining correctly."""
        body = b'hi\nrest'
        bs = BoundedStream(io.BytesIO(body), len(body))

        line = bs.readline(100)
        assert line == b'hi\n'

        # Should still be able to read the rest
        rest = bs.read()
        assert rest == b'rest'
        assert bs.eof

    def test_eof_after_readlines_exhausts(self):
        """eof is True after readlines consumes all data."""
        body = b'one\ntwo\n'
        bs = BoundedStream(io.BytesIO(body), len(body))
        assert not bs.eof

        bs.readlines()
        assert bs.eof
        assert bs._bytes_remaining == 0

    def test_bytes_remaining_never_negative(self):
        """_bytes_remaining must not go negative after readlines over-reads."""
        # 3 lines of 10 bytes each = 30 bytes total
        body = b'0123456789\n0123456789\n0123456789\n'
        bs = BoundedStream(io.BytesIO(body), len(body))

        # hint=5 causes readlines to read first line (10 bytes) >= hint
        lines = bs.readlines(5)
        assert len(lines) >= 1
        assert bs._bytes_remaining >= 0

        # Subsequent read should NOT read all remaining data due to negative remaining
        rest = bs.read(5)
        assert len(rest) <= 5

    def test_interleaved_readline_readlines_read(self):
        """Interleaved readline/readlines/read all track remaining correctly."""
        body = b'L1\nL2\nL3\nL4\n'
        bs = BoundedStream(io.BytesIO(body), len(body))

        assert bs.readline() == b'L1\n'
        assert not bs.eof

        lines = bs.readlines(4)
        assert lines == [b'L2\n', b'L3\n']

        assert bs.read() == b'L4\n'
        assert bs.eof
        assert bs.read() == b''
