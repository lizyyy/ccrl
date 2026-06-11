# BoundedStream readlines() Bug Fix

## Summary

Fixed a critical bug in `falcon.stream.BoundedStream` where `_bytes_remaining` was not correctly updated after `readlines()`, `readline()`, or `read()` calls, causing:
1. Incorrect EOF state
2. Subsequent reads returning wrong amount of data
3. `_bytes_remaining` potentially going negative

## Root Cause

The `_read()` helper method decremented `_bytes_remaining` by the **requested** size, not the **actual** bytes read:

```python
def _read(self, size, target):
    if size is None or size == -1 or size > self._bytes_remaining:
        size = self._bytes_remaining
    self._bytes_remaining -= size  # ❌ WRONG: uses requested size
    return target(size)
```

### Why This Is Wrong

**Case 1: `readlines(hint)` over-reads**
- Python's `readlines(hint)` reads complete lines until accumulated bytes ≥ hint
- Example: hint=5, but first line is "line1\n" (6 bytes) → returns 6 bytes
- Bug: `_bytes_remaining` decremented by 5, not 6
- Result: counter drifts, EOF detection fails

**Case 2: `readline(limit)` under-reads**
- If the line is shorter than limit, returns fewer bytes
- Example: limit=100, line is "hi\n" (3 bytes) → returns 3 bytes
- Bug: `_bytes_remaining` decremented by 100, not 3
- Result: thinks stream is more exhausted than it actually is

**Case 3: `read(size)` under-reads**
- Underlying stream may return fewer bytes than requested (EOF, network)
- Bug: same as above

**Case 4: Negative `_bytes_remaining`**
- When `readlines()` returns more bytes than hint, `_bytes_remaining` can go negative
- Example: `_bytes_remaining=10`, `readlines(10)` returns 15 bytes → `_bytes_remaining=-5`
- Next `read(5)` sees `5 > -5`, coerces size to `-5`, Python's `read(-5)` reads ALL data!

## The Fix

Updated `_read()` to:
1. Capture the result from `target(size)` first
2. Calculate actual bytes read (sum of line lengths for lists, length for bytes)
3. Decrement `_bytes_remaining` by actual bytes
4. Clamp to 0 to prevent negative values

```python
def _read(self, size, target):
    if size is None or size == -1 or size > self._bytes_remaining:
        size = self._bytes_remaining

    result = target(size)

    # Update based on ACTUAL bytes read
    if isinstance(result, list):
        self._bytes_remaining = max(
            0, self._bytes_remaining - sum(len(line) for line in result)
        )
    else:
        self._bytes_remaining = max(0, self._bytes_remaining - len(result))

    return result
```

## Test Coverage

Added comprehensive tests in `tests/test_boundedstream.py`:

1. **`test_readlines_then_read`** - Multi-line body with readlines() followed by read()
2. **`test_readlines_no_hint`** - readlines() without hint reads all lines
3. **`test_readlines_large_hint`** - readlines() with hint > body size
4. **`test_readline_short_line`** - readline() with limit > actual line length
5. **`test_eof_after_readlines_exhausts`** - EOF state after readlines() consumes all
6. **`test_bytes_remaining_never_negative`** - Ensures counter never goes negative
7. **`test_interleaved_readline_readlines_read`** - Mixed read operations

All tests pass ✓

## Impact

- **Backward compatible**: No API changes
- **Fixes real-world issues**: WSGI request body reading now works correctly
- **Prevents data corruption**: Subsequent reads return correct data
- **Correct EOF detection**: `stream.eof` property is accurate

## Files Modified

1. `falcon/stream.py` - Fixed `_read()` method (lines 64-101)
2. `tests/test_boundedstream.py` - Added 7 new test cases

## Verification

Run the demo script to see the fix in action:
```bash
python3 demo_fix.py
```

Run the test suite:
```bash
python3 -m pytest tests/test_boundedstream.py -v
```

All 9 tests pass (2 existing + 7 new).
