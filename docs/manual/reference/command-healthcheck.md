# Use the virtlens healthcheck command: flags and defaults

This page lists the 3 flags of the virtlens healthcheck command, the type of value each takes, its default, and what the flag does.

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

A flag of `virtlens healthcheck` is written with two dashes, `--name value`, or `--name` for a flag that is on or off; one dash works too. A flag you do not give has the default shown.

| Flag | Value | Default | What it does |
| --- | --- | --- | --- |
| `--host` | string | `127.0.0.1` | address VirtLens listens on. |
| `--port` | string | `8080` | port VirtLens listens on. |
| `--timeout` | duration | `3s` | give up after this long. |

## Next steps

- [Find a VirtLens command and the flags it takes](reference-command-line.md)
- [Install, upgrade and remove VirtLens with Helm](install-with-helm.md)
