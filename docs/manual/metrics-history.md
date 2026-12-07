# Connect VirtLens to Prometheus and check its history

VirtLens reads usage figures from Prometheus with each person's own token. This page says what a person needs, what the chart sets and why history is short.

![Connect VirtLens to Prometheus and check its history: a diagram of Metric queries, Prometheus, Storage claim, drawn inside VirtLens, OpenShift cluster.](images/metrics-history.drawio.svg)

[Download the diagram](images/metrics-history.drawio.svg) to open and edit it in draw.io.

Bold labels show where history comes from. Grey frames show the surrounding context.

1. VirtLens sends its own query templates.
2. Prometheus keeps the history.
3. A storage claim keeps it across restarts.

## Terms used in this page

- **Prometheus**: the monitoring service that stores usage figures over time. VirtLens asks it through the Thanos querier.
- **Thanos querier**: the address in `openshift-monitoring` that answers Prometheus queries. It has a cluster-wide port, 9091, and a one-namespace port, 9092.
- **Retention**: how far back Prometheus holds figures.
- **Sample**: one set of figures that VirtLens reads at one moment.
- **Persistent storage**: a volume that Prometheus writes its data to. Without it, Prometheus loses its data when its pod restarts.

## What a person needs

VirtLens asks Prometheus with the signed-in person's own token and never with a service account. The right the person holds decides the answer:

- A person who may `get` the `prometheuses/api` resource named `k8s` in `openshift-monitoring` is answered for the whole cluster, on port 9091. The role `cluster-monitoring-view` gives this right.
- Any other person is answered on port 9092 for the namespaces where that person has the `view` role. VirtLens asks about at most 50 namespaces for one person, and shows dashes for the rest.
- A person with neither right sees dashes in the metric columns and the reason.

Some figures are cluster-wide only, and a person on port 9092 does not get them: the node figures, the Ceph health figure, the OpenShift Virtualization health figure and the firing alerts. VirtLens reads the alerts from Alertmanager, with the person's own token, and does not count an alert that a silence or an inhibition holds back. A person who may not read Alertmanager, or when Alertmanager cannot be reached, sees no alert as firing and a notice that says why. The right to read Alertmanager is `get` on the `alertmanagers/api` resource named `main` in `openshift-monitoring`, which the role `monitoring-alertmanager-view` gives. The address is `--alertmanager-url`, or the `alertmanager-main` service or route.

A person who signed in with a client certificate gets no metrics, because Prometheus accepts only a bearer token. [Choose how people sign in to VirtLens on your cluster](sign-in-methods.md) says more.

## What the chart sets

In a pod, VirtLens asks `https://thanos-querier.openshift-monitoring.svc:9091` for the cluster and the same host on port 9092 for one namespace. The chart mounts the cluster's service CA (`openshift-service-ca.crt`) so that the pod can verify the querier's certificate. If your monitoring is at another address, set `prometheus.url` and `prometheus.tenancyUrl`. They pass the flags `--prometheus-url` and `--prometheus-tenancy-url`. Set only an address you trust, because VirtLens sends the signed-in person's own token to it. By default the chart passes only the cluster's service CA. If the certificate of your address is signed by a private certificate authority, put the CA certificates (PEM) in a ConfigMap in the same project and set `prometheus.caConfigMap` to its name, and `prometheus.caKey` to the key that holds them (default `ca.crt`). The chart mounts the ConfigMap read-only and passes it as `--prometheus-ca-file` in place of the service CA, so include the service CA in the bundle if you also use the in-cluster querier. VirtLens adds the bundle to the system's authorities and never skips the check of a certificate. The render fails if `prometheus.caConfigMap` is set without a key. With several clusters, each entry of the `clusters` value holds its own `prometheusUrl`, and the render fails if `prometheus.url` or `prometheus.caConfigMap` is set as well. A private certificate authority was tried only against a test server, not against a real monitoring stack.

VirtLens sends a token only over HTTPS, except to the computer's own loopback address, and does not follow redirects.

## How a sample is read

VirtLens reads one sample for each refresh, in the background and never while a person waits for a page. Until the first sample arrives, the metric columns show a dash and the reason "metrics loading". A slow Prometheus never delays the inventory. One read gives up after 30 seconds (`--metrics-timeout`).

The status of metrics is one of three words:

- **Connected**: Prometheus answered and the expected series are there.
- **No data**: Prometheus answered, but a series VirtLens needs is missing.
- **Unreachable**: VirtLens could not ask, or the token was refused.

A missing figure is a dash with a reason, never zero.

## Check how much history Prometheus holds

The right-sizing report needs usage over days, and a VM's availability needs up to 30 days. A Prometheus with a short history gives "not known" for both, with the number of days it holds. The dashboard, the right-sizing report and the VM page each say how many days Prometheus keeps and how many the figure needs.

VirtLens finds the history by a query for the oldest figure Prometheus holds, so a Prometheus that lost its data in a restart is seen too. A person on the one-namespace port cannot ask this cluster-wide query, and gets "not known" with that reason on the dashboard.

When the monitoring configuration has no storage claim for Prometheus, the finding PL005, "Prometheus has no persistent storage", fires. Check the days of history the Dashboard shows for Prometheus: right-sizing needs 7 days.

Finding PL005 fires only when VirtLens read the ConfigMap `cluster-monitoring-config` in `openshift-monitoring` and `prometheusK8s` has no `volumeClaimTemplate`. It also fires when the cluster answers that the ConfigMap does not exist, because OpenShift's defaults then apply and have no persistent storage. A person who may not read the ConfigMap gets a notice that says it is not known, never a statement that storage is missing. VirtLens keeps only that one fact from the ConfigMap.

Red Hat describes how to give Prometheus a volume in the monitoring stack documentation, in "Configuring core platform monitoring", the chapter "Storing and recording data" and the section "Configuring a persistent volume claim".

## Settings that change what is read

| Value | Flag | Default | What it does |
|---|---|---|---|
| `prometheus.metricsTimeout` | `--metrics-timeout` | `30s` | Gives up on one read of the metrics after this long. |
| `prometheus.metricsNamespaces` | `--metrics-namespaces` | `50` | The most namespaces one person's metrics read asks about. |
| `rightSizing.windowDays` | `--rightsize-window-days` | `7` | Reads usage over this many days, 1 to 90. |
| `rightSizing.minDataDays` | `--rightsize-min-days` | `7` | Makes a usage suggestion only for a VM with this many days of data. |
| `prometheus.usageTtl` | `--usage-ttl` | `30m` | How long one person's usage over days is shown before it is read again. |
| `prometheus.usageTimeout` | `--usage-timeout` | `2m` | Gives up on one read of usage over days after this long. |

The other right-sizing thresholds are `rightSizing.cpuPercent` (`20`), `rightSizing.memoryPercent` (`40`) and `rightSizing.stoppedDays` (`30`).

## Next steps

- [Find why VirtLens shows Not known or a dash in a cell](troubleshoot-not-known.md)
- [Fix a VirtLens problem by its symptom](troubleshooting.md), the entry "Why are the metric columns empty?"
