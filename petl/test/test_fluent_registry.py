from __future__ import absolute_import, print_function, division


import petl as etl
from petl.util.base import Table, IterContainer
from petl.util.fluent import (
    get_registry,
    get_binding_source,
    verify_bindings,
)
from petl.test.helpers import ieq, eq_


# Attributes that belong natively to IterContainer or Table itself.
# These are NOT monkey-patched and should NOT appear in the registry.
_NATIVE = set(dir(IterContainer)) | {
    '__getitem__',   # defined directly on Table
}


# -------------------------------------------------------------------
# Tests
# -------------------------------------------------------------------

def test_registry_populated():
    """After ``import petl``, the registry should contain many entries."""
    registry = get_registry()
    assert len(registry) >= 150, (
        'expected at least 150 registered fluent methods, got %d' % len(registry)
    )


def test_all_registered_methods_exist_on_table():
    """Every entry in the registry must correspond to an attribute on Table."""
    missing = []
    for name in get_registry():
        if not hasattr(Table, name):
            missing.append(name)
    assert missing == [], 'methods registered but missing from Table: %s' % missing


def test_all_registered_methods_callable():
    """Every registered method must be callable on Table."""
    not_callable = []
    for name in get_registry():
        attr = getattr(Table, name, None)
        if attr is not None and not callable(attr):
            not_callable.append(name)
    assert not_callable == [], (
        'methods registered but not callable on Table: %s' % not_callable
    )


def test_verify_bindings_clean():
    """verify_bindings() should return an empty list when everything is OK."""
    failures = verify_bindings()
    assert failures == [], 'verify_bindings() reported failures: %s' % failures


def test_known_sources():
    """Spot-check that well-known methods point to the right source modules."""
    expected = {
        'cut':       'petl.transform.basics',
        'sort':      'petl.transform.sorts',
        'select':    'petl.transform.selects',
        'join':      'petl.transform.joins',
        'convert':   'petl.transform.conversions',
        'tocsv':     'petl.io.csv',
        'tojson':    'petl.io.json',
        'look':      'petl.util.vis',
        'nrows':     'petl.util.counting',
        'lookup':    'petl.util.lookups',
        'validate':  'petl.transform.validate',
        'aggregate': 'petl.transform.reductions',
        'melt':      'petl.transform.reshape',
        'filldown':  'petl.transform.fills',
        'duplicates': 'petl.transform.dedup',
        'cache':     'petl.util.materialise',
        'progress':  'petl.util.timing',
        'stats':     'petl.util.statistics',
        'diffvalues': 'petl.util.misc',
        'todb':      'petl.io.db',
    }
    registry = get_registry()
    for method, expected_source in expected.items():
        actual = registry.get(method)
        assert actual == expected_source, (
            'method %r: expected source %r, got %r'
            % (method, expected_source, actual)
        )


def test_registry_covers_all_patched_methods():
    """CI gate: every non-native callable on Table should be in the registry.

    This catches the case where someone adds ``Table.xxx = func`` without
    calling ``register_bindings()``.
    """
    registry = get_registry()
    registered = set(registry.keys())

    # Collect all callable attributes on Table that are not native Python
    # dunders from object / IterContainer.
    patched = set()
    for name in dir(Table):
        # Skip standard Python dunders (from object)
        if name.startswith('__') and name.endswith('__') and name in _NATIVE:
            continue
        attr = getattr(Table, name, None)
        if attr is not None and callable(attr):
            patched.add(name)

    unregistered = sorted(patched - registered)
    assert unregistered == [], (
        'callable attributes on Table not registered in fluent registry: %s'
        % unregistered
    )


def test_fluent_chain_end_to_end():
    """Full fluent chain still produces correct results after registration."""
    table = etl.wrap([
        ('foo', 'bar', 'baz'),
        ('a',   1,    True),
        ('b',   2,    False),
        ('c',   2,    True),
        ('a',   3,    False),
    ])

    # Chain: cut -> select -> sort -> convert -> addfield
    result = (
        table
        .cut('foo', 'bar')
        .selectgt('bar', 1)
        .sort('foo')
        .convert('bar', float)
        .addfield('label', lambda rec: '%s-%d' % (rec['foo'], int(rec['bar'])))
    )

    expect = [
        ('foo', 'bar', 'label'),
        ('a',   3.0,   'a-3'),
        ('b',   2.0,   'b-2'),
        ('c',   2.0,   'c-2'),
    ]
    ieq(expect, result)


def test_aliases_registered():
    """Aliases like eq, ne, lol, todf should each be independently registered."""
    registry = get_registry()
    aliases = ['eq', 'ne', 'lt', 'le', 'gt', 'ge',
               'true', 'false', 'none', 'notnone',
               'lol', 'tot', 'lot', 'tol',
               'todf']
    for alias in aliases:
        assert alias in registry, (
            'alias %r is not registered in the fluent registry' % alias
        )
        # The alias should point to the same source module as its full name
        assert get_binding_source(alias) is not None


def test_fluent_empty_chain():
    """etl.empty() chain still works after registration changes."""
    actual = (
        etl
        .empty()
        .addcolumn('foo', ['x', 'y'])
        .addcolumn('bar', [10, 20])
    )
    expect = (('foo', 'bar'),
              ('x', 10),
              ('y', 20))
    ieq(expect, actual)
    ieq(expect, actual)  # verify can iterate twice
