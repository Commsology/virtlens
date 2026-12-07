# Find a VirtLens command and the flags it takes

Each virtlens command has a page that lists its flags, the type of value each takes and the default used when you leave it out.

![Use a virtlens command and its flags: a diagram of You, virtlens command, Flags and defaults, API server, Output or served page, drawn inside Your terminal, VirtLens, OpenShift cluster.](images/reference-command-line.drawio.svg)

[Download the diagram](images/reference-command-line.drawio.svg) to open and edit it in draw.io.

Bold labels show what a command page describes. Grey frames show the surrounding context.

1. You run a virtlens command.
2. Flags change what it does.
3. A flag you do not give has its default.

This page is made from VirtLens's own registries, so it always matches the version that you run.

## Terms used in this page

- **Command**: a word that follows `virtlens` and picks what the program does, such as `serve` or `export`.
- **Flag**: an option of a command, written `--name value`, or `--name` for a flag that is on or off.
- **Default**: the value a flag has when you do not give it.

`virtlens` is one program with several commands. Run `virtlens <command> -h` to see the flags of a command.

- `serve` starts the web interface and the API. It needs one mode: a demo cluster, a sign-in page, a kubeconfig, a fixture bundle or a pod that receives each user's token.
- `mcp` runs the read-only MCP server on standard input and output, for an assistant that starts it as a child process.
- `capture` reads a cluster with the credentials of a kubeconfig, sanitises what it read and writes a fixture bundle.
- `export` reads the cluster once, builds one workbook and stores it, for a schedule.
- `diff` compares two workbooks by VM UID and prints what was added, removed and changed.
- `rbac` prints the cluster role a report account needs.
- `check-cel` tests site rules without a cluster.
- `healthcheck` asks a running VirtLens whether it is ready; the container image uses it for its probe.
- `version` prints the version, the commit and the build date.

No command changes an object in the cluster. The one exception is the checkup feature of `serve`, which is off unless `--enable-checkups` is given.

## Commands

| Command | Flags |
| --- | --- |
| [virtlens serve](command-serve.md) | 63 |
| [virtlens mcp](command-mcp.md) | 25 |
| [virtlens capture](command-capture.md) | 12 |
| [virtlens export](command-export.md) | 20 |
| [virtlens diff](command-diff.md) | 1 |
| [virtlens rbac](command-rbac.md) | 4 |
| [virtlens check-cel](command-check-cel.md) | 4 |
| [virtlens healthcheck](command-healthcheck.md) | 3 |
| [virtlens notices](command-notices.md) | 0 |
| [virtlens version](command-version.md) | 0 |

## Next steps

- [Install, upgrade and remove VirtLens with Helm](install-with-helm.md)
- [See what the VirtLens chart can read and change in a cluster](chart-permissions.md)
- [Find a VirtLens API route and what it returns](reference-api.md)
- [Look up a VirtLens health check and how to fix it](reference-health-checks.md)
