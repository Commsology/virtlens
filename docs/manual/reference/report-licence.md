# Read the licence counts report in VirtLens: cards and lists

Counts the nodes, their physical cores, and the VMs whose guest is Windows or Red Hat Enterprise Linux, as the numbers a licence count starts from.

![Read a VirtLens report page: cards, lists and thresholds: a diagram of Report page, Card, List, Table, drawn inside Your browser, VirtLens.](images/reference-reports.drawio.svg)

[Download the diagram](images/reference-reports.drawio.svg) to open and edit it in draw.io.

Bold labels show what a report page describes. Grey frames show the surrounding context.

1. A card is one number.
2. A list is a short list of counts.
3. The rows are in a table with its own page.

This page is made from VirtLens's own registries, so it always matches the version that you run.

## Terms used in this page

- **Report**: a table with a short summary of its rows.
- **Card**: one number of the report's summary.
- **List**: a short list of counts in the report's summary.
- **not known**: VirtLens could not find out the value, for example because your rights do not allow it to read the object. The cell or the table says why.

Counts the nodes, their physical cores, and the VMs whose guest is Windows or Red Hat Enterprise Linux, as the numbers a licence count starts from. It is a count only: it makes no statement about how many licences are needed, which depends on the terms of an agreement. A user who may read only some namespaces sees the VMs of those namespaces, and the cards say so.

The rows of the report are in the table [Licence counts](table-licence.md), which has its own columns, filters and exports.

A number that rests on things that could not be checked never leads as a count: when none could be checked it is not known and says why, and when some could not, the card says how many are left out. See [what a dash means](not-known.md).

## Cards

Each card is one number of the report's summary. Where a label names a size or a threshold, it is the label the default settings give.

### Nodes

- **Id:** `nodes`
- **What it counts:** Every node in the Nodes table.
- **When it is not known:** Never. It is a count of the nodes listed.

### Physical cores

- **Id:** `cores`
- **What it counts:** The physical cores of every node, added up from the Cores column of the Nodes table.
- **When it is not known:** Not known when the cores of any node are not known, or when there are no nodes. The card says for how many nodes, and no total is given.

### Physical sockets

- **Id:** `sockets`
- **What it counts:** The physical CPU sockets of every node.
- **When it is not known:** Always not known: no source VirtLens may use gives a socket count, on any node. The card says so.

### Windows VMs

- **Id:** `windows-vms`
- **What it counts:** VMs whose guest OS is Windows, in every state, including stopped VMs that are on no node.
- **When it is not known:** Not known when the VMs could not be read, or when no VM has a known guest OS. When only some have none, the count stands and a note says how many are in neither the Windows nor the Red Hat count.

### vCPUs of Windows VMs placed on nodes

- **Id:** `windows-vcpus`
- **What it counts:** The vCPUs of the Windows VMs that have a running instance on a node.
- **When it is not known:** Not known when the VMs could not be read, or when any of those VMs has no known vCPUs. No partial total is given.

### RHEL guests

- **Id:** `rhel-vms`
- **What it counts:** VMs whose guest OS is Red Hat Enterprise Linux, in every state.
- **When it is not known:** Not known when the VMs could not be read, or when no VM has a known guest OS. When only some have none, the count stands and a note says how many are in neither count.

## Lists

Each list is a short list of counts in the report's summary.

### Guest operating systems

- **Id:** `guest-os`
- **What it counts:** Every VM counted by its guest OS name, largest group first. A VM with no known guest OS is counted under Not known.
- **When it is not known:** Not known when the VMs could not be read. The list then has no rows and shows the reason, because an empty list would read as no VMs.

## Next steps

- [Find a VirtLens report and read its cards and lists](reference-reports.md)
- [Read the licence counts table in VirtLens](table-licence.md)
- [Run the VirtLens reports and read their cards](tutorial-reports.md)
- [Export the VirtLens inventory to an Excel workbook](tutorial-export-workbook.md)
