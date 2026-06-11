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

The ``[rpcinterface:supervisor]`` section **must** remain in the
configuration for the standard setup of supervisor to work properly.
See :ref:`rpcinterface_supervisor_required` below for a detailed
explanation.

If you wish to add additional XML-RPC interface namespaces to
a configuration of supervisor, you may add additional
``[rpcinterface:foo]`` sections, where ``foo`` represents the
namespace of the interface (from the web root).

.. _rpcinterface_supervisor_required:

Why ``[rpcinterface:supervisor]`` Must Not Be Removed
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~

The ``[rpcinterface:supervisor]`` section registers the built-in
``supervisor.*`` XML-RPC namespace.  Both **supervisorctl** and the
**web interface** depend on this namespace to perform every management
operation — starting and stopping processes, reading logs, querying
process state, reloading configuration, and so on.

If you remove this section, ``supervisord`` will start but
``supervisorctl`` and the web UI will fail because none of the
``supervisor.*`` RPC methods (``getState``, ``startProcess``,
``stopProcess``, etc.) will be registered.  The ``system.*``
namespace (``listMethods``, ``methodHelp``, ``multicall``) is added
automatically and does not require configuration, but it alone is not
sufficient for normal operation.

You may add as many extra ``[rpcinterface:x]`` sections as you like;
just never delete the ``[rpcinterface:supervisor]`` one.

.. _rpcinterface_factory_syntax:

The Factory Entry-Point Syntax
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~

The ``supervisor.rpcinterface_factory`` value uses an **entry-point
object reference** of the form:

.. code-block:: text

   dotted.module.name:callable_name

The part before the colon is a dotted Python module path; the part
after the colon is the name of a callable attribute inside that
module.  For example, ``my.package.rpc:make_rpcinterface`` tells
Supervisor to do the equivalent of:

.. code-block:: python

   from my.package.rpc import make_rpcinterface

Internally, Supervisor resolves this string via
``importlib.metadata.EntryPoint`` (or ``pkg_resources.EntryPoint``
on older installations).  If the module cannot be imported or the
attribute does not exist, Supervisor will refuse to start and report
an error such as::

   ValueError: my.package.rpc:make_rpcinterface cannot be resolved
   within [rpcinterface:foo]: No module named 'my.package.rpc'

.. _rpcinterface_factory_signature:

Factory Callable Signature
~~~~~~~~~~~~~~~~~~~~~~~~~~

The factory callable must accept a single positional argument
``supervisord`` (the running ``Supervisor`` daemon instance) and
zero or more keyword arguments for configuration:

.. code-block:: python

   def my_factory(supervisord, **config):
       ...

When Supervisor starts, it calls each registered factory like this
(see ``supervisor/http.py``):

.. code-block:: python

   inst = factory(supervisord, **extras)

where ``extras`` is a dict of all key/value pairs from the
``[rpcinterface:x]`` section **except** the
``supervisor.rpcinterface_factory`` key itself.

.. _rpcinterface_config_passing:

How Configuration Values Are Passed
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~

Every key/value pair in the ``[rpcinterface:x]`` section — other
than the mandatory ``supervisor.rpcinterface_factory`` — is collected
into a Python ``dict`` and unpacked as keyword arguments to the
factory callable.

**All values are strings.**  The config parser does not perform any
type conversion.  Your factory is responsible for converting them to
the types you need:

.. code-block:: python

   def make_my_rpcinterface(supervisord, **config):
       retries = int(config.get('retries', '0'))
       timeout = float(config.get('timeout', '30.0'))
       debug = config.get('debug', 'false').lower() == 'true'
       return MyRPCInterface(supervisord, retries, timeout, debug)

Configuration values support ``%(key)s``-style variable expansion,
the same mechanism used by other Supervisor configuration sections:

.. code-block:: ini

   [rpcinterface:foo]
   supervisor.rpcinterface_factory = my.package:make_foo
   log_dir = %(here)s/logs

If ``supervisor.rpcinterface_factory`` itself is missing from a
section, Supervisor will refuse to start::

   ValueError: section [rpcinterface:foo] does not specify a
   supervisor.rpcinterface_factory

.. _rpcinterface_writing_plugin:

Writing an RPC Interface Plugin
-------------------------------

An RPC interface object is a plain Python instance whose **public
methods** become XML-RPC methods under the namespace chosen in the
``[rpcinterface:x]`` header.

Method Visibility Rules
~~~~~~~~~~~~~~~~~~~~~~~

Supervisor uses the following rules to decide which methods are
exposed via XML-RPC (see ``supervisor/xmlrpc.py``,
``traverse()`` and ``SystemNamespaceRPCInterface._listMethods()``):

- Methods whose name starts with an underscore (``_``) are **never**
  exposed.  Use underscore-prefixed names for internal helpers.
- Only bound methods (``types.MethodType``) are dispatched.  Plain
  attributes or class-level functions are ignored.
- RPC calls are resolved as ``namespace.method`` — exactly **two**
  dot-separated components.  Deeper traversals like
  ``namespace.sub.method`` are rejected for security reasons
  (CVE-2017-11610).

Docstrings on public methods are surfaced through the standard
``system.methodHelp()`` introspection API.  The built-in
``SupervisorNamespaceRPCInterface`` uses a lightweight annotation
convention in its docstrings (``@param``, ``@return``) to document
parameter and return types.

Complete Plugin Example
~~~~~~~~~~~~~~~~~~~~~~~

Below is a full, minimal RPC interface plugin.

**Step 1:** Write the interface class and factory.  Create a file
``my/package/rpc.py``:

.. code-block:: python

   from supervisor.xmlrpc import Faults, RPCError

   class AnotherRPCInterface:
       """An example XML-RPC interface."""

       def __init__(self, supervisord, retries, timeout):
           self.supervisord = supervisord
           self.retries = retries
           self.timeout = timeout

       def hello(self):
           """Say hello.

           @return string result  A greeting string.
           """
           return 'Hello from another interface!'

       def getConfig(self):
           """Return the interface configuration.

           @return struct result  A struct with config values.
           """
           return {
               'retries': self.retries,
               'timeout': self.timeout,
           }

       def _private_helper(self):
           # Not exposed via XML-RPC (starts with underscore)
           pass


   def make_another_rpcinterface(supervisord, **config):
       retries = int(config.get('retries', '0'))
       timeout = float(config.get('timeout', '30.0'))
       return AnotherRPCInterface(supervisord, retries, timeout)

**Step 2:** Configure it in ``supervisord.conf``.  The section name
after ``rpcinterface:`` becomes the XML-RPC namespace:

.. code-block:: ini

   ; The default interface — do NOT remove this.
   [rpcinterface:supervisor]
   supervisor.rpcinterface_factory = supervisor.rpcinterface:make_main_rpcinterface

   ; Your custom interface — exposed as "another.*"
   [rpcinterface:another]
   supervisor.rpcinterface_factory = my.package.rpc:make_another_rpcinterface
   retries = 3
   timeout = 10.5

**Step 3:** Call the new methods.  After restarting ``supervisord``,
the new namespace is available:

.. code-block:: python

   import xmlrpc.client
   s = xmlrpc.client.ServerProxy('http://localhost:9001/RPC2')

   s.another.hello()          # 'Hello from another interface!'
   s.another.getConfig()      # {'retries': 3, 'timeout': 10.5}
   s.system.listMethods()     # includes 'another.hello', 'another.getConfig'

The ``system`` Namespace
~~~~~~~~~~~~~~~~~~~~~~~~

The ``system`` namespace (providing ``listMethods``,
``methodHelp``, ``methodSignature``, and ``multicall``) is
registered **automatically** by Supervisor after all configured
interfaces are loaded.  You do not need to (and should not) add a
``[rpcinterface:system]`` section.  ``system.listMethods()`` will
introspect all registered namespaces — including your custom ones —
and return a complete method list.

Error Handling in Factories
~~~~~~~~~~~~~~~~~~~~~~~~~~~

If your factory raises an exception, Supervisor will log the full
traceback and refuse to start, reporting::

   ValueError: Could not make <name> rpc interface

This makes it safe to validate configuration eagerly in your factory
and raise clear errors for bad values.
