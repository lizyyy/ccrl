# -*- coding: utf-8 -*-
from __future__ import absolute_import, print_function, division


import operator
from petl.compat import text_type


from petl.util.base import Table, asindices, Record


def validate(table, constraints=None, header=None):
    """
    Validate a `table` against a set of `constraints` and/or an expected
    `header`, e.g.::

        >>> import petl as etl
        >>> # define some validation constraints
        ... header = ('foo', 'bar', 'baz')
        >>> constraints = [
        ...     dict(name='foo_int', field='foo', test=int),
        ...     dict(name='bar_date', field='bar', test=etl.dateparser('%Y-%m-%d')),
        ...     dict(name='baz_enum', field='baz', assertion=lambda v: v in ['Y', 'N']),
        ...     dict(name='not_none', assertion=lambda row: None not in row),
        ...     dict(name='qux_int', field='qux', test=int, optional=True),
        ... ]
        >>> # now validate a table
        ... table = (('foo', 'bar', 'bazzz'),
        ...          (1, '2000-01-01', 'Y'),
        ...          ('x', '2010-10-10', 'N'),
        ...          (2, '2000/01/01', 'Y'),
        ...          (3, '2015-12-12', 'x'),
        ...          (4, None, 'N'),
        ...          ('y', '1999-99-99', 'z'),
        ...          (6, '2000-01-01'),
        ...          (7, '2001-02-02', 'N', True))
        >>> problems = etl.validate(table, constraints=constraints, header=header)
        >>> problems.lookall()
        +--------------+-----+-------+--------------+------------------+
        | name         | row | field | value        | error            |
        +==============+=====+=======+==============+==================+
        | '__header__' |   0 | None  | None         | 'AssertionError' |
        +--------------+-----+-------+--------------+------------------+
        | 'foo_int'    |   2 | 'foo' | 'x'          | 'ValueError'     |
        +--------------+-----+-------+--------------+------------------+
        | 'bar_date'   |   3 | 'bar' | '2000/01/01' | 'ValueError'     |
        +--------------+-----+-------+--------------+------------------+
        | 'baz_enum'   |   4 | 'baz' | 'x'          | 'AssertionError' |
        +--------------+-----+-------+--------------+------------------+
        | 'bar_date'   |   5 | 'bar' | None         | 'AttributeError' |
        +--------------+-----+-------+--------------+------------------+
        | 'not_none'   |   5 | None  | None         | 'AssertionError' |
        +--------------+-----+-------+--------------+------------------+
        | 'foo_int'    |   6 | 'foo' | 'y'          | 'ValueError'     |
        +--------------+-----+-------+--------------+------------------+
        | 'bar_date'   |   6 | 'bar' | '1999-99-99' | 'ValueError'     |
        +--------------+-----+-------+--------------+------------------+
        | 'baz_enum'   |   6 | 'baz' | 'z'          | 'AssertionError' |
        +--------------+-----+-------+--------------+------------------+
        | '__len__'    |   7 | None  |            2 | 'AssertionError' |
        +--------------+-----+-------+--------------+------------------+
        | 'baz_enum'   |   7 | 'baz' | None         | 'AssertionError' |
        +--------------+-----+-------+--------------+------------------+
        | '__len__'    |   8 | None  |            4 | 'AssertionError' |
        +--------------+-----+-------+--------------+------------------+

    Returns a table of validation problems.

    """  # noqa

    return ProblemsView(table, constraints=constraints, header=header)


Table.validate = validate


class ProblemsView(Table):

    def __init__(self, table, constraints, header):
        self.table = table
        self.constraints = constraints
        self.header = header

    def __iter__(self):
        return iterproblems(self.table, self.constraints, self.header)


def normalize_constraints(constraints, flds):
    """
    Return a defensively-copied list of constraints suitable for validation:

      * ``constraints=None`` becomes ``[]``
      * each dict is shallow-copied so caller data is never mutated
      * optional constraints whose ``field`` is absent from *flds* are dropped

    A constraint is kept when **either**:

    * it is *not* marked ``optional`` (must always run, even if its field is
      missing — the getter will then raise a ``FieldSelectionError``), **or**
    * its ``field`` is present in *flds*.

    This filter is the single place that decides whether an optional
    constraint should be silently skipped.  Any future logic that wants to
    "skip optional" must go through here so the behaviour stays consistent.
    """
    local_constraints = constraints or []
    local_constraints = [dict(**c) for c in local_constraints]
    local_constraints = [
        c for c in local_constraints
        if not c.get('optional') or c.get('field') in flds
    ]
    return local_constraints


def _check_header(expected_header, actual_header):
    """Yield a ``__header__`` problem row when the headers do not match.

    Returns the field list that downstream phases should use (always the
    *expected* fields when an expected header was given, otherwise the
    stringified actual header).
    """
    if expected_header is None:
        flds = list(map(text_type, actual_header))
        return flds, ()

    expected_flds = list(map(text_type, expected_header))
    actual_flds = list(map(text_type, actual_header))
    problems = ()
    if expected_flds != actual_flds:
        problems = (('__header__', 0, None, None, 'AssertionError'),)
    return expected_flds, problems


def _prepare_getters(local_constraints, flds):
    """Attach a ``getter`` to each constraint that lacks one.

    For field-level constraints the getter is an ``operator.itemgetter``
    resolved via :func:`asindices`, which raises
    :class:`~petl.errors.FieldSelectionError` when the field name is absent.
    """
    for constraint in local_constraints:
        if 'getter' in constraint:
            continue
        if 'field' in constraint:
            indices = asindices(flds, constraint['field'])
            constraint['getter'] = operator.itemgetter(*indices)


def _check_row_length(row, expected_len, row_index):
    """Yield a ``__len__`` problem when *row* length differs from expected."""
    length = len(row)
    if length != expected_len:
        yield ('__len__', row_index, None, length, 'AssertionError')


def _check_row_constraints(local_constraints, row, flds, row_index):
    """Yield a problem tuple for every user-defined constraint that fails."""
    record = Record(row, flds)
    for constraint in local_constraints:
        name = constraint.get('name', None)
        field = constraint.get('field', None)
        assertion = constraint.get('assertion', None)
        test = constraint.get('test', None)
        getter = constraint.get('getter', lambda x: x)
        try:
            target = getter(record)
        except Exception as e:
            yield (name, row_index, field, None, type(e).__name__)
        else:
            value = target if field else None
            if test is not None:
                try:
                    test(target)
                except Exception as e:
                    yield (name, row_index, field, value, type(e).__name__)
            if assertion is not None:
                try:
                    assert assertion(target)
                except Exception as e:
                    yield (name, row_index, field, value, type(e).__name__)


def iterproblems(table, constraints, expected_header):

    outhdr = ('name', 'row', 'field', 'value', 'error')
    yield outhdr

    # -- 1. read actual header ------------------------------------------------
    it = iter(table)
    try:
        actual_header = next(it)
    except StopIteration:
        actual_header = []

    # -- 2. header check ------------------------------------------------------
    flds, header_problems = _check_header(expected_header, actual_header)
    for p in header_problems:
        yield p

    # -- 3. copy / filter constraints -----------------------------------------
    local_constraints = normalize_constraints(constraints, flds)

    # -- 4. prepare getters ---------------------------------------------------
    _prepare_getters(local_constraints, flds)

    # -- 5. row-level checks (length + user constraints) ----------------------
    expected_len = len(flds)
    for i, row in enumerate(it):
        row = tuple(row)
        row_index = i + 1

        for p in _check_row_length(row, expected_len, row_index):
            yield p
        for p in _check_row_constraints(local_constraints, row, flds, row_index):
            yield p
