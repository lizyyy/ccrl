.. _dcs_failsafe_mode:

DCS Failsafe Mode
=================

The problem
-----------

Patroni is heavily relying on Distributed Configuration Store (DCS) to solve the task of leader elections and detect network partitioning. That is, the node is allowed to run Postgres as the primary only if it can update the leader lock in DCS. In case the update of the leader lock fails, Postgres is immediately demoted and started as read-only. Depending on which DCS is used, the chances of hitting the "problem" differ. For example, with Etcd which is only used for Patroni, chances are close to zero, while with K8s API (backed by Etcd) it could be observed more frequently.


Reasons for the current implementation
---------------------------------------

The leader lock update failure could be caused by two main reasons:

1. Network partitioning
2. DCS being down

In general, it is impossible to distinguish between these two from a single node, and therefore Patroni assumes the worst case - network partitioning. In the case of a partitioned network, other nodes of the Patroni cluster may successfully grab the leader lock and promote Postgres to primary. In order to avoid a split-brain, the old primary is demoted before the leader lock expires.


How it works
------------

We introduce a new special option, the ``failsafe_mode``. It could be enabled only via global :ref:`dynamic configuration <dynamic_configuration>` stored in the DCS ``/config`` key. If the failsafe mode is enabled and the leader lock update in DCS failed due to reasons different from the version/value/index mismatch, Postgres may continue to run as a primary if it can access all known members of the cluster via Patroni REST API.


Enabling the failsafe mode
--------------------------

Before enabling ``failsafe_mode`` please make sure that the Patroni version on **all** members is up-to-date. Older members do not understand the ``/failsafe`` key and would not be able to participate in the failsafe protocol.

``failsafe_mode`` is a global option and can only be set via the :ref:`dynamic configuration <dynamic_configuration>` stored in the ``/config`` key in DCS. From there it is automatically propagated to every member of the cluster. There are two ways to enable it:

- Using the ``PATCH /config`` :ref:`REST API <rest_api>` endpoint:

.. code-block:: bash

    $ curl -s -XPATCH -d '{"failsafe_mode": true}' http://localhost:8008/config

- Using :ref:`patronictl edit-config -s failsafe_mode=true <patronictl_edit_config_parameters>`.

To disable it again, set ``failsafe_mode`` back to ``false`` (or ``null``) using the same methods.


Low-level implementation details
--------------------------------

- We introduce a new, permanent key in DCS, named ``/failsafe``.
- The ``/failsafe`` key contains all known members of the given Patroni cluster at a given time.
- The current leader maintains the ``/failsafe`` key.
- The member is allowed to participate in the leader race and become the new leader only if it is present in the ``/failsafe`` key.
- If the cluster consists of a single node the ``/failsafe`` key will contain a single member.
- In the case of DCS "outage" the existing primary connects to all members presented in the ``/failsafe`` key via the ``POST /failsafe`` REST API and may continue to run as the primary if all replicas acknowledge it.
- If one of the members doesn't respond, the primary is demoted.
- Replicas are using incoming ``POST /failsafe`` REST API requests as an indicator that the primary is still alive. This information is cached for ``ttl`` seconds.


Checking whether the failsafe mode is active
--------------------------------------------

There is a difference between the failsafe mode being *enabled* (present in the dynamic configuration) and being *active* (currently in effect, because DCS is not reachable and the primary decided to keep running). You can observe both states without looking at the Patroni logs.

Using the REST API
^^^^^^^^^^^^^^^^^^

When the failsafe mode is active, the ``GET /patroni`` response (and the response of the health-check endpoints, which share the same structure) contains a ``failsafe_mode_is_active`` field set to ``true``. The field is **only** present while the failsafe mode is active; when it is not active the field is omitted entirely:

.. code-block:: bash

    $ curl -s http://localhost:8008/patroni | jq .failsafe_mode_is_active
    true

See the :ref:`REST API <rest_api>` documentation for a full example of the ``/patroni`` output of an unlocked cluster running under failsafe mode.

Using metrics
^^^^^^^^^^^^^

The ``GET /metrics`` endpoint exposes three gauges in Prometheus format:

- ``patroni_failsafe_mode_enabled`` -- ``1`` if ``failsafe_mode`` is enabled in the dynamic configuration, ``0`` otherwise.
- ``patroni_failsafe_mode_is_active`` -- ``1`` if the failsafe mode is currently active on this node (the node is relying on the failsafe protocol because DCS is unreachable), ``0`` otherwise.
- ``patroni_failsafe_member`` -- ``1`` if this node is currently present in the ``/failsafe`` topology key (and is therefore allowed to participate in the leader race), ``0`` otherwise.

.. code-block:: bash

    $ curl -s http://localhost:8008/metrics | grep failsafe
    patroni_failsafe_mode_is_active{scope="batman",name="patroni1"} 0
    patroni_failsafe_mode_enabled{scope="batman",name="patroni1"} 0
    patroni_failsafe_member{scope="batman",name="patroni1"} 0

.. note::
    The "is active" status is reported per node. On the primary it reflects whether the primary itself is currently running under the failsafe protocol. On a replica it reflects whether the replica has recently (within ``ttl`` seconds) received a ``POST /failsafe`` request from the primary. As a result, during transitions a replica may briefly report a value different from the primary.


Why the primary must reach all known members
--------------------------------------------

When the leader lock update fails for a reason other than a version/value/index mismatch, a primary with the failsafe mode enabled keeps running **only** if it can reach *every* other member listed in the ``/failsafe`` key and all of them acknowledge it. The primary contacts each of them via ``POST /failsafe`` once per heartbeat loop (every ``loop_wait`` seconds). If even a single known member does not respond or does not agree, the primary demotes itself to read-only.

Why must the primary see ALL other members instead of relying on a quorum? The view of the quorum may differ between DCS and Patroni. While DCS nodes are expected to be evenly distributed across availability zones, there is no such rule for Patroni members, and there is no mechanism for introducing and enforcing one. If the majority of Patroni members (including the primary) ends up on the losing side of a partitioned network while a minority is on the winning side, the primary must be demoted. Checking *all* other members -- rather than a quorum -- is the only way to reliably detect this situation and avoid a split-brain.


Permanent replication slots
---------------------------

The failsafe protocol keeps the cluster available during a DCS outage, but it cannot fully maintain *permanent* replication slots while it is active, because the source of truth for slot positions normally lives in DCS.

- **Physical slots** that match Patroni member names keep being advanced during a DCS outage. The primary ships the last known slot positions to the replicas in the ``slots`` field of the ``POST /failsafe`` request, and each replica reports its received/replayed location back in the response. This feedback is used to advance the member slots on both sides, which prevents indefinite growth of ``pg_wal``.
- **Permanent logical slots** are *not* copied or synchronized to replica nodes while the failsafe mode is active. Their synchronization only resumes once connectivity to DCS is restored. Because of this, a replica's permanent logical slots may be missing or lag behind during a prolonged DCS outage.

See :ref:`dynamic configuration <dynamic_configuration>` for more details on how permanent replication slots are configured and normally synchronized.


F.A.Q.
------

- What if node/pod gets terminated while DCS is down?

  If DCS isn't accessible, the check "are ALL other cluster members accessible?" is executed every cycle of the heartbeat loop (every ``loop_wait`` seconds). If pod/node is terminated, the check will fail and Postgres will be demoted to a read-only and will not recover until DCS is restored.

- What if all members of the Patroni cluster are lost while DCS is down?

  Patroni could be configured to create the new replica from the backup even when the cluster doesn't have a leader. But, if the new member isn't present in the ``/failsafe`` key, it will not be able to grab the leader lock and promote.

- What will happen if the primary lost access to DCS while replicas didn't?

  The primary will execute the failsafe code and contact all known replicas. These replicas will use this information as an indicator that the primary is alive and will not start the leader race even if the leader lock in DCS has expired.
