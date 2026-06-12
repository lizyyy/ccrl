from __future__ import absolute_import, print_function, division

"""
Central registry for petl's fluent API method bindings.

petl uses a monkey-patching pattern to enable the fluent (chained) API::

    Table.method_name = standalone_function

These bindings are scattered across ~30 source modules. This module
provides a central registry so maintainers can trace any chained method
back to its source module.

Usage at binding sites (e.g. ``petl/transform/basics.py``)::

    Table.cut = cut
    Table.cutout = cutout
    ...
    register_bindings(__name__, ['cut', 'cutout', ...])

Inspection::

    >>> from petl.util.fluent import get_registry, get_binding_source
    >>> get_binding_source('cut')
    'petl.transform.basics'
    >>> registry = get_registry()  # OrderedDict: method_name -> source_module

"""

from collections import OrderedDict

# Internal registry: method_name -> source_module_path
_REGISTRY = OrderedDict()


def register_bindings(source_module, method_names):
    """Record that the given methods were bound to Table from *source_module*.

    This is called at module import time (as a side effect) by each module
    that attaches functions to the :class:`Table` class.

    Parameters
    ----------
    source_module : str
        Fully qualified module path, typically passed as ``__name__``.
    method_names : list of str
        Names of the methods bound to ``Table`` in that module.

    """
    for name in method_names:
        _REGISTRY[name] = source_module


def get_registry():
    """Return a copy of the binding registry as an :class:`~collections.OrderedDict`.

    Keys are method names (e.g. ``'cut'``), values are source module paths
    (e.g. ``'petl.transform.basics'``).

    """
    return OrderedDict(_REGISTRY)


def get_binding_source(method_name):
    """Return the source module that registered *method_name*, or ``None``.

    Parameters
    ----------
    method_name : str
        The method name to look up in the registry.

    Returns
    -------
    str or None
        The fully qualified module path, or ``None`` if the method is not
        registered.

    """
    return _REGISTRY.get(method_name)


def verify_bindings(table_cls=None):
    """Check every registered method exists and is callable on Table.

    Returns
    -------
    list of tuple
        A list of ``(method_name, reason)`` tuples for any failures.
        An empty list means all bindings are intact.

    """
    if table_cls is None:
        from petl.util.base import Table
        table_cls = Table

    failures = []
    for name, source in _REGISTRY.items():
        attr = getattr(table_cls, name, _SENTINEL)
        if attr is _SENTINEL:
            failures.append(
                (name, 'missing from Table (registered by %s)' % source)
            )
        elif not callable(attr) and name not in _NON_CALLABLE_OK:
            failures.append(
                (name, 'not callable on Table (registered by %s)' % source)
            )
    return failures


_SENTINEL = object()
_NON_CALLABLE_OK = set()  # reserved for future property-style bindings
