# Understand a dash or "Not known" in a VirtLens table

A dash or "Not known" in a table means that VirtLens could not find out the value. It never means zero or healthy. This page says when and why.

![What a dash or Not known means in a table: a diagram of Cell shows a dash, Not known, None, Reason shown in the page, drawn inside A VirtLens table.](images/not-known.drawio.svg)

[Download the diagram](images/not-known.drawio.svg) to open and edit it in draw.io.

Bold labels show the two meanings of a dash.

1. A cell shows a dash.
2. Not known: VirtLens could not read the value.
3. None: there is nothing to show.
4. The banner or the table message gives the reason.

## Terms used in this page

- **Sample**: one set of usage figures that VirtLens reads from the cluster's monitoring service at one moment.
- **Running instance**: the `VirtualMachineInstance` object, which exists only while a VM runs. VirtLens takes running facts, such as the node a VM runs on, from it.

## A dash can also mean there is nothing to show

A dash is how an empty cell looks. Most of the time it means the value is **not known**: VirtLens could not find out. In some columns it means there is **none**: nothing exists to show, for example the backup column of a VM that no backup selects. The page of each table says, for each column, when its cell is a dash and which of the two it means. A cell that shows the words "Not known" says that VirtLens could not find out.

## A zero is a measured zero

When a cell shows `0`, VirtLens found the value, and the value is zero. When VirtLens could not find the value, the cell shows a dash or "Not known". The two are never mixed, because a missing figure shown as zero would look like a healthy VM.

## When a value is not known

A value is not known in these cases:

- **The cluster refused the read.** Your token may not list the kind of object that holds the value. The banner at the top of the page names the kind and a role that would allow it.
- **The VM is not running.** A stopped VM has no running instance, so its running facts, such as its node and its usage, are not known.
- **The monitoring service did not answer, or has no figures for this VM.** Usage columns, such as CPU use and disk reads and writes per second, come from the monitoring service. The table's message says whether the service was unreachable or had no series for the VM.
- **One part of a total is missing.** A VM's network total adds all of its interfaces. If one interface has no figure, the total is not known. VirtLens does not show the sum of the other interfaces, because that sum would be too low.
- **The cluster does not hold the value.** A stopped VM that does not set an eviction strategy has no value for that column: the VM does not state one, and there is no running instance that could show the cluster's default.

## How to find the reason

1. Read the banner at the top of the page. It lists every read that the cluster refused, with the role that would allow it.
2. Read the message at the top of the table. It says when the monitoring service could not be reached and why.

## Exports show the same

A spreadsheet that VirtLens exports lists everything it could not read on an Issues sheet. A file that was made from a partial read does not look complete.

## Next steps

- [How VirtLens reads your cluster with your own token](read-only.md)
