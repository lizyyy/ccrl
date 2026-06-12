.. _watchdog:

Watchdog
========

Split-brain is the failure mode where two or more PostgreSQL instances
accept writes as primary, silently corrupting data. Patroni's first
line of defense is to stop PostgreSQL when the leader key expires in the
DCS. This works in the common case but can fail when:

* Patroni crashes (OOM, bug, accidental ``kill -9``).
* PostgreSQL shutdown is too slow to complete before the leader key
  expires.
* The host is overloaded, the VM is paused by the hypervisor, or the
  scheduler starves the Patroni process.

A **watchdog** is a hardware or software timer that unconditionally
resets the system when keepalive pings stop arriving. Unlike Patroni's
own shutdown logic, a watchdog cannot be bypassed by a stuck process or
a frozen VM. It is the last-resort guarantee that a node that cannot
renew its leader key will not continue serving writes.

.. _watchdog-platform-support:

Platform support
----------------

Watchdog support is currently **Linux-only**. Patroni talks to the
kernel watchdog device through the ``/dev/watchdog`` character device
and the ``linux/watchdog.h`` ioctl interface. On non-Linux platforms
the watchdog subsystem is a no-op.

The device must support the following kernel capabilities (reported by
``WDIOC_GETSUPPORT``):

* **``WDIOF_SETTIMEOUT``** -- the driver accepts a configurable
  timeout via ``WDIOC_SETTIMEOUT``. Without this Patroni cannot match
  the watchdog timeout to the cluster TTL and will refuse to use the
  device.
* **``WDIOF_MAGICCLOSE``** -- the driver disables the watchdog when
  the device file is closed with the magic character ``V``. Without
  this the watchdog **cannot be disabled** once activated; a system
  reset is inevitable after Patroni loses the leader key. Patroni will
  log a warning and emit an extra keepalive to buy the operator a
  little time, but the reset cannot be avoided.

Most distributions ship the ``softdog`` kernel module which satisfies
both requirements. Hardware watchdog drivers (iTCO, IPMI, etc.) vary
in capability -- check ``WDIOC_GETSUPPORT`` output (e.g. via
``wdctl(8)``) before relying on them in production.

The valid timeout range is **1 -- 65535 seconds** (``uint16``). Values
outside this range are rejected.

.. _watchdog-configuration:

Configuration
-------------

The watchdog is configured under the top-level ``watchdog`` key in
``patroni.yml``. All sub-keys are optional.

.. code-block:: yaml

   watchdog:
     mode: automatic        # off | automatic | required
     safety_margin: 5       # seconds, or -1 for ttl // 2
     device: /dev/watchdog  # Linux watchdog device path

The top-level cluster parameters ``ttl``, ``loop_wait``, and
``retry_timeout`` (set under ``bootstrap.dcs``) are **not** watchdog
settings, but they directly control whether the watchdog can operate
safely. They are validated independently:

==================  =========  ====================================
Parameter           Minimum    Notes
==================  =========  ====================================
``ttl``             20         Leader key TTL in seconds.
``loop_wait``       1          Seconds between HA loop iterations.
``retry_timeout``   3          DCS and PostgreSQL operation timeout.
==================  =========  ====================================

.. _watchdog-mode:

``mode``
^^^^^^^^

Controls how Patroni reacts to watchdog availability. Accepted values
(normalized case-insensitively):

``off`` (aliases: ``disable``, ``disabled``, ``False``)
    Do not attempt to open or use any watchdog device. This is the
    safe choice for environments where watchdog support is unavailable
    or undesirable.

``automatic`` (aliases: ``auto``)
    **Default.** Use a watchdog if one is available and can be
    configured with a safe timeout. If activation fails or the timeout
    cannot be set safely, Patroni logs a warning and continues
    **without** a watchdog. The node still participates in leader
    elections.

``required`` (aliases: ``require``)
    A watchdog **must** be available and safely configurable. See
    :ref:`watchdog-required-failures` for the exact failure behaviors.

.. _watchdog-safety-margin:

``safety_margin``
^^^^^^^^^^^^^^^^^

The number of seconds Patroni reserves between the watchdog timeout
and the leader key TTL. The watchdog timeout is computed as:

.. code-block:: text

   watchdog_timeout = ttl - safety_margin

When ``safety_margin`` is set to ``-1``, the timeout becomes
``ttl // 2`` -- the strongest possible guarantee at the cost of a much
shorter fuse.

Immediately after confirming a leader key renewal Patroni sends a
keepalive ping. If the Patroni process is suspended at exactly the
wrong moment, the keepalive may be delayed by up to ``safety_margin``
seconds without triggering the watchdog. During that window the
watchdog cannot guarantee a reset before leader key expiration.

To eliminate this window entirely, set ``safety_margin: -1`` and
compensate with a larger ``ttl`` or smaller ``loop_wait`` and
``retry_timeout``.

.. _watchdog-timing:

Timing constraints
------------------

For the watchdog to provide a useful safety guarantee the following
inequality **must** hold:

.. code-block:: text

   timing_slack = watchdog_timeout - loop_wait >= 0

If ``timing_slack`` is negative, Patroni logs a warning and disables
the watchdog -- the HA loop cannot complete a full iteration before
the watchdog would fire, making the watchdog actively dangerous.

The time available for Patroni to shut down PostgreSQL cleanly when
the DCS is unreachable is:

.. code-block:: text

   shutdown_budget = ttl - safety_margin - loop_wait - retry_timeout

With the defaults (``ttl=30``, ``safety_margin=5``, ``loop_wait=10``,
``retry_timeout=10``) this leaves **5 seconds**. If that is not enough
for your workload, increase ``ttl`` or reduce ``loop_wait`` /
``retry_timeout``.

.. _watchdog-required-failures:

``required`` mode failure behavior
-----------------------------------

When ``mode: required`` is set, Patroni enforces the watchdog contract
at every stage of the lifecycle:

Startup (platform unsupported)
    If the platform does not support watchdogs at all (non-Linux, or
    no driver available), Patroni logs an error and calls
    ``sys.exit(1)``. The process refuses to start.

Activation failure
    If the watchdog device cannot be opened, or the timeout cannot be
    set, Patroni logs an error and the ``activate()`` call returns
    ``False``. The node **refuses to be promoted** to primary. It
    remains a replica and continues to participate in elections, but
    will never accept writes.

Unsafe timeout
    If the device reports a timeout that is longer than the configured
    ``watchdog_timeout`` (or the driver does not support
    ``SETTIMEOUT``), activation fails with the same promotion-refusal
    behavior.

Negative timing slack
    If ``ttl < 2 * loop_wait``, the watchdog cannot fire safely
    between HA loop iterations. Patroni replaces the device with a
    null implementation and, in ``required`` mode, refuses promotion.

Loss of watchdog at runtime
    If the watchdog device stops responding (e.g. device file
    disappears), keepalive calls will raise ``WatchdogError``. In
    ``required`` mode, ``is_healthy`` returns ``False``, causing the
    node to step down from leadership.

.. _watchdog-runtime:

Runtime behavior
----------------

* The watchdog is activated **before** PostgreSQL is promoted to
  primary.
* The watchdog is disabled **after** PostgreSQL is demoted (e.g.
  manual failover, ``reinit``).
* The watchdog is disabled while Patroni is in **paused** state.
* Keepalive pings are sent once per ``loop_wait`` interval, immediately
  after a successful leader key renewal.
* Configuration changes (``safety_margin``, ``device``, ``mode``) are
  applied on the next keepalive cycle, not immediately. Turning the
  watchdog off (``mode: off``) is the exception -- it takes effect at
  once.

.. _watchdog-linux-setup:

Linux software watchdog setup
-----------------------------

The kernel's ``softdog`` module is the simplest production-ready
option. As root:

.. code-block:: bash

   # Load the module
   modprobe softdog

   # Grant the Patroni user write access to the device
   chown postgres /dev/watchdog

To verify the device is operational and check its capabilities:

.. code-block:: bash

   wdctl /dev/watchdog

Look for ``SETTIMEOUT`` and ``MAGICCLOSE`` in the flags column.

.. tip::

   For testing, load the module with ``soft_noboot=1`` to prevent
   actual reboots. The watchdog will log to the kernel ring buffer
   (``dmesg``) instead:

   .. code-block:: bash

      modprobe softdog soft_noboot=1

.. _watchdog-example:

Configuration examples
----------------------

Conservative (recommended starting point)
^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^

.. code-block:: yaml

   bootstrap:
     dcs:
       ttl: 30
       loop_wait: 10
       retry_timeout: 10

   watchdog:
     mode: automatic
     safety_margin: 5
     device: /dev/watchdog

* ``watchdog_timeout`` = 30 - 5 = **25 s**
* ``timing_slack`` = 25 - 10 = **15 s**
* ``shutdown_budget`` = 30 - 5 - 10 - 10 = **5 s**

Maximum safety (no timing window)
^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^

.. code-block:: yaml

   bootstrap:
     dcs:
       ttl: 60
       loop_wait: 10
       retry_timeout: 10

   watchdog:
     mode: required
     safety_margin: -1
     device: /dev/watchdog

* ``watchdog_timeout`` = 60 // 2 = **30 s**
* ``timing_slack`` = 30 - 10 = **20 s**
* ``shutdown_budget`` = 60 - 30 - 10 - 10 = **10 s**
* No keepalive-delay window: the watchdog is guaranteed to fire
  before the leader key expires regardless of process scheduling.

Minimal watchdog (non-critical environments)
^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^

.. code-block:: yaml

   bootstrap:
     dcs:
       ttl: 30
       loop_wait: 5
       retry_timeout: 5

   watchdog:
     mode: automatic
     safety_margin: 5
     device: /dev/watchdog

* ``watchdog_timeout`` = 30 - 5 = **25 s**
* ``timing_slack`` = 25 - 5 = **20 s**
* ``shutdown_budget`` = 30 - 5 - 5 - 5 = **15 s**

Watchdog disabled
^^^^^^^^^^^^^^^^^

.. code-block:: yaml

   watchdog:
     mode: off

Patroni relies solely on its own shutdown logic. Suitable for
development or environments where system resets are unacceptable.

.. _watchdog-troubleshooting:

Troubleshooting
---------------

.. rubric:: Common log messages and what to do

.. _watchdog-ts-platform:

*"Configuration requires a watchdog, but watchdog is not supported on this platform."*

Non-Linux host, or ``/dev/watchdog`` does not exist. Load ``softdog``
or check hardware watchdog driver status.

.. _watchdog-ts-open:

*"Could not activate ...: Can't open watchdog device"*

Patroni cannot open the device file. Check file permissions and
whether another process (e.g. ``watchdogd``) holds it open. Only one
process may hold ``/dev/watchdog`` at a time.

.. _watchdog-ts-timing-slack:

*"Watchdog not supported because leader TTL <n> is less than 2x loop_wait <m>"*

``timing_slack`` is negative. Increase ``ttl`` or decrease
``loop_wait``.

.. _watchdog-ts-unsafe-timeout:

*"Watchdog timeout <n> seconds does not ensure safe termination within <m> seconds"*

The device's actual timeout (reported by ``WDIOC_GETTIMEOUT``) is
longer than Patroni's computed ``watchdog_timeout``. The driver may
round up or cap the value. Check ``wdctl`` output and adjust
``safety_margin`` accordingly.

.. _watchdog-ts-no-disable:

*"Watchdog implementation can't be disabled"*

The device does not support ``MAGICCLOSE``. Once activated, a system
reset is inevitable if Patroni stops sending keepalives. Plan
maintenance windows accordingly.
