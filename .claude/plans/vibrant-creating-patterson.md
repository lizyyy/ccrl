# Fix COPY FROM STDIN error recovery and add regression tests

## Context

When a COPY FROM STDIN operation encounters an error (e.g., mixing `write()`/`write_row()`
producing invalid data, `write_row()` with wrong column count, or a Python error during
serialization), the `finish()` method is supposed to cleanly terminate the COPY protocol
via `put_copy_end(error_msg)` and leave the connection in a usable `INERROR` state.

The current code has three bugs that can leave the connection stuck in `ACTIVE` (COPY_IN)
state or cause the original Python exception to be clobbered by a secondary error:

### Bug 1: `LibpqWriter.finish()` only catches `QueryCanceled`

When `copy_end()` is called with an error message, the server may return the *original*
COPY error (e.g., `UniqueViolation`, `BadCopyFileFormat`) rather than `QueryCanceled`.
`LibpqWriter.finish()` only catches `QueryCanceled`, so the server's error propagates,
clobbering the original Python exception and potentially leaving the connection in a
bad state.

### Bug 2: `LibpqWriter.finish()` has no fallback when `put_copy_end` itself fails

If `PQputCopyEnd` returns -1 (connection-level failure), `copy_end()` raises
`OperationalError` immediately. There's no fallback to `_try_cancel()` to recover
the connection.

### Bug 3: `QueuedLibpqWriter.finish()` re-raises worker error before base class can handle it

When the worker encounters a server error (e.g., connection died during COPY),
`QueuedLibpqWriter.finish()` raises the worker error before `super().finish(exc)` gets
a chance to cleanly terminate the COPY with the original Python error message.

### Additional issue: Pure Python formatters lack buffer rollback

The C extension's `format_row_text`/`format_row_binary` roll back the bytearray on
error, but the pure Python fallbacks in `_copy_base.py` do not. If `dump_sequence`
fails mid-row, partial data remains in `_write_buffer`, corrupting subsequent
`write_row()` calls.

---

## Files to modify

1. **`psycopg/psycopg/_copy_base.py`** — pure Python formatter buffer rollback
2. **`psycopg/psycopg/_copy_async.py`** — async `AsyncCopy.finish()`, `AsyncLibpqWriter.finish()`, `AsyncQueuedLibpqWriter.finish()`
3. **`psycopg/psycopg/_copy.py`** — sync equivalents (regenerated from `_copy_async.py`)
4. **`tests/test_copy_async.py`** — async regression tests
5. **`tests/test_copy.py`** — sync regression tests (regenerated from `test_copy_async.py`)

---

## Implementation

### 1. Add buffer rollback to pure Python formatters (`_copy_base.py`)

In `_format_row_text` and `_format_row_binary`, snapshot the bytearray length on entry
and restore it on any exception — matching the C extension behavior:

```python
def _format_row_text(row, tx, out):
    size = len(out)
    try:
        # ... existing body ...
    except Exception:
        del out[size:]
        raise

def _format_row_binary(row, tx, out):
    size = len(out)
    try:
        # ... existing body ...
    except Exception:
        del out[size:]
        raise
```

### 2. Fix `AsyncCopy.finish()` (`_copy_async.py`)

Wrap the COPY_IN branch in `try/finally` so `_finished` is always set, even if
`writer.finish()` raises.

### 3. Fix `AsyncLibpqWriter.finish()` (`_copy_async.py`)

Add `INERROR` to module-level imports. Then:

a. **Catch all exceptions from `copy_end()` when `bmsg` is set** (not just
   `QueryCanceled`). The server may return the original COPY error rather than
   `QueryCanceled` — suppress it since the Python error takes precedence.

b. **Add `_try_cancel()` fallback**: if `copy_end()` raises because `put_copy_end`
   itself failed (connection-level failure), and the connection is still `ACTIVE`,
   call `self.connection._try_cancel()` as a best-effort attempt to unstick it.
   Also use this fallback if `copy_end()` succeeded but the connection ended up
   in `INERROR` with `ACTIVE` status (shouldn't normally happen, but guard against it).

### 4. Fix `AsyncQueuedLibpqWriter.finish()` (`_copy_async.py`)

When both `self._worker_error` and `exc` (original Python error) are present:
- Call `super().finish(exc)` first to properly terminate the COPY.
- If `super().finish()` didn't raise (connection cleaned up successfully), raise
  the original `exc` so the user sees their error.
- If `super().finish()` raised (e.g., server returned error), let that propagate
  — but don't let the worker error clobber it.
- When only `self._worker_error` is present (no `exc`), raise it as before.

### 5. Regenerate sync files

```bash
python tools/async_to_sync.py psycopg/psycopg/_copy_async.py
python tools/async_to_sync.py tests/test_copy_async.py
```

Or manually mirror the async changes into the sync files.

### 6. Add regression tests (`tests/test_copy_async.py`)

Add a `TestCopyInErrorRecovery` class with parametrized tests that verify:
- The expected exception is raised
- The connection is in `INERROR` state after the error
- **The connection remains usable** (can ROLLBACK and execute new queries)

Test cases:
1. **`test_copy_in_error_write_str_binary`**: `write(str)` in binary mode → `TypeError`
2. **`test_copy_in_error_write_row_serialization`**: `write_row()` with bad data
   (e.g., `complex` to `int4`) → `TypeError`/`DataError`, using `set_types()`
3. **`test_copy_in_error_rowlen_mismatch_text`**: `write_row()` with 3 columns
   to a 2-column table (text, `set_types`) → error
4. **`test_copy_in_error_rowlen_mismatch_binary`**: same as above but binary format
5. **`test_copy_in_error_mid_stream`**: write valid rows, then trigger an error,
   verifying the server-side error is properly handled and connection recovers

---

## Verification

1. Run the full copy test suite (sync and async):
   ```bash
   pytest tests/test_copy_async.py -x -v
   pytest tests/test_copy.py -x -v
   ```
2. Verify the new regression tests pass:
   ```bash
   pytest tests/test_copy_async.py -x -v -k "error_recovery or error_reuse"
   pytest tests/test_copy.py -x -v -k "error_recovery or error_reuse"
   ```
3. Verify existing tests still pass (especially `test_copy_in_buffers_pg_error`,
   `test_copy_in_error`, `test_copy_in_error_empty`, `test_copy_in_buffers_with_py_error`,
   `test_clean_buffer_on_error`, `test_binary_partial_row`, `test_rowlen_mismatch`).
