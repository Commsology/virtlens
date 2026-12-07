# Read the capacity headroom report in VirtLens and its cards

Says how much room each node still has for new VMs, and how many VMs of three set sizes and one size you choose would fit on the nodes.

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
- **Threshold**: a line that the report draws. A flag of `virtlens serve` sets it, or the cluster does.
- **not known**: VirtLens could not find out the value, for example because your rights do not allow it to read the object. The cell or the table says why.

Says how much room each node still has for new VMs, and how many VMs of three set sizes and one size you choose would fit on the nodes. It also gives the same count with the largest node taken away, after its VMs have been placed on the others (the N+1 figures). The room is arithmetic on cores and memory only; it does not check node selectors, affinity, devices or storage. A user who may read only some namespaces cannot see all the instances, so the load and the free room are not known.

The rows of the report are in the table [Capacity headroom](table-capacity.md), which has its own columns, filters and exports.

A number that rests on things that could not be checked never leads as a count: when none could be checked it is not known and says why, and when some could not, the card says how many are left out. See [what a dash means](not-known.md).

## Thresholds

The lines the report draws. The value here is the default of a flag; the page shows the value in force. A line set by the cluster has no default here.

| Line | Default | Set by |
| --- | --- | --- |
| vCPUs counted per allocatable core | 1 vCPUs | `--capacity-cpu-ratio` |
| Memory counted, of allocatable (the cluster's setting) | read from the cluster | HyperConverged `higherWorkloadDensity.memoryOvercommitPercentage` |
| Custom size, vCPUs | 2 vCPUs | `--capacity-vcpus` |
| Custom size, memory | 8 GiB | `--capacity-memory-gib` |

## Cards

Each card is one number of the report's summary. Where a label names a size or a threshold, it is the label the default settings give.

### Small VMs (2 vCPUs, 4 GiB) that fit

- **Id:** `fit-small`
- **What it counts:** How many more VMs of the small (2 vCPUs, 4 GiB) fit on all the nodes that take new VMs, each node counted by the smaller of its free cores and its free memory, rounded down.
- **When it is not known:** Not known when it is not known whether a node takes new VMs, or when the free room of a node that takes them is not known (its allocatable, or the load on it). The card then shows the reason and no number.

### Small VMs (2 vCPUs, 4 GiB) that fit, largest node failed

- **Id:** `fit-small-n1`
- **What it counts:** The same count with the largest node removed, after the instances on it have been placed on the other nodes. It is 0 when they do not all fit.
- **When it is not known:** Not known when the largest node cannot be told, when the instances could not all be read or one has no known size, or when another node's room is not known and the instances did not fit on the rest. The card then shows the reason.

### Medium VMs (4 vCPUs, 16 GiB) that fit

- **Id:** `fit-medium`
- **What it counts:** How many more VMs of the medium (4 vCPUs, 16 GiB) fit on all the nodes that take new VMs, each node counted by the smaller of its free cores and its free memory, rounded down.
- **When it is not known:** Not known when it is not known whether a node takes new VMs, or when the free room of a node that takes them is not known (its allocatable, or the load on it). The card then shows the reason and no number.

### Medium VMs (4 vCPUs, 16 GiB) that fit, largest node failed

- **Id:** `fit-medium-n1`
- **What it counts:** The same count with the largest node removed, after the instances on it have been placed on the other nodes. It is 0 when they do not all fit.
- **When it is not known:** Not known when the largest node cannot be told, when the instances could not all be read or one has no known size, or when another node's room is not known and the instances did not fit on the rest. The card then shows the reason.

### Large VMs (8 vCPUs, 32 GiB) that fit

- **Id:** `fit-large`
- **What it counts:** How many more VMs of the large (8 vCPUs, 32 GiB) fit on all the nodes that take new VMs, each node counted by the smaller of its free cores and its free memory, rounded down.
- **When it is not known:** Not known when it is not known whether a node takes new VMs, or when the free room of a node that takes them is not known (its allocatable, or the load on it). The card then shows the reason and no number.

### Large VMs (8 vCPUs, 32 GiB) that fit, largest node failed

- **Id:** `fit-large-n1`
- **What it counts:** The same count with the largest node removed, after the instances on it have been placed on the other nodes. It is 0 when they do not all fit.
- **When it is not known:** Not known when the largest node cannot be told, when the instances could not all be read or one has no known size, or when another node's room is not known and the instances did not fit on the rest. The card then shows the reason.

### Custom VMs (2 vCPUs, 8 GiB) that fit

- **Id:** `fit-custom`
- **What it counts:** How many more VMs of the the custom size set by --capacity-vcpus and --capacity-memory-gib fit on all the nodes that take new VMs, each node counted by the smaller of its free cores and its free memory, rounded down.
- **When it is not known:** Not known when it is not known whether a node takes new VMs, or when the free room of a node that takes them is not known (its allocatable, or the load on it). The card then shows the reason and no number.

### Custom VMs (2 vCPUs, 8 GiB) that fit, largest node failed

- **Id:** `fit-custom-n1`
- **What it counts:** The same count with the largest node removed, after the instances on it have been placed on the other nodes. It is 0 when they do not all fit.
- **When it is not known:** Not known when the largest node cannot be told, when the instances could not all be read or one has no known size, or when another node's room is not known and the instances did not fit on the rest. The card then shows the reason.

## Next steps

- [Find a VirtLens report and read its cards and lists](reference-reports.md)
- [Read the capacity headroom table in VirtLens](table-capacity.md)
- [Run the VirtLens reports and read their cards](tutorial-reports.md)
- [Export the VirtLens inventory to an Excel workbook](tutorial-export-workbook.md)
