# Use the object graph and the audit log in VirtLens

Two optional sources add detail to VirtLens: a VM's object graph and the audit log. Each needs something your cluster provides. This page says what to check.

![Use the object graph and the audit log: a diagram of Object graph, Log store, Dependency view, Audit log, drawn inside OpenShift cluster, VirtLens.](images/optional-sources.drawio.svg)

[Download the diagram](images/optional-sources.drawio.svg) to open and edit it in draw.io.

Bold labels show the two optional sources. Grey frames show the surrounding context.

1. The object graph feeds the dependency view.
2. The log store feeds the audit log.

## Terms used in this page

- **Object graph**: a tree that KubeVirt builds for one VM. It lists the objects the VM depends on, such as its disks, claims, secrets, instance type and networks.
- **Feature gate**: a switch in KubeVirt that turns an experimental feature on. The object graph's gate is named `ObjectGraph`.
- **Audit log**: the record that the API server keeps of requests. It says who made a request, when and with which tool.
- **LokiStack**: the log store of OpenShift Logging. VirtLens reads the audit log from its gateway.

## The object graph

The VM dependency view draws the dependencies that VirtLens works out from the inventory. When the cluster serves the VM's object graph, VirtLens draws the dependencies from it instead.

KubeVirt serves the graph only when its `ObjectGraph` feature gate is on. The gate is alpha. A cluster with the gate off answers a request for the graph with an error that says the feature gate is not enabled, and VirtLens keeps the view it built from the inventory. A person needs the `get` right on `virtualmachines/objectgraph` in the group `subresources.kubevirt.io`.

To turn the gate on, add `ObjectGraph` to the list `spec.configuration.developerConfiguration.featureGates` of the KubeVirt resource. The name is case sensitive. KubeVirt describes this in [Activating feature gates](https://kubevirt.io/user-guide/cluster_admin/activating_feature_gates/). On OpenShift Virtualization the HyperConverged resource manages the KubeVirt resource, so find out what it accepts first: run `oc explain hyperconverged.spec.featureGates` and read the fields it lists.

To check that the graph is used, open a VM's dependency view. When the cluster's graph was read, the notice that says the graph was not read is absent. When the gate is still off, the notice says that the cluster's object graph is switched off.

## The audit log

The audit log tells VirtLens who started or stopped a VM. VirtLens reads it from the gateway of a LokiStack, the log store of OpenShift Logging, with the signed-in person's own token.

1. Forward the cluster's audit log to the LokiStack with a log forwarder that has an audit input.
2. Give VirtLens the gateway's address: set `loki.url` in the chart, or start `virtlens serve` with `--loki-url`. Without it VirtLens uses `https://logging-loki-gateway-http.openshift-logging.svc:8080`, which assumes a LokiStack named `logging-loki` in `openshift-logging`. Use an address you trust, because VirtLens sends the person's token to it. When a private authority signed the gateway's certificate, set `loki.caConfigMap`, or pass `--loki-ca-file`.
3. Give each person who needs the names a role that may read the audit tenant, such as `cluster-logging-audit-view`.

VirtLens asks the gateway for the audit tenant at `/api/logs/v1/audit/loki/api/v1/query_range` and reads lines in the flat form, not the OpenTelemetry form. To check the setup, open a VM's page, start or stop that VM with `virtctl`, and look at the Activity section: a row names the person, the tool and an audit ID. If the section shows no lines, check these four things on your cluster:

- the path of the audit tenant on the gateway,
- the form in which the cluster stores audit lines,
- the gateway's address,
- whether a person with only the audit role may query the tenant.

A tenant that limits the query range to less than 30 days answers with an error, and VirtLens shows that as "did not answer". [Find why VirtLens shows Not known or a dash in a cell](troubleshoot-not-known.md) lists each reason the section can give.

## Next steps

- [Find why VirtLens shows Not known or a dash in a cell](troubleshoot-not-known.md)
- [Connect VirtLens to Prometheus and check its history](metrics-history.md)
