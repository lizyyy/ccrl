# -*- coding: utf-8 -*-
from __future__ import absolute_import, print_function, division


import logging

import pytest

import petl as etl
from petl.transform.validation import validate, normalize_constraints
from petl.test.helpers import ieq
from petl.errors import FieldSelectionError


logger = logging.getLogger(__name__)
debug = logger.debug


def test_constraints():

    constraints = [
        dict(name='C1', field='foo', test=int),
        dict(name='C2', field='bar', test=etl.dateparser('%Y-%m-%d')),
        dict(name='C3', field='baz', assertion=lambda v: v in ['Y', 'N']),
        dict(name='C4', assertion=lambda row: None not in row)
    ]

    table = (('foo', 'bar', 'baz'),
             (1, '2000-01-01', 'Y'),
             ('x', '2010-10-10', 'N'),
             (2, '2000/01/01', 'Y'),
             (3, '2015-12-12', 'x'),
             (4, None, 'N'),
             ('y', '1999-99-99', 'z'))

    expect = (('name', 'row', 'field', 'value', 'error'),
              ('C1', 2, 'foo', 'x', 'ValueError'),
              ('C2', 3, 'bar', '2000/01/01', 'ValueError'),
              ('C3', 4, 'baz', 'x', 'AssertionError'),
              ('C2', 5, 'bar', None, 'AttributeError'),
              ('C4', 5, None, None, 'AssertionError'),
              ('C1', 6, 'foo', 'y', 'ValueError'),
              ('C2', 6, 'bar', '1999-99-99', 'ValueError'),
              ('C3', 6, 'baz', 'z', 'AssertionError'))

    actual = validate(table, constraints)
    debug(actual)

    ieq(expect, actual)
    ieq(expect, actual)


def test_non_optional_constraint_with_missing_field():
    constraints = [
        dict(name='C1', field='foo', test=int),
    ]

    table = (('bar', 'baz'),
             ('1999-99-99', 'z'))

    actual = validate(table, constraints)
    with pytest.raises(FieldSelectionError):
        debug(actual)


def test_optional_constraint_with_missing_field():
    constraints = [
        dict(name='C1', field='foo', test=int, optional=True),
    ]

    table = (('bar', 'baz'),
             ('1999-99-99', 'z'))

    expect = (('name', 'row', 'field', 'value', 'error'),)

    actual = validate(table, constraints)
    debug(actual)

    ieq(expect, actual)


def test_row_length():

    table = (('foo', 'bar', 'baz'),
             (1, '2000-01-01', 'Y'),
             ('x', '2010-10-10'),
             (2, '2000/01/01', 'Y', True))

    expect = (('name', 'row', 'field', 'value', 'error'),
              ('__len__', 2, None, 2, 'AssertionError'),
              ('__len__', 3, None, 4, 'AssertionError'))

    actual = validate(table)
    debug(actual)

    ieq(expect, actual)
    ieq(expect, actual)


def test_header():

    header = ('foo', 'bar', 'baz')

    table = (('foo', 'bar', 'bazzz'),
             (1, '2000-01-01', 'Y'),
             ('x', '2010-10-10', 'N'))

    expect = (('name', 'row', 'field', 'value', 'error'),
              ('__header__', 0, None, None, 'AssertionError'))

    actual = validate(table, header=header)
    debug(actual)

    ieq(expect, actual)
    ieq(expect, actual)

    header = ('foo', 'bar', 'baz', 'quux')

    table = (('foo', 'bar', 'baz'),
             (1, '2000-01-01', 'Y'),
             ('x', '2010-10-10', 'N'))

    expect = (('name', 'row', 'field', 'value', 'error'),
              ('__header__', 0, None, None, 'AssertionError'),
              ('__len__', 1, None, 3, 'AssertionError'),
              ('__len__', 2, None, 3, 'AssertionError'))

    actual = validate(table, header=header)
    debug(actual)

    ieq(expect, actual)
    ieq(expect, actual)


def test_validation_headerless():
    header = ('foo', 'bar', 'baz')
    table = []
    # Expect only a missing header - no exceptions please
    expect = (('name', 'row', 'field', 'value', 'error'),
              ('__header__', 0, None, None, 'AssertionError'))
    actual = validate(table, header=header)
    ieq(expect, actual)
    ieq(expect, actual)


def test_optional_constraint_with_header_mismatch():
    """Optional constraint on a field missing from the *actual* header should
    be silently skipped even when an expected header is supplied and the
    headers do not match."""
    header = ('foo', 'bar', 'baz')
    constraints = [
        dict(name='C1', field='qux', test=int, optional=True),
    ]

    # actual header differs from expected, but 'qux' is absent from both
    table = (('foo', 'bar', 'bazzz'),
             (1, '2000-01-01', 'Y'))

    expect = (('name', 'row', 'field', 'value', 'error'),
              ('__header__', 0, None, None, 'AssertionError'))

    actual = validate(table, constraints=constraints, header=header)
    ieq(expect, actual)


def test_mixed_optional_and_non_optional_missing_fields():
    """Non-optional constraint on a missing field must raise; optional one
    must be silently dropped."""
    constraints = [
        dict(name='required_missing', field='foo', test=int),
        dict(name='optional_missing', field='qux', test=int, optional=True),
    ]

    table = (('bar', 'baz'),
             ('2000-01-01', 'Y'))

    # Only the non-optional constraint should surface (via FieldSelectionError
    # raised by asindices when getter is built).
    actual = validate(table, constraints=constraints)
    with pytest.raises(FieldSelectionError):
        list(actual)


def test_optional_constraint_field_present_still_validates():
    """An optional constraint whose field IS present must behave identically
    to a non-optional one — it is only skipped when the field is absent."""
    constraints = [
        dict(name='C1', field='foo', test=int, optional=True),
    ]

    table = (('foo', 'bar'),
             (1, 'a'),
             ('x', 'b'))

    expect = (('name', 'row', 'field', 'value', 'error'),
              ('C1', 2, 'foo', 'x', 'ValueError'))

    actual = validate(table, constraints=constraints)
    ieq(expect, actual)


def test_empty_table_with_optional_missing_field():
    """An empty table (header only) should not emit rows; an optional
    constraint on a missing field must be silently dropped."""
    constraints = [
        dict(name='C1', field='qux', test=int, optional=True),
    ]

    table = (('foo', 'bar'),)  # header only, no data rows

    expect = (('name', 'row', 'field', 'value', 'error'),)

    actual = validate(table, constraints=constraints)
    ieq(expect, actual)


def test_empty_table_with_expected_header():
    """Completely empty table with an expected header yields a header
    problem but no row problems."""
    header = ('foo', 'bar', 'baz')
    table = []

    expect = (('name', 'row', 'field', 'value', 'error'),
              ('__header__', 0, None, None, 'AssertionError'))

    actual = validate(table, header=header)
    ieq(expect, actual)


def test_row_length_zero_columns():
    """A row with zero columns should be reported as a length problem."""
    table = (('foo', 'bar'),
             (),
             (1, 2))

    expect = (('name', 'row', 'field', 'value', 'error'),
              ('__len__', 1, None, 0, 'AssertionError'))

    actual = validate(table)
    ieq(expect, actual)


def test_normalize_constraints_does_not_mutate_input():
    """normalize_constraints must not modify the caller's constraint dicts."""
    original = [dict(name='C1', field='foo', test=int, optional=True)]
    original_copy = [dict(**original[0])]

    normalize_constraints(original, [])  # 'foo' not in flds -> dropped

    # The caller's list and dicts must be untouched.
    assert len(original) == 1
    assert original[0] == original_copy[0]
    assert 'getter' not in original[0]


def test_normalize_constraints_keeps_non_optional_missing():
    """A non-optional constraint on a missing field must be kept so that the
    getter phase can raise FieldSelectionError."""
    constraints = [dict(name='C1', field='missing', test=int)]
    result = normalize_constraints(constraints, ['foo', 'bar'])
    assert len(result) == 1
    assert result[0]['name'] == 'C1'


def test_normalize_constraints_drops_optional_missing():
    """An optional constraint on a missing field must be dropped."""
    constraints = [dict(name='C1', field='missing', test=int, optional=True)]
    result = normalize_constraints(constraints, ['foo', 'bar'])
    assert result == []
