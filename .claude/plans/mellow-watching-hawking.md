# Fix JSON adapter memory leak and cursor isolation

## Context

`types/json.py` has two reported issues:
1. **Memory growth** when frequently registering custom `dumps`/`loads` with a context (connection/cursor)
2. **Cursor interference** — different cursors' JSON parsing occasionally affecting each other

After thorough code review, three root causes were identified.

## Bugs found

### Bug 1: Growing inheritance chain in `set_json_dumps` (primary memory leak)

`set_json_dumps` calls `_get_current_dumper()` to get the **currently registered** dumper as the base class for the new custom dumper. When called multiple times on the same context:

```
Call 1: base=JsonBinaryDumper → CustomJsonBinaryDumper (v1)
Call 2: base=CustomJsonBinaryDumper(v1) → CustomJsonBinaryDumper (v2, subclass of v1!)
Call 3: base=CustomJsonBinaryDumper(v2) → CustomJsonBinaryDumper (v3, subclass of v2!)
```

Each class is cached in `_dumpers_cache`, holds its `dumps` function via `_dumps`, and holds its parent via `__bases__`. The entire chain stays alive forever. Even calling with the **same** function creates a new class because the base type changed.

`set_json_loads` does NOT have this bug — it always uses the hardcoded original base classes (`JsonLoader`, etc.).

### Bug 2: Unbounded caches

`_dumpers_cache` and `_loaders_cache` are plain `dict` with no eviction. Every unique `(base_type, func_or_code)` combination adds an entry that is never removed, keeping the dynamically-created class and its captured function alive indefinitely.

### Bug 3: Wrong fallback dumper for `Jsonb` text format

`_default_dumpers[(Jsonb, PyFormat.TEXT)]` maps to `JsonDumper` instead of `JsonbDumper`. If `_get_current_dumper()` ever falls back to defaults for `Jsonb` text, the wrong OID (`JSON_OID` instead of `JSONB_OID`) is used.

## Files to modify

- `psycopg/psycopg/types/json.py` — main fix
- `tests/types/test_json.py` — new tests

## Implementation plan

### 1. Fix `set_json_dumps` — use original default dumpers as base

Replace the `_get_current_dumper()` lookup with a hardcoded grid that mirrors `set_json_loads`:

```python
def set_json_dumps(dumps, context=None):
    if context is None:
        _JsonDumper._dumps = dumps
    else:
        adapters = context.adapters
        grid = [
            (Json, PyFormat.BINARY, JsonBinaryDumper),
            (Json, PyFormat.TEXT, JsonDumper),
            (Jsonb, PyFormat.BINARY, JsonbBinaryDumper),
            (Jsonb, PyFormat.TEXT, JsonbDumper),
        ]
        for wrapper, format, base in grid:
            dumper = _make_dumper(base, dumps)
            adapters.register_dumper(wrapper, dumper)
```

This eliminates the growing inheritance chain and makes the dumper side consistent with the loader side.

### 2. Remove `_get_current_dumper` and `_default_dumpers`

They are no longer needed. This also removes the `_default_dumpers` typo bug.

### 3. Change caches to `WeakValueDictionary`

```python
from weakref import WeakValueDictionary

_dumpers_cache: WeakValueDictionary[_AdapterKey, type[abc.Dumper]] = WeakValueDictionary()
_loaders_cache: WeakValueDictionary[_AdapterKey, type[abc.Loader]] = WeakValueDictionary()
```

When all connections/cursors using a class are closed, the class becomes unreferenced and the weak reference auto-evicts. The lock-protected lookup pattern stays the same but uses `.get()` instead of `try/except KeyError` (WeakValueDictionary can raise `KeyError` on race conditions with GC).

### 4. Fix `_make_dumper` / `_make_loader` for WeakValueDictionary

Update the cache interaction to handle the weak-ref semantics properly:

```python
def _make_dumper(base, dumps, __lock=Lock()):
    with __lock:
        if key := _get_adapter_key(base, dumps):
            cached = _dumpers_cache.get(key)
            if cached is not None:
                return cached
        # ... create class ...
        if key:
            _dumpers_cache[key] = rv
        return rv
```

### 5. Add tests

Add tests covering:

- **Closure functions**: verify that closures with different captured variables produce independent adapters and don't interfere across cursors
- **Cursor-local repeated registration**: call `set_json_dumps`/`set_json_loads` many times on the same cursor and verify no inheritance chain growth (check that the class's `__bases__` stays at the original default)
- **Cursor isolation**: configure different `loads` on two cursors from the same connection, verify each uses its own function
- **Cache boundedness**: after registering and releasing many custom adapters, verify cache doesn't grow unboundedly (using `len()` on WeakValueDictionary after GC)
- **Same function repeated**: calling `set_json_dumps(same_func, cursor)` twice should return the same cached class (no new class creation)

## Verification

Run the existing test suite plus new tests:
```bash
cd psycopg && python -m pytest tests/types/test_json.py -v
```
