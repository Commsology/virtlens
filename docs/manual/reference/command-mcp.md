# Use the virtlens mcp command: flags and defaults

This page lists the 25 flags of the virtlens mcp command, the type of value each takes, its default, and what the flag does.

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

## Flags: --alertmanager-url to --usage-timeout

A flag of `virtlens mcp` is written with two dashes, `--name value`, or `--name` for a flag that is on or off; one dash works too. A flag you do not give has the default shown.

| Flag | Value | Default | What it does |
| --- | --- | --- | --- |
| `--alertmanager-url` | string | none | Alertmanager's address (port 9094), from which firing alerts are read so that silenced alerts are not shown as firing; default: the in-cluster service, or the alertmanager-main route of openshift-monitoring. Its certificate is checked against the same authorities as Prometheus's (--prometheus-ca-file). |
| `--capacity-cpu-ratio` | float | `1` | capacity: count this many vCPUs per allocatable core of a node (0.1 to 20). |
| `--capacity-memory-gib` | int | `8` | capacity: GiB of memory of the custom VM size the report counts (1 to 16384). |
| `--capacity-vcpus` | int | `2` | capacity: vCPUs of the custom VM size the report counts (1 to 1024). |
| `--context` | string | none | with a kubeconfig: the context to use (default: the current context). |
| `--demo` | on or off | off | answer from a seeded sample cluster, to try the tools. |
| `--fixture` | string | none | answer from this fixture bundle, like --demo. |
| `--kubeconfig` | string | none | the kubeconfig to read as (default: $KUBECONFIG or \~/.kube/config); a token can be given instead in `VIRTLENS_TOKEN` with the cluster's address in `VIRTLENS_API_URL` and, if its certificate is not publicly signed, a CA file in `VIRTLENS_CA_FILE`. |
| `--metrics-namespaces` | int | `50` | the most namespaces one user's metrics read asks about; a user with more sees dashes for the rest. |
| `--metrics-timeout` | duration | `30s` | give up on one read of the metrics (every query of one user's sample) after this long. |
| `--namespaces` | string | none | plain Kubernetes: the namespaces a user without cluster-wide rights is read in, comma-separated. |
| `--prometheus-ca-file` | string | none | a file of CA certificates, added to the system's, that sign Prometheus's certificate (in a pod: the service CA). |
| `--prometheus-tenancy-url` | string | none | the address for queries about one namespace (port 9092), for users who may not read cluster-wide metrics; default: --prometheus-url's host on port 9092. |
| `--prometheus-url` | string | none | the Thanos querier's address for queries about the whole cluster (port 9091); default: the in-cluster service, or the thanos-querier route of openshift-monitoring. |
| `--rightsize-cpu-percent` | int | `20` | right-sizing: suggest fewer vCPUs when a VM's 95th-percentile CPU use is less than this percent of its vCPUs. |
| `--rightsize-memory-percent` | int | `40` | right-sizing: suggest less memory when a VM's average guest memory in use is less than this percent of its memory. |
| `--rightsize-min-days` | int | `7` | right-sizing: make a usage suggestion only for a VM with at least this many days of data (at most the window). |
| `--rightsize-stopped-days` | int | `30` | right-sizing: flag a VM stopped for more than this many days. |
| `--rightsize-window-days` | int | `7` | right-sizing: read usage over this many days (1 to 90). |
| `--showback-currency` | string | none | showback: a label for the amounts (letters or a currency symbol, at most 8 characters). |
| `--showback-memory-rate` | value | none | showback: the rate per GiB of memory per month. |
| `--showback-storage-rate` | value | none | showback: the rate per GiB of provisioned storage per month. |
| `--showback-vcpu-rate` | value | none | showback: the rate per vCPU per month; the page can override it. |
| `--usage-timeout` | duration | `2m0s` | give up on one read of a user's usage over days after this long. |

## Flags: --usage-ttl to --usage-ttl

| Flag | Value | Default | What it does |
| --- | --- | --- | --- |
| `--usage-ttl` | duration | `30m0s` | how long one user's usage over days (for the right-sizing report) is shown before it is read again in the background. |

## Next steps

- [Find a VirtLens command and the flags it takes](reference-command-line.md)
- [Ask VirtLens questions from an AI assistant with MCP](connect-ai-assistant.md)
