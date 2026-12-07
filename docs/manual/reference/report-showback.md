# Read the showback report in VirtLens: cards and lists

Adds up, for each namespace, the VMs, vCPUs, memory and provisioned storage allocated to it, so that the cost can be shared out to the team that owns it.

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

Adds up, for each namespace, the VMs, vCPUs, memory and provisioned storage allocated to it, so that the cost can be shared out to the team that owns it. It shows what is allocated now, not what was used. When unit rates are entered, it multiplies them out into an estimate for one month, which is not a bill. A user who may read only some namespaces sees the totals of those namespaces, and the cards say so.

The rows of the report are in the table [Showback](table-showback.md), which has its own columns, filters and exports.

A number that rests on things that could not be checked never leads as a count: when none could be checked it is not known and says why, and when some could not, the card says how many are left out. See [what a dash means](not-known.md).

## Cards

Each card is one number of the report's summary. Where a label names a size or a threshold, it is the label the default settings give.

### Namespaces with VMs

- **Id:** `namespaces`
- **What it counts:** Namespaces that have at least one VM.
- **When it is not known:** Not known when the VMs could not be read. The card then shows the reason and no number.

### VMs

- **Id:** `vms`
- **What it counts:** Every VM in every namespace listed, in any state.
- **When it is not known:** Not known when the VMs could not be read. The card then shows the reason and no number.

### vCPUs of running VMs

- **Id:** `vcpus`
- **What it counts:** The vCPUs of the VMs that hold an instance on a node (running, migrating or paused). A stopped VM holds none.
- **When it is not known:** Not known when the VMs could not be read, or when any of those VMs has no known vCPUs. No partial total is given, and the card says how many VMs have no figure.

### Memory of running VMs

- **Id:** `memory`
- **What it counts:** The guest memory of the VMs that hold an instance on a node (running, migrating or paused).
- **When it is not known:** Not known when the VMs could not be read, or when any of those VMs has no known memory. No partial total is given.
- **Unit:** bytes.

### Provisioned storage

- **Id:** `storage`
- **What it counts:** The provisioned storage of every VM, in any state.
- **When it is not known:** Not known when the VMs could not be read, or when any VM has no known provisioned storage. No partial total is given, and the card says how many VMs have no figure.

## Next steps

- [Find a VirtLens report and read its cards and lists](reference-reports.md)
- [Read the showback table in VirtLens](table-showback.md)
- [Run the VirtLens reports and read their cards](tutorial-reports.md)
- [Export the VirtLens inventory to an Excel workbook](tutorial-export-workbook.md)
