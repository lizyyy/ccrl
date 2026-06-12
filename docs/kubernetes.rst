.. _kubernetes:

Using Patroni with Kubernetes
=============================

Patroni can use Kubernetes API objects to store cluster state and manage the leader key,
enabling Postgres HA in Kubernetes without a separate consistency store such as Etcd.
Patroni supports two types of Kubernetes objects as its distributed configuration store (DCS):
**Endpoints** and **ConfigMaps**. The choice is controlled by the
`kubernetes.use_endpoints` setting (or the ``PATRONI_KUBERNETES_USE_ENDPOINTS`` environment variable).

.. _kubernetes_dcs_comparison:

Choosing between Endpoints and ConfigMaps
-----------------------------------------

Both backends store the same logical data — leader key, cluster configuration, member
status — as annotations on Kubernetes objects. The difference lies in *which* object
holds that data and how traffic routing to the current leader is achieved.

.. list-table::
   :header-rows: 1
   :widths: 30 35 35

   * - Aspect
     - Endpoints (``use_endpoints: true``)
     - ConfigMaps (``use_endpoints: false``, default)
   * - DCS objects
     - ``Endpoints`` named ``{scope}`` (e.g. ``patronidemo``)
     - ``ConfigMap`` named ``{scope}-leader`` + separate ``Endpoints`` for routing
   * - Leader failover
     - Annotations **and** endpoint subsets are updated in a single API call,
       making the switch atomic.
     - Requires at least two API calls: one to update the leader ``ConfigMap``,
       another to update the ``Endpoints`` subsets.
   * - Service routing (leader)
     - The leader ``Endpoints`` object *is* the routing mechanism. A ``ClusterIP``
       Service with the same name and **no selector** picks up the subsets
       written by Patroni.
     - The leader Service must use a **label selector** (e.g. ``role: primary``)
       to target the current primary pod.
   * - Config object
     - A second ``Endpoints`` named ``{scope}-config`` is used for cluster-wide
       configuration. Patroni auto-creates a headless ``Service`` with the same
       name to protect it from garbage collection by the Kubernetes control plane.
     - A ``ConfigMap`` named ``{scope}-config``.
   * - RBAC scope
     - ``endpoints``: create, get, list, patch, update, watch, delete, deletecollection;
       ``services``: create, get (for the config headless service).
     - ``configmaps``: create, get, list, patch, update, watch, delete, deletecollection;
       ``endpoints``: get, patch, update (for the leader-routing Endpoints).
   * - Pod label reliance
     - Not required for leader routing (subsets are managed explicitly),
       but still used for replica service routing.
     - Required: the leader Service depends on Patroni keeping the pod's
       ``role`` label accurate.
   * - Platform constraints
     - Recommended on most Kubernetes distributions.
     - Required on platforms where modifying ``Endpoints`` directly is restricted,
       e.g. some **OpenShift** configurations.

**Recommendation**: use Endpoints mode unless your platform explicitly prevents it.
Atomic leader updates reduce the window during which traffic could be routed to a
demoted primary.

.. _kubernetes_endpoints_mode:

Endpoints mode in detail
^^^^^^^^^^^^^^^^^^^^^^^^

When ``use_endpoints`` is ``true``, Patroni manages two ``Endpoints`` objects per cluster:

1. **Leader Endpoints** (``{scope}``): carries leader-key annotations (``leader``,
   ``ttl``, ``renewTime``, ``acquireTime``, ``transitions``, ``optime``, etc.) and
   ``subsets`` that point to the current primary pod's IP and port. A **selector-less**
   ``ClusterIP`` Service with the same name turns these subsets into a stable virtual IP.

2. **Config Endpoints** (``{scope}-config``): stores cluster-wide configuration and
   initialization data in annotations. Because the Kubernetes control plane may
   garbage-collect ``Endpoints`` without a backing ``Service``, Patroni automatically
   creates a **headless Service** (``clusterIP: None``) with the same name.

Both objects are created and kept in sync by Patroni. The example manifest
``kubernetes/patroni_k8s.yaml`` pre-creates them explicitly:

.. code-block:: yaml

   ---
   apiVersion: v1
   kind: Endpoints
   metadata:
     name: patronidemo
     labels:
       application: patroni
       cluster-name: patronidemo
   subsets: []

   ---
   # Headless service to protect {scope}-config Endpoints from GC
   apiVersion: v1
   kind: Service
   metadata:
     name: patronidemo-config
     labels:
       application: patroni
       cluster-name: patronidemo
   spec:
     clusterIP: None

   ---
   # Selector-less service for leader routing
   apiVersion: v1
   kind: Service
   metadata:
     name: patronidemo
   spec:
     type: ClusterIP
     ports:
     - port: 5432
       targetPort: 5432

.. note::

   The leader Service **must not** have a ``selector`` — Patroni manages the
   ``Endpoints`` subsets directly. If a selector is set, the Kubernetes Endpoints
   controller will fight Patroni over the subsets.

.. _kubernetes_configmaps_mode:

ConfigMaps mode in detail
^^^^^^^^^^^^^^^^^^^^^^^^^

When ``use_endpoints`` is ``false`` (the default, for backward compatibility),
Patroni uses:

1. **Leader ConfigMap** (``{scope}-leader``): stores leader-key annotations.
2. **Config ConfigMap** (``{scope}-config``): stores cluster configuration.
3. **Leader Endpoints** (``{scope}``): still needed to route traffic. Patroni
   patches the subsets separately from the leader ConfigMap update.

Because leader annotation and routing subsets live on different objects,
a failover requires **at least two** API calls. Between those calls, the
Service may still route traffic to the old (now demoted) primary.

To direct traffic to the current leader, the leader Service must use a
**label selector** that matches the pod's ``role`` label, which Patroni
keeps in sync:

.. code-block:: yaml

   ---
   apiVersion: v1
   kind: Service
   metadata:
     name: patronidemo
   spec:
     type: ClusterIP
     selector:
       application: patroni
       cluster-name: patronidemo
       role: primary        # matches kubernetes.leader_label_value
     ports:
     - port: 5432
       targetPort: 5432

.. _kubernetes_config_relationships:

How configuration parameters relate to each other
-------------------------------------------------

The following diagram shows how the six key ``kubernetes.*`` parameters interact:

.. code-block:: text

   ┌─────────────────────────────────────────────────────────────────────┐
   │                    kubernetes.labels                                │
   │  ┌────────────────────────────────────────────────────────────────┐ │
   │  │ label_selector  ──►  Pod / Endpoints / ConfigMap discovery     │ │
   │  │ labels          ──►  metadata.labels on every object created   │ │
   │  └────────────────────────────────────────────────────────────────┘ │
   │                                                                     │
   │  ┌── use_endpoints ──────────────────────────────────────────────┐ │
   │  │                                                               │ │
   │  │  true  ──► DCS = Endpoints                                    │ │
   │  │            pod_ip ──► subsets.addresses.ip                    │ │
   │  │            ports  ──► subsets.ports (must match Service spec) │ │
   │  │                                                               │ │
   │  │  false ──► DCS = ConfigMaps                                   │ │
   │  │            pod_ip  (unused)                                   │ │
   │  │            ports   (unused)                                   │ │
   │  │            leader Service uses label selector instead          │ │
   │  └───────────────────────────────────────────────────────────────┘ │
   │                                                                     │
   │  ┌── bypass_api_service ──► resolve API server IPs from the      │ │
   │  │   'kubernetes' Endpoints in 'default' namespace and connect   │ │
   │  │   to them directly, bypassing the kubernetes Service LB.      │ │
   │  │   (ClusterRole required, see RBAC section below)              │ │
   │  └───────────────────────────────────────────────────────────────┘ │
   │                                                                     │
   │  ┌── retriable_http_codes ──► additional HTTP codes to retry on   │ │
   │  │   (default: 500, 503, 504; always retries on retry-after).    │ │
   │  │   Leader renewal also retries on 403.                         │ │
   │  └───────────────────────────────────────────────────────────────┘ │
   └─────────────────────────────────────────────────────────────────────┘

Parameter details
^^^^^^^^^^^^^^^^^

``use_endpoints`` (boolean, default: ``false``)
   Selects the DCS backend. See :ref:`kubernetes_dcs_comparison` above.
   Although ``false`` is the default for backward compatibility,
   Endpoints mode (``true``) is recommended for new deployments.

``pod_ip`` (string, optional — **required** when ``use_endpoints: true``)
   The IP address of the pod Patroni is running in. In Endpoints mode, this
   value is written into the leader ``Endpoints`` subsets so that the
   selector-less Service routes traffic to the correct pod. If omitted,
   Patroni falls back to ``pod.status.pod_ip`` from the Kubernetes API,
   but explicitly setting it via the Downward API is more reliable:

   .. code-block:: yaml

      - name: PATRONI_KUBERNETES_POD_IP
        valueFrom:
          fieldRef:
            fieldPath: status.podIP

   In ConfigMaps mode, this parameter is ignored because traffic routing
   is handled by the Service's label selector.

``ports`` (list of dicts, optional — **only** used when ``use_endpoints: true``)
   The port definitions written into the leader ``Endpoints`` subsets.
   **The port name must match the Service's port name**, or the Service
   will not route traffic correctly. For example, if the Service is:

   .. code-block:: yaml

      spec:
        ports:
        - name: postgresql
          port: 5432
          targetPort: 5432

   then you must configure:

   .. code-block:: yaml

      kubernetes:
        ports:
        - name: postgresql
          port: 5432

   If the Service port has no ``name``, the default ``[{port: 5432}]`` is
   sufficient. In ConfigMaps mode, this parameter is ignored.

``labels`` (dict, **required**)
   Labels used for two purposes:

   1. **Discovery** — Patroni uses these labels as a selector to find
      existing Pods, Endpoints, and ConfigMaps belonging to this cluster.
   2. **Ownership** — Patroni sets these labels on every object it creates
      (Endpoints, ConfigMaps, and the config headless Service).

   A ``scope_label`` (default: ``cluster-name``) is added automatically from
   the cluster ``scope``. Additional label-related settings: ``scope_label``,
   ``role_label``, ``leader_label_value``, ``follower_label_value``,
   ``standby_leader_label_value``, ``tmp_role_label``, ``bootstrap_labels``.

``bypass_api_service`` (boolean, default: ``false``)
   When ``true``, Patroni reads the ``kubernetes`` Endpoints object in the
   ``default`` namespace to discover individual API server pod IPs, then
   connects to them directly — bypassing the ``kubernetes`` Service and its
   load balancer. This can improve reliability in clusters where the Service
   load balancer introduces latency or single-point-of-failure concerns.

   On failover, Patroni rotates through the discovered API servers. If the
   RBAC rule granting access to the ``kubernetes`` Endpoints is missing,
   Patroni logs a warning and silently falls back to the Service.

   .. note::

      This setting is always ``false`` when running ``patronictl`` commands,
      regardless of configuration.

   Requires the following RBAC resources (a ``ClusterRole`` because the
   ``kubernetes`` Endpoints lives in the ``default`` namespace):

   .. code-block:: yaml

      ---
      apiVersion: rbac.authorization.k8s.io/v1
      kind: ClusterRole
      metadata:
        name: patroni-k8s-ep-access
      rules:
      - apiGroups: [""]
        resources: [endpoints]
        resourceNames: [kubernetes]
        verbs: [get]

``retriable_http_codes`` (list of ints, optional)
   Additional HTTP status codes on which Patroni should retry Kubernetes API
   requests. The built-in defaults are ``500``, ``503``, and ``504``. Patroni
   also retries any response carrying a ``retry-after`` header. During leader
   renewal, ``403`` is added to the retriable set automatically.

   Accepts a YAML list, a single integer, or a comma-separated string:

   .. code-block:: yaml

      kubernetes:
        retriable_http_codes:
        - 502
        - 504

   Or via environment variable:

   .. code-block:: yaml

      - name: PATRONI_RETRIABLE_HTTP_CODES
        value: "502,504"

.. _kubernetes_rbac:

RBAC requirements
-----------------

Patroni requires RBAC permissions to interact with Kubernetes objects.
The required rules depend on the DCS mode and optional features:

.. list-table::
   :header-rows: 1
   :widths: 25 40 35

   * - Feature
     - Resources and verbs
     - Notes
   * - **ConfigMaps mode** (default)
     - ``configmaps``: create, get, list, patch, update, watch, delete, deletecollection
     - For leader and config ConfigMaps.
   * -
     - ``endpoints``: get, patch, update
     - For the leader-routing Endpoints.
   * - **Endpoints mode** (``use_endpoints: true``)
     - ``endpoints``: create, get, list, patch, update, watch, delete, deletecollection
     - Replaces configmaps as the primary DCS object.
   * -
     - ``services``: create, get
     - To create the headless Service protecting ``{scope}-config`` Endpoints.
       Not needed if you pre-create this Service in your manifest.
   * - **Both modes**
     - ``pods``: get, list, patch, update, watch
     - For pod label updates and pod status reads.
   * - **``bypass_api_service: true``**
     - ``endpoints`` (``kubernetes`` in ``default`` namespace): get
     - Requires a **ClusterRole** + **ClusterRoleBinding** because the
       ``kubernetes`` Endpoints is in the ``default`` namespace.

The ``kubernetes/patroni_k8s.yaml`` example manifest includes RBAC rules covering
all of the above. Review the comments in that file to determine which rules you
can safely remove for your deployment.

Configuration
-------------

Patroni Kubernetes :ref:`settings <kubernetes_settings>` and :ref:`environment variables <kubernetes_environment>`
are described in the general chapters of the documentation.

.. _kubernetes_role_values:

Customize role label
^^^^^^^^^^^^^^^^^^^^

By default, Patroni will set corresponding labels on the pod it runs in based on node's role, such as ``role=primary``.
The key and value of label can be customized by `kubernetes.role_label`, `kubernetes.leader_label_value`, `kubernetes.follower_label_value` and `kubernetes.standby_leader_label_value`.

Note that if you migrate from default role labels to custom ones, you can reduce downtime by following migration steps:

1. Add a temporary label using original role value for the pod with `kubernetes.tmp_role_label` (like ``tmp_role``). Once pods are restarted they will get following labels set by Patroni:

  .. code:: YAML

    labels:
      cluster-name: foo
      role: primary
      tmp_role: primary

2. After all pods have been updated, modify the service selector to select the temporary label.

  .. code:: YAML

    selector:
      cluster-name: foo
      tmp_role: primary

3. Add your custom role label (e.g., set `kubernetes.leader_label_value=primary`). Once pods are restarted they will get following new labels set by Patroni:

  .. code:: YAML

    labels:
      cluster-name: foo
      role: primary
      tmp_role: primary

4. After all pods have been updated again, modify the service selector to use new role value.

  .. code:: YAML

    selector:
      cluster-name: foo
      role: primary

5. Finally, remove the temporary label from your configuration and update all pods.

  .. code:: YAML

    labels:
      cluster-name: foo
      role: primary

Examples
--------

- The `kubernetes <https://github.com/patroni/patroni/tree/master/kubernetes>`__ folder of the Patroni repository contains
  examples of the Docker image, and the Kubernetes manifest to test Patroni Kubernetes setup.
  Note that in the current state it will not be able to use PersistentVolumes because of permission issues.

  - ``patroni_k8s.yaml`` — a standard three-node Patroni cluster using Endpoints mode
    with ``bypass_api_service`` enabled. Demonstrates RBAC, StatefulSet, leader and
    replica Services, and the headless config Service.
  - ``citus_k8s.yaml`` — a Citus MPP cluster with a coordinator and two worker groups,
    each group managed as an independent Patroni cluster.

- You can find the full-featured Docker image that can use Persistent Volumes in the
  `Spilo Project <https://github.com/zalando/spilo>`_.

- There is also a `Helm chart <https://github.com/kubernetes/charts/tree/master/incubator/patroni>`_
  to deploy the Spilo image configured with Patroni running using Kubernetes.

- In order to run your database clusters at scale using Patroni and Spilo, take a look at the
  `postgres-operator <https://github.com/zalando/postgres-operator>`_ project. It implements the operator pattern
  to manage Spilo clusters.
