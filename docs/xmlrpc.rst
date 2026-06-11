Extending Supervisor's XML-RPC API
==================================

Supervisor can be extended with new XML-RPC APIs.  Several third-party
plugins already exist that can be wired into your Supervisor
configuration.  You may additionally write your own.  Extensible
XML-RPC interfaces is an advanced feature, introduced in version 3.0.
You needn't understand it unless you wish to use an existing
third-party RPC interface plugin or if you wish to write your own RPC
interface plugin.

.. _rpcinterface_factories:

Configuring XML-RPC Interface Factories
---------------------------------------

An additional RPC interface is configured into a supervisor
installation by adding a ``[rpcinterface:x]`` section in the
Supervisor configuration file.

In the sample config file, there is a section which is named
``[rpcinterface:supervisor]``.  By default it looks like this:

.. code-block:: ini

   [rpcinterface:supervisor]
   supervisor.rpcinterface_factory = supervisor.rpcinterface:make_main_rpcinterface

.. _rpcinterface_supervisor_required:

Why ``[rpcinterface:supervisor]`` Must Remain
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~

This section *must* remain in the configuration for the standard setup
of supervisor to work properly.  The ``supervisorctl`` command-line
client depends on the ``supervisor`` XML-RPC namespace: on startup it
calls ``supervisor.getVersion()`` (see :file:`supervisorctl.py`
``upcheck()``).  If the ``[rpcinterface:supervisor]`` section is
removed or commented out, the ``supervisor`` namespace is never
registered, and ``supervisorctl`` will fail with:

    *Sorry, supervisord responded but did not recognize the supervisor
    namespace commands that supervisorctl uses to control it.  Please
    check that the [rpcinterface:supervisor] section is enabled in the
    configuration file (see sample.conf).*

Third-party plugins should never replace or remove this section.  Add
your own ``[rpcinterface:foo]`` sections alongside it.

.. _rpcinterface_factory_writing:

Writing a Factory Callable
~~~~~~~~~~~~~~~~~~~~~~~~~~

A factory is a Python callable that creates and returns an RPC
interface object.  It is invoked once per configured HTTP server
during ``supervisord`` startup.

**Signature**

.. code-block:: python

   def my_factory(supervisord, **config):
       ...
       return my_rpc_interface_instance

- ``supervisord`` (positional) -- the running
  ``supervisor.supervisord.Supervisor`` instance.  It exposes the
  process table, logger, options, and other internals that your
  interface may need to inspect or control.
- ``**config`` (keyword) -- every extra key/value pair defined in the
  ``[rpcinterface:x]`` config section (see
  :ref:`rpcinterface_config_kwargs` below).  If the section contains
  no extra keys, this dict is empty.

**Return value**

The factory must return an object whose public methods become the
XML-RPC methods of the namespace.  Methods whose names start with an
underscore are not exposed (see :ref:`rpcinterface_dispatch`).

**Example factory and interface class**

.. code-block:: python

   # my/package/__init__.py

   class AnotherRPCInterface:
       def __init__(self, supervisord, retries):
           self.supervisord = supervisord
           self.retries = retries

       def getGreeting(self):
           return 'hello from another namespace (retries=%d)' % self.retries

       def listProcessNames(self):
           return [p.config.name for p in self.supervisord.process_groups.values()]

   def make_another_rpcinterface(supervisord, **config):
       retries = int(config.get('retries', 0))
       return AnotherRPCInterface(supervisord, retries)

.. _rpcinterface_config_kwargs:

How Configuration Options Become Keyword Arguments
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~

When ``supervisord`` reads the configuration file it calls
``Options.get_plugins()`` (``supervisor/options.py``) for every
``[rpcinterface:*]`` section.  For each section the parser:

1. Extracts the namespace name from the part after the colon
   (``[rpcinterface:another]`` yields ``'another'``).
2. Resolves the ``supervisor.rpcinterface_factory`` value to a Python
   callable via the entry-point dotted-name syntax
   (``package.module:callable_name``).
3. Collects every *other* key/value pair in the section into an
   ``extras`` dict (all values are strings).
4. Stores the tuple ``(name, factory, extras)`` for later use.

When HTTP servers are opened (``make_http_servers()`` in
``supervisor/http.py``) each factory is called as:

.. code-block:: python

   inst = factory(supervisord, **extras)

So any key you add to the section -- other than the mandatory
``supervisor.rpcinterface_factory`` -- becomes a keyword argument to
your factory.

**Config example**

.. code-block:: ini

   [rpcinterface:another]
   supervisor.rpcinterface_factory = my.package:make_another_rpcinterface
   retries = 1
   greeting = hello

With this section the factory is called as:

.. code-block:: python

   make_another_rpcinterface(supervisord, retries='1', greeting='hello')

Note that all values arrive as **strings**.  Cast them inside your
factory as shown in the example above (``int(config.get('retries', 0))``).

Variable expansion (``%(ENV_VAR)s`` and ``%(here)s``) is supported in
both the factory spec and the extra values; see the
``test_rpcinterfaces_from_parser_factory_expansions`` test in
``supervisor/tests/test_options.py``.

.. _rpcinterface_dispatch:

Method Dispatch and Security
~~~~~~~~~~~~~~~~~~~~~~~~~~~~

Incoming XML-RPC requests arrive at ``/RPC2`` and are routed by the
``traverse()`` function in ``supervisor/xmlrpc.py``.

- Method names must be exactly ``namespace.method`` (two dotted
  parts).  Deeper traversal (``a.b.c``) is rejected.  This restriction
  was added in response to **CVE-2017-11610** to prevent arbitrary
  object traversal.
- The method name must not start with an underscore (``_private``
  methods are hidden).
- Only bound methods (``types.MethodType``) of the RPC interface
  object are callable; plain attributes and descriptors are rejected.

For a section named ``[rpcinterface:another]``, a client calls
``another.getGreeting()`` and it is dispatched to
``AnotherRPCInterface.getGreeting()``.

A ``system`` namespace providing ``system.listMethods()``,
``system.methodHelp()``, ``system.methodSignature()``, and
``system.multicall()`` is automatically appended and introspects all
registered namespaces, including yours.

.. _rpcinterface_entry_point:

Entry Point Object Reference Format
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~

The value of ``supervisor.rpcinterface_factory`` is a dotted name of
the form ``package.module:callable_name``.  It is resolved by
``supervisor.compat.import_spec()`` which delegates to
``importlib.metadata.EntryPoint.load()`` (or ``pkg_resources`` on
older Python).

Valid examples:

.. code-block:: text

   my.package:make_another_rpcinterface
   supervisor.rpcinterface:make_main_rpcinterface
   supervisor_twiddler.rpcinterface:make_twiddler_rpcinterface

The callable must be importable from the Python environment in which
``supervisord`` runs.

.. _rpcinterface_error_handling:

Error Handling
~~~~~~~~~~~~~~

If a factory raises any exception during instantiation, the traceback
is logged as a warning and ``supervisord`` raises a ``ValueError``
that prevents the HTTP server from starting:

.. code-block:: text

   ValueError: Could not make <name> rpc interface

Validate all configuration inside your factory and raise early with a
clear message rather than silently falling back to defaults.

Complete Plugin Example
~~~~~~~~~~~~~~~~~~~~~~~

Below is a minimal but complete plugin.  It demonstrates the factory,
the interface class, config-driven behaviour, and the config section.

**Python package** (``my_plugin/__init__.py``):

.. code-block:: python

   class GreetingRPCInterface:
       """Methods exposed under the 'greeting' namespace."""

       def __init__(self, supervisord, message='hi'):
           self.supervisord = supervisord
           self.message = message

       def sayHello(self):
           """Return the configured greeting."""
           return self.message

       def getProcessCount(self):
           """Return the number of processes supervisord is managing."""
           return len(self.supervisord.process_groups)

   def make_greeting_rpcinterface(supervisord, **config):
       message = config.get('message', 'hi')
       return GreetingRPCInterface(supervisord, message=message)

**Config section** (added to ``supervisord.conf`` alongside the
default ``[rpcinterface:supervisor]``):

.. code-block:: ini

   [rpcinterface:greeting]
   supervisor.rpcinterface_factory = my_plugin:make_greeting_rpcinterface
   message = Hello from plugin!

After restarting ``supervisord``, a client can call:

.. code-block:: python

   import xmlrpclib
   server = xmlrpclib.Server('http://localhost:9001/RPC2')
   print(server.greeting.sayHello())        # 'Hello from plugin!'
   print(server.greeting.getProcessCount()) # e.g. 3
   print(server.system.listMethods())       # includes 'greeting.sayHello', etc.
