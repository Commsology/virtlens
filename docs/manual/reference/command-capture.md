# Use the virtlens capture command: flags and defaults

This page lists the 12 flags of the virtlens capture command, the type of value each takes, its default, and what the flag does.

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

## Flags

A flag of `virtlens capture` is written with two dashes, `--name value`, or `--name` for a flag that is on or off; one dash works too. A flag you do not give has the default shown.

| Flag | Value | Default | What it does |
| --- | --- | --- | --- |
| `--alertmanager-url` | string | none | Alertmanager's address (port 9094), from which firing alerts are read so that silenced alerts are not shown as firing; default: the in-cluster service, or the alertmanager-main route of openshift-monitoring. Its certificate is checked against the same authorities as Prometheus's (--prometheus-ca-file). |
| `--api-timeout` | duration | `1m0s` | give up on one read of the cluster after this long. |
| `--context` | string | none | the context to use (default: the current context). |
| `--kubeconfig` | string | none | the kubeconfig whose user reads the cluster (required). |
| `--metrics-namespaces` | int | `50` | the most namespaces one user's metrics read asks about; a user with more sees dashes for the rest. |
| `--metrics-timeout` | duration | `30s` | give up on one read of the metrics (every query of one user's sample) after this long. |
| `--o` | string | none | the fixture bundle to write, for example fixtures/`mycluster-2026-11-21.tar.gz` (required). |
| `--prometheus-ca-file` | string | none | a file of CA certificates, added to the system's, that sign Prometheus's certificate (in a pod: the service CA). |
| `--prometheus-tenancy-url` | string | none | the address for queries about one namespace (port 9092), for users who may not read cluster-wide metrics; default: --prometheus-url's host on port 9092. |
| `--prometheus-url` | string | none | the Thanos querier's address for queries about the whole cluster (port 9091); default: the in-cluster service, or the thanos-querier route of openshift-monitoring. |
| `--usage-timeout` | duration | `2m0s` | give up on one read of a user's usage over days after this long. |
| `--usage-ttl` | duration | `30m0s` | how long one user's usage over days (for the right-sizing report) is shown before it is read again in the background. |

## Next steps

- [Find a VirtLens command and the flags it takes](reference-command-line.md)
- [Start VirtLens and sign in to a cluster or the demo](getting-started.md)
