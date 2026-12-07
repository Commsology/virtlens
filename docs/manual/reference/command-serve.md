# Use the virtlens serve command: flags and defaults

This page lists the 63 flags of the virtlens serve command, the type of value each takes, its default, and what the flag does.

![Use a virtlens command and its flags: a diagram of You, virtlens command, Flags and defaults, API server, Output or served page, drawn inside Your terminal, VirtLens, OpenShift cluster.](images/reference-command-line.drawio.svg)

[Download the diagram](images/reference-command-line.drawio.svg) to open and edit it in draw.io.

Bold labels show what a command page describes. Grey frames show the surrounding context.

1. You run a virtlens command.
2. Flags change what it does.
3. A flag you do not give has its default.

This page is made from VirtLens's own registries, so it always matches the version that you run.

## Terms used in this page

- **Command**: a word that follows `virtlens` and picks what the program does.
- **Flag**: an option of the command, written `--name value`, or `--name` for a flag that is on or off.
- **Default**: the value a flag has when you do not give it.

## Flags: --alertmanager-url to --fixture

A flag of `virtlens serve` is written with two dashes, `--name value`, or `--name` for a flag that is on or off; one dash works too. A flag you do not give has the default shown.

| Flag | Value | Default | What it does |
| --- | --- | --- | --- |
| `--alertmanager-url` | string | none | Alertmanager's address (port 9094), from which firing alerts are read so that silenced alerts are not shown as firing; default: the in-cluster service, or the alertmanager-main route of openshift-monitoring. Its certificate is checked against the same authorities as Prometheus's (--prometheus-ca-file). |
| `--all-contexts` | on or off | off | with --kubeconfig: serve every context of the file as a cluster, named by its context (a name that is not a valid cluster name must be given with --context \<context\>=\<name\>). |
| `--allowed-api-hosts` | string | none | with plain --login (no --clusters-file): the API addresses people may sign in to, as host or host:port (port 443 when none), comma-separated. Required when --bind is not loopback, so the sign-in page cannot be used to reach other hosts. |
| `--api-timeout` | duration | `1m0s` | give up on one read of the cluster after this long. |
| `--bind` | string | `127.0.0.1` | address to listen on. |
| `--burst` | int | `100` | client-side burst of requests to the cluster. |
| `--ca-file` | string | `/var/run/secrets/kubernetes.io/serviceaccount/ca.crt` | with --in-cluster: the file holding the cluster's CA certificate. |
| `--capacity-cpu-ratio` | float | `1` | capacity: count this many vCPUs per allocatable core of a node (0.1 to 20). |
| `--capacity-memory-gib` | int | `8` | capacity: GiB of memory of the custom VM size the report counts (1 to 16384). |
| `--capacity-vcpus` | int | `2` | capacity: vCPUs of the custom VM size the report counts (1 to 1024). |
| `--checkup-image-network-latency` | value | none | with --enable-checkups: the image the network latency checkup runs, as registry/path:tag or registry/path@sha256:digest. Set it to the image your OpenShift Virtualization ships. Default: `registry.redhat.io/container-native-virtualization/vm-network-latency-checkup-rhel9`:`v4.21.0`. |
| `--checkup-image-storage` | value | none | with --enable-checkups: the image the storage checkup runs. Default: `registry.redhat.io/container-native-virtualization/kubevirt-storage-checkup-rhel9`:`v4.19`. |
| `--checkup-max-active` | value | none | with --enable-checkups: the most checkups running at once across all users \[4\]. |
| `--checkup-namespaces` | value | none | with --enable-checkups: the only namespaces a checkup may run in, comma-separated; a second wall behind the rule that refuses platform namespaces. Default: any namespace the user can read. |
| `--checkup-starts-per-minute` | value | none | with --enable-checkups: the most checkups one user may start in a minute \[3\]. |
| `--cluster-timeout` | duration | `20s` | with several clusters: how long the all-clusters view waits for one cluster before showing it as not answering. |
| `--clusters-file` | string | none | with --login: a file listing the clusters this VirtLens serves (name, apiUrl, ca or caFile); each user signs in to each cluster with their own token. The file holds no credentials. |
| `--concurrency` | int | `8` | list calls to the cluster in flight at once. |
| `--context` | string | none | with --kubeconfig: the context to use (default: the current context); several, comma-separated, serve several clusters, each as \<context\> or \<context\>=\<name\>. |
| `--demo` | on or off | off | serve a seeded sample cluster. |
| `--enable-checkups` | on or off | off | let signed-in users run the KubeVirt network latency and storage checkups from VirtLens, in a namespace they name, with their own rights. This is the one thing VirtLens does that writes to the cluster: it makes a ConfigMap and a Job there. Off unless given; needs --login, --in-cluster or --kubeconfig. |
| `--fixture` | string | none | serve this fixture bundle read-only, like --demo (loopback only). |

## Flags: --in-cluster to --metrics-timeout

| Flag | Value | Default | What it does |
| --- | --- | --- | --- |
| `--in-cluster` | on or off | off | run in a pod: each request carries the user's token (X-Forwarded-Access-Token from the sidecar on loopback, or Authorization: Bearer); no sign-in page. |
| `--kubeconfig` | string | none | single-user mode: use this kubeconfig, no sign-in page, loopback only. |
| `--login` | on or off | off | show a sign-in page where each user signs in with a token or kubeconfig. |
| `--login-rate` | int | `10` | with --login: sign-in attempts allowed per minute from one client address; with --in-cluster: times one rejected token may be tried per minute before VirtLens stops asking the cluster about it. |
| `--login-rate-total` | int | `60` | with --login: sign-in attempts allowed per minute from all client addresses together, so that many addresses cannot add up to many attempts. |
| `--loki-ca-file` | string | none | a file of CA certificates, added to the system's, that sign the LokiStack gateway's certificate (in a pod: the service CA). |
| `--loki-url` | string | none | the LokiStack gateway's address, where the audit log is read to say who did what; default: the in-cluster gateway service. With none, the activity says who is not known and why. |
| `--max-event-objects` | int | `200000` | most Events one snapshot may hold, counted after the events the Events table would drop (other kinds, older than a day) are dropped; Events have their own higher limit because a busy cluster holds many. |
| `--max-objects` | int | `150000` | most objects of all kinds together one snapshot may hold; the kind that goes over is not kept and is shown as not complete. |
| `--max-objects-per-kind` | int | `50000` | most objects of one kind one snapshot may hold; a kind with more is not kept and is shown as not complete, never cut short. |
| `--max-sessions` | int | `100` | with --login or --in-cluster: most sessions or tokens live at once. |
| `--max-sessions-per-cluster` | int | `50` | with several clusters: most sessions of one cluster live at once. |
| `--max-snapshot-memory` | int | `256` | most memory, in MiB, that the snapshots of one cluster may hold (an estimate). With several clusters a new sign-in to a cluster over it is refused. In every mode the snapshots of the whole server may hold this much for each cluster served; a person whose first snapshot would pass that is told VirtLens is busy; people already served are not affected. |
| `--max-snapshot-size` | int | `512` | most memory, in MiB, that one read of a cluster may hold (an estimate of the objects read); the kind that takes a read past it is not kept and is shown as not complete. Every snapshot held can use this much, so the worst case is --max-sessions times it; --max-snapshot-memory limits new sign-ins to a cluster when its snapshots hold too much. |
| `--max-tokens-per-user` | int | `10` | with --in-cluster: most tokens of one user name held at once; a user who presents more has the least recently used of their own let go. |
| `--metrics-namespaces` | int | `50` | the most namespaces one user's metrics read asks about; a user with more sees dashes for the rest. |
| `--metrics-timeout` | duration | `30s` | give up on one read of the metrics (every query of one user's sample) after this long. |

## Flags: --migration-check-memory to --usage-ttl

| Flag | Value | Default | What it does |
| --- | --- | --- | --- |
| `--migration-check-memory` | int | `256` | most memory, in MiB, that uploaded RVTools files and their reports may hold across all sessions. |
| `--namespaces` | string | none | plain Kubernetes: the namespaces a user without cluster-wide rights is read in, comma-separated (OpenShift uses the user's projects). |
| `--port` | int | `8080` | port to listen on. |
| `--prometheus-ca-file` | string | none | a file of CA certificates, added to the system's, that sign Prometheus's certificate (in a pod: the service CA). |
| `--prometheus-tenancy-url` | string | none | the address for queries about one namespace (port 9092), for users who may not read cluster-wide metrics; default: --prometheus-url's host on port 9092. |
| `--prometheus-url` | string | none | the Thanos querier's address for queries about the whole cluster (port 9091); default: the in-cluster service, or the thanos-querier route of openshift-monitoring. |
| `--qps` | float | `50` | client-side limit on requests per second to the cluster. |
| `--refresh` | duration | `1m0s` | how often a snapshot in use is read again in the background. |
| `--refresh-rate` | int | `6` | how many times one session may press Refresh in a minute. |
| `--rightsize-cpu-percent` | int | `20` | right-sizing: suggest fewer vCPUs when a VM's 95th-percentile CPU use is less than this percent of its vCPUs. |
| `--rightsize-memory-percent` | int | `40` | right-sizing: suggest less memory when a VM's average guest memory in use is less than this percent of its memory. |
| `--rightsize-min-days` | int | `7` | right-sizing: make a usage suggestion only for a VM with at least this many days of data (at most the window). |
| `--rightsize-stopped-days` | int | `30` | right-sizing: flag a VM stopped for more than this many days. |
| `--rightsize-window-days` | int | `7` | right-sizing: read usage over this many days (1 to 90). |
| `--rules-file` | string | none | a file of site-written health checks (CEL expressions over table rows); read once at start. In a pod, mount a ConfigMap as a file. |
| `--showback-currency` | string | none | showback: a label for the amounts (letters or a currency symbol, at most 8 characters). |
| `--showback-memory-rate` | value | none | showback: the rate per GiB of memory per month. |
| `--showback-storage-rate` | value | none | showback: the rate per GiB of provisioned storage per month. |
| `--showback-vcpu-rate` | value | none | showback: the rate per vCPU per month; the page can override it. |
| `--token-lookups-per-address` | int | `120` | with --in-cluster: the same, from one caller address (behind the sign-in proxy or the console plugin every caller has the one address of that proxy). |
| `--token-lookups-per-minute` | int | `300` | with --in-cluster: times a minute, from all callers together, a token not seen before is checked with the cluster; over it the request answers 429. |
| `--update-check` | on or off | off | once a day, ask the project's public releases page on GitHub whether a newer VirtLens exists, and say so in the status. Sends nothing about you or the cluster. Off by default. |
| `--usage-timeout` | duration | `2m0s` | give up on one read of a user's usage over days after this long. |
| `--usage-ttl` | duration | `30m0s` | how long one user's usage over days (for the right-sizing report) is shown before it is read again in the background. |

## Next steps

- [Find a VirtLens command and the flags it takes](reference-command-line.md)
- [Install, upgrade and remove VirtLens with Helm](install-with-helm.md)
- [See what the VirtLens chart can read and change in a cluster](chart-permissions.md)
