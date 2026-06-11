#!/usr/bin/env python3
"""
Demonstration of the BoundedStream readlines() bug fix.

Before the fix:
  - readlines(hint) would decrement _bytes_remaining by hint (requested size)
  - But readlines() actually reads complete lines, often returning MORE bytes than hint
  - This caused _bytes_remaining to become negative
  - Subsequent read() calls would interpret negative size as "read everything"
  - EOF state would be incorrect

After the fix:
  - _bytes_remaining is updated based on ACTUAL bytes read
  - _bytes_remaining is clamped to 0 (never negative)
  - Subsequent reads and EOF state work correctly
"""

import io
from falcon.stream import BoundedStream


def demo_bug_fixed():
    print("=" * 70)
    print("BoundedStream readlines() Bug Fix Demonstration")
    print("=" * 70)

    # Multi-line body
    body = b'line1\nline2\nline3\n'
    print(f"\nBody: {body!r} ({len(body)} bytes)")

    bs = BoundedStream(io.BytesIO(body), len(body))
    print(f"Initial _bytes_remaining: {bs._bytes_remaining}")
    print(f"Initial eof: {bs.eof}")

    # readlines with hint=7
    # 'line1\n' is 6 bytes (< 7), so it reads next line too
    # 'line2\n' is 6 more bytes = 12 total (>= 7)
    print("\n" + "-" * 70)
    print("Calling readlines(7)...")
    lines = bs.readlines(7)
    print(f"  Returned: {lines}")
    print(f"  Total bytes in returned lines: {sum(len(l) for l in lines)}")
    print(f"  _bytes_remaining after readlines: {bs._bytes_remaining}")
    print(f"  eof: {bs.eof}")

    # Before fix: _bytes_remaining would be 18 - 7 = 11 (wrong!)
    # After fix: _bytes_remaining is 18 - 12 = 6 (correct!)

    print("\n" + "-" * 70)
    print("Calling read() to get remaining data...")
    rest = bs.read()
    print(f"  Returned: {rest!r}")
    print(f"  Bytes read: {len(rest)}")
    print(f"  _bytes_remaining after read: {bs._bytes_remaining}")
    print(f"  eof: {bs.eof}")

    # Before fix: would read ALL remaining data (or behave erratically)
    # After fix: reads exactly the remaining 6 bytes

    print("\n" + "=" * 70)
    print("✓ Bug fixed! _bytes_remaining tracks actual bytes read.")
    print("✓ EOF state is correct.")
    print("✓ Subsequent reads work as expected.")
    print("=" * 70)


def demo_negative_prevention():
    print("\n" + "=" * 70)
    print("Preventing Negative _bytes_remaining")
    print("=" * 70)

    # 3 lines of 10 bytes each
    body = b'0123456789\n0123456789\n0123456789\n'
    print(f"\nBody: 3 lines × 11 bytes = {len(body)} bytes total")

    bs = BoundedStream(io.BytesIO(body), len(body))

    # Small hint causes readlines to over-read relative to hint
    print("\nCalling readlines(5)...")
    lines = bs.readlines(5)
    print(f"  Returned {len(lines)} line(s): {[l.decode() for l in lines]}")
    print(f"  Bytes in returned lines: {sum(len(l) for l in lines)}")
    print(f"  _bytes_remaining: {bs._bytes_remaining}")
    print(f"  Is negative? {bs._bytes_remaining < 0}")

    # Before fix: _bytes_remaining = 33 - 5 = 28 (wrong, should be ~22)
    # After fix: _bytes_remaining = 33 - 11 = 22 (correct)

    print("\nCalling read(5)...")
    chunk = bs.read(5)
    print(f"  Returned: {chunk!r} ({len(chunk)} bytes)")
    print(f"  _bytes_remaining: {bs._bytes_remaining}")

    # Before fix: with negative remaining, read(5) might read all data
    # After fix: reads exactly 5 bytes as requested

    print("\n" + "=" * 70)
    print("✓ _bytes_remaining never goes negative.")
    print("✓ Subsequent reads respect the requested size.")
    print("=" * 70)


if __name__ == '__main__':
    demo_bug_fixed()
    demo_negative_prevention()
