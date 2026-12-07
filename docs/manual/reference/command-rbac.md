# Use the virtlens rbac command: flags and defaults

This page lists the 4 flags of the virtlens rbac command, the type of value each takes, its default, and what the flag does.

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

A flag of `virtlens rbac` is written with two dashes, `--name value`, or `--name` for a flag that is on or off; one dash works too. A flag you do not give has the default shown.

| Flag | Value | Default | What it does |
| --- | --- | --- | --- |
| `--checkups-only` | on or off | off | with --rules-only: print only the rules for ConfigMaps and Jobs, for the Helm chart's template. |
| `--include-checkups` | on or off | off | also let the role read ConfigMaps and Jobs, which only the checkups read; left out by default so that the role does not read every ConfigMap of a cluster while the checkups are off. |
| `--name` | string | `virtlens-report` | the cluster role's name. |
| `--rules-only` | on or off | off | print only the rules list, for the Helm chart's template. |

## Next steps

- [Find a VirtLens command and the flags it takes](reference-command-line.md)
- [Install, upgrade and remove VirtLens with Helm](install-with-helm.md)
