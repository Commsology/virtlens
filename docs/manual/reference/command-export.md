# Use the virtlens export command: flags and defaults

This page lists the 20 flags of the virtlens export command, the type of value each takes, its default, and what the flag does.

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

A flag of `virtlens export` is written with two dashes, `--name value`, or `--name` for a flag that is on or off; one dash works too. A flag you do not give has the default shown.

| Flag | Value | Default | What it does |
| --- | --- | --- | --- |
| `--api-timeout` | duration | `1m0s` | give up on one read of the cluster after this long. |
| `--burst` | int | `100` | client-side burst of requests to the cluster. |
| `--ca-file` | string | `/var/run/secrets/kubernetes.io/serviceaccount/ca.crt` | with --in-cluster: the file holding the cluster's CA certificate. |
| `--concurrency` | int | `8` | list calls to the cluster in flight at once. |
| `--context` | string | none | with --kubeconfig: the context to use (default: the current context). |
| `--in-cluster` | on or off | off | run in a pod and read the cluster with the pod's own service account. |
| `--keep` | int | `12` | with --pvc-dir or --s3-url: keep this many newest exports per cluster and layout, and delete older files that carry VirtLens's own file name pattern. |
| `--kubeconfig` | string | none | read the cluster with this kubeconfig's user. |
| `--layout` | string | `native` | the workbook layout: native or rvtools. |
| `--o` | string | none | write the workbook to this file (.xlsx). |
| `--pvc-dir` | string | none | write the workbook, named virtlens-\<cluster\>-\<yyyymmdd-hhmm\>\[-rvtools\].xlsx, into this existing directory (a mounted volume). |
| `--qps` | float | `50` | client-side limit on requests per second to the cluster. |
| `--rules-file` | string | none | a file of site-written health checks (CEL expressions over table rows); read once at start. In a pod, mount a ConfigMap as a file. |
| `--s3-ca-file` | string | none | with --s3-url: a CA certificate to trust besides the system's. |
| `--s3-credentials-dir` | string | none | with --s3-url: a directory (a mounted Secret) holding the files `access_key_id` and `secret_access_key`. |
| `--s3-endpoint` | string | none | with --s3-url: the https address of the S3-compatible service, for example https://s3.eu-de.cloud-object-storage.appdomain.cloud. |
| `--s3-region` | string | none | with --s3-url: the service's region name (empty: ask the service). |
| `--s3-url` | string | none | upload the workbook to s3://\<bucket\>/\<prefix\>; the credentials come from `VIRTLENS_S3_ACCESS_KEY_ID` and `VIRTLENS_S3_SECRET_ACCESS_KEY` or --s3-credentials-dir, never from flags. |
| `--timeout` | duration | `10m0s` | give up on the whole export after this long. |
| `--token-file` | string | `/var/run/secrets/kubernetes.io/serviceaccount/token` | with --in-cluster: the file holding the service account's token. |

## Next steps

- [Find a VirtLens command and the flags it takes](reference-command-line.md)
- [Export the VirtLens inventory to a file on a schedule](scheduled-export.md)
- [Export the VirtLens inventory to an Excel workbook](tutorial-export-workbook.md)
