# Read the node drain readiness report in VirtLens

This page describes the Node drain readiness report of VirtLens: its cards and lists, its thresholds, and when each number is not known.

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

Says, for each node, what draining it would do to the VMs that run on it: which would be live-migrated, which would be shut down, and which would block the drain. It also checks that the other nodes have room for the VMs that would move, and gives each node a verdict. It is a check made from the cluster's objects; it does not drain anything. A user who may read only some namespaces cannot see all the instances, so the verdicts are not known.

The rows of the report are in the table [Node drain readiness](table-drain.md), which has its own columns, filters and exports. The report also shows the table [What a drain does to each VM](table-drain-vms.md).

A number that rests on things that could not be checked never leads as a count: when none could be checked it is not known and says why, and when some could not, the card says how many are left out. See [what a dash means](not-known.md).

## Cards

Each card is one number of the report's summary. Where a label names a size or a threshold, it is the label the default settings give.

### Nodes ready to drain

- **Id:** `ready`
- **What it counts:** Nodes whose verdict is Ready: every VM on the node is known, none blocks, none shuts down, and the VMs that move have room on other nodes.
- **When it is not known:** Not known when no node could be checked. When only some could not, the count stands and a note says how many nodes are left out. A count never leads when it rests on nodes that could not be checked.

### Nodes that would shut VMs down

- **Id:** `shuts`
- **What it counts:** Nodes whose verdict is Shuts VMs down: nothing blocks and there is room, but at least one VM would be shut down.
- **When it is not known:** Not known when no node could be checked. When only some could not, the count stands and a note says how many nodes are left out.

### Nodes a VM would block

- **Id:** `blocked`
- **What it counts:** Nodes whose verdict is Blocked: at least one VM would stop the drain from finishing.
- **When it is not known:** Not known when no node could be checked. When only some could not, the count stands and a note says how many nodes are left out.

### Nodes with no room elsewhere

- **Id:** `noroom`
- **What it counts:** Nodes whose verdict is No room: nothing blocks, but the other nodes that take new VMs do not have the cores and memory for the VMs that would migrate.
- **When it is not known:** Not known when no node could be checked. When only some could not, the count stands and a note says how many nodes are left out.

### Nodes not known

- **Id:** `notknown`
- **What it counts:** Nodes whose verdict is Not known, because what a drain does to a VM on them, or whether there is room, could not be told.
- **When it is not known:** Never. It is a count of the nodes whose verdict is Not known, and 0 means every node could be judged.

## Next steps

- [Find a VirtLens report and read its cards and lists](reference-reports.md)
- [Read the node drain readiness table in VirtLens](table-drain.md)
- [Run the VirtLens reports and read their cards](tutorial-reports.md)
- [Export the VirtLens inventory to an Excel workbook](tutorial-export-workbook.md)
