from __future__ import absolute_import, print_function, division


import operator

from petl.compat import text_type, binary_type, numeric_types


# ---------------------------------------------------------------------------
# Type-name helper (preserves Python 2 ordering for bytes/unicode)
# ---------------------------------------------------------------------------

def _typestr(x):
    """Return a type name string, using Python 2 names for bytes/unicode so
    that sort ordering stays consistent across Python versions."""
    if isinstance(x, binary_type):
        return 'str'
    if isinstance(x, text_type):
        return 'unicode'
    return type(x).__name__


# ---------------------------------------------------------------------------
# Comparable
# ---------------------------------------------------------------------------

class Comparable(object):
    """Wrapper class to allow for flexible comparison of objects of different
    types, preserving the relaxed sorting behaviour of Python 2 with
    additional flexibility to allow for comparison of arbitrary objects with
    the `None` value (for example, the date and time objects from the standard
    library cannot be directly compared with `None` in Python 2).

    """

    __slots__ = ['obj', 'inner']

    def __init__(self, obj):
        # store wrapped object unchanged
        self.inner = obj
        # wrap elements of lists/tuples so that nested comparisons also
        # benefit from the relaxed ordering
        if isinstance(obj, (list, tuple)):
            obj = tuple(Comparable(o) for o in obj)
        self.obj = obj

    # -- ordering -----------------------------------------------------------

    def __lt__(self, other):
        obj = self.obj
        if isinstance(other, Comparable):
            other = other.obj
        return _less_than(obj, other)

    def __eq__(self, other):
        if isinstance(other, Comparable):
            return self.obj == other.obj
        return self.obj == other

    def __le__(self, other):
        return self < other or self == other

    def __gt__(self, other):
        return not (self < other or self == other)

    def __ge__(self, other):
        return not (self < other)

    # -- string representations ---------------------------------------------

    def __str__(self):
        return str(self.obj)

    def __unicode__(self):
        return text_type(self.obj)

    def __repr__(self):
        return 'Comparable(' + repr(self.obj) + ')'

    # -- container protocol -------------------------------------------------

    def __iter__(self, *args, **kwargs):
        return iter(self.obj, *args, **kwargs)

    def __len__(self):
        return len(self.obj)

    def __getitem__(self, item):
        return self.obj.__getitem__(item)


# ---------------------------------------------------------------------------
# Core comparison logic (module-level for clarity and testability)
# ---------------------------------------------------------------------------

# Priority bands used by _less_than.  Lower number == sorts first.
#   None      -> 0  (always smallest)
#   numeric   -> 1
#   bytes     -> 2
#   unicode   -> 3
#   other     -> 4  (resolved by type name)

def _sort_key(obj):
    """Return an integer priority band for *obj* so that different types
    can be ordered consistently even when they are not mutually comparable."""
    if obj is None:
        return 0
    if isinstance(obj, numeric_types):
        return 1
    if isinstance(obj, binary_type):
        return 2
    if isinstance(obj, text_type):
        return 3
    return 4


def _less_than(obj, other):
    """Return ``True`` when *obj* should sort before *other*.

    The rules, applied in order, are:

    1. ``None`` is smaller than everything.
    2. Values in different *priority bands* (numeric, bytes, unicode, other)
       are ordered by band number.
    3. Within the same band a native ``<`` is attempted.
    4. If the native comparison raises ``TypeError`` (e.g. datetime vs.
       datetime-subclass that doesn't support it), fall back to comparing
       type-name strings (preserving Python 2 behaviour).
    """
    # -- 1. None is always smallest -----------------------------------------
    if obj is None:
        return other is not None
    if other is None:
        return False

    # -- 2. different priority bands ----------------------------------------
    obj_band = _sort_key(obj)
    other_band = _sort_key(other)
    if obj_band != other_band:
        return obj_band < other_band

    # -- 3 & 4. same band: try native, fall back to type name ---------------
    try:
        return obj < other
    except TypeError:
        return _typestr(obj) < _typestr(other)


# ---------------------------------------------------------------------------
# itemgetter compatible with mixed / missing data
# ---------------------------------------------------------------------------

def comparable_itemgetter(*args):
    """Return a callable that extracts one or more fields from a record and
    wraps the result in :class:`Comparable`.

    Unlike :func:`operator.itemgetter`, missing keys or indices are silently
    replaced with ``None`` instead of raising an exception.
    """
    if len(args) == 1:
        key = args[0]
        def getter(record):
            return Comparable(_safe_get(record, key))
    else:
        def getter(record):
            return Comparable(tuple(_safe_get(record, key) for key in args))
    return getter


def _safe_get(record, key, default=None):
    """Retrieve ``record[key]``, returning *default* on IndexError or KeyError."""
    try:
        return record[key]
    except (IndexError, KeyError):
        return default
