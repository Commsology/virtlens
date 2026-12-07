# Read the node drain readiness table in VirtLens

One row is one node. It is a check made before maintenance, not a drain. This page describes all 11 columns. Each column names its source.

![Read a VirtLens table page: rows, columns and sources: a diagram of Table page, One table per kind of object, Column: source and dash rule, API server, Same columns in CSV and workbook, drawn inside Your browser, VirtLens, OpenShift cluster.](images/reference-tables.drawio.svg)

[Download the diagram](images/reference-tables.drawio.svg) to open and edit it in draw.io.

Bold labels show what a table page describes. Grey frames show the surrounding context.

1. A table lists one kind of object.
2. Each column states where its value comes from.
3. The screen, the CSV file and the workbook use the same columns.

This page is made from VirtLens's own registries, so it always matches the version that you run.

## Terms used in this page

- **Row**: one line of the table. The first section of this page says what a row is.
- **Resource**: a kind of Kubernetes object, named by its plural name and API group, such as `nodes`. VirtLens lists it with your own token.
- **Key**: the short name of a column, such as `status`. A filter and a search token use it.
- **Dash**: how an empty cell looks (`–`). It means that the value is not known, or that there is nothing to show. It is never 0.
- **not known**: VirtLens could not find out the value, for example because your rights do not allow it to read the object. The cell or the table says why.
- **None**: there is nothing to show, for example a VM that has no backup.

One row is one node. For each node the table works out what a drain would do to the VMs that run on it, whether the other nodes have room for the VMs that would move, and gives a verdict. It is a check made before maintenance, not a drain.

This is the table of the [Node drain readiness report](report-drain.md). The report summarises this table in numbers.

## Where the rows come from

- **Rows:** one per object listed from `nodes`, read with your own token. You need the right to list it.
- **Better with:** `virtualmachineinstances.kubevirt.io`. Without the right to list it, the table is partly shown: the VM counts and the verdict are not known.
- **Better with:** `hyperconvergeds.hco.kubevirt.io`. Without the right to list it, the table is partly shown: memory is counted at 100 % of allocatable.

## When the table is not known

A dash (`–`) is how an empty cell looks. It means one of two things: VirtLens could not find out the value (not known), or there is nothing to show (none). It is empty in a CSV file and a workbook, and it is never 0. Each column section says when its cell is a dash and which of the two it means. See [what a dash means](not-known.md). The whole table can also be not known, and then it shows one of these sentences:

- **The cluster does not serve it:** nodes is not installed on this cluster (the cluster does not serve it), so there is nothing to list here.
- **Your rights do not allow listing it:** Not readable: your rights do not allow listing nodes. The notice at the top of the page says which role would allow it.

With several clusters, a table read across them has a first column, **Cluster**: The cluster the row was read from: the name in the clusters file.

### When your rights do not allow listing `virtualmachineinstances.kubevirt.io`

Partly shown: your rights do not allow listing `virtualmachineinstances.kubevirt.io`, so the VM counts and the verdict are not known. The notice at the top of the page says which role would allow it.

### When your rights do not allow listing `hyperconvergeds.hco.kubevirt.io`

Partly shown: your rights do not allow listing `hyperconvergeds.hco.kubevirt.io`, so memory is counted at 100 % of allocatable. The notice at the top of the page says which role would allow it.

## Columns (part 1 of 3)

### Node

Opens the node in the Nodes table.

- **Key:** `node`
- **Where the value comes from:** The name column of the Nodes table (`metadata.name` of the Node).
- **When the cell is a dash:** Never. Every node has a name.
- **Type:** text that names an object of another table.
- **Opens:** the [Nodes](table-nodes.md) table, filtered to rows whose Node equals the cell.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Node`.

### Status

The node's Ready condition, and whether it is cordoned.

- **Key:** `status`
- **Where the value comes from:** The status column of the Nodes table: the Node's Ready condition and whether it is cordoned.
- **When the cell is a dash:** A dash when the Nodes table has no status for the node.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Status`.

### VMs

Instances placed on the node, not finished. Counts the instances on the node that you can read. Not known when the instances were not all read.

- **Key:** `vms`
- **Where the value comes from:** Count of the VirtualMachineInstances whose `status.nodeName` is this node and whose phase is not Succeeded or Failed.
- **When the cell is a dash:** A dash when the running instances (VirtualMachineInstances) could not be read: the user's rights do not allow listing all of them, or the list was refused. A count of 0 then would read as no VMs.
- **Type:** whole number.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `VMs`.

### Would migrate

Instances a drain live-migrates: eviction strategy LiveMigrate or LiveMigrateIfPossible, and the cluster says the instance can be live-migrated.

- **Key:** `migrate`
- **Where the value comes from:** Count of those instances whose outcome is Migrates: eviction strategy LiveMigrate or LiveMigrateIfPossible and a LiveMigratable condition of True on the instance.
- **When the cell is a dash:** A dash when the running instances (VirtualMachineInstances) could not be read: the user's rights do not allow listing all of them, or the list was refused. A count of 0 then would read as no VMs.
- **Type:** whole number.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Would migrate`.


## Columns (part 2 of 3)

### Would shut down

Instances a drain shuts down: eviction strategy None, or LiveMigrateIfPossible on an instance that cannot be live-migrated.

- **Key:** `shutdown`
- **Where the value comes from:** Count of those instances whose outcome is Shuts down: eviction strategy None, or LiveMigrateIfPossible with a LiveMigratable condition of False.
- **When the cell is a dash:** A dash when the running instances (VirtualMachineInstances) could not be read: the user's rights do not allow listing all of them, or the list was refused. A count of 0 then would read as no VMs.
- **Type:** whole number.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Would shut down`.

### Would block

Instances the drain waits for and cannot finish with: eviction strategy LiveMigrate on an instance that cannot be live-migrated, or External.

- **Key:** `block`
- **Where the value comes from:** Count of those instances whose outcome is Blocks the drain: eviction strategy LiveMigrate with a LiveMigratable condition of False, or eviction strategy External.
- **When the cell is a dash:** A dash when the running instances (VirtualMachineInstances) could not be read: the user's rights do not allow listing all of them, or the list was refused. A count of 0 then would read as no VMs.
- **Type:** whole number.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Would block`.

### Not known

Instances whose eviction strategy or LiveMigratable condition could not be read. A node with any is never called ready.

- **Key:** `unknown`
- **Where the value comes from:** Count of those instances whose outcome is Not known: no LiveMigratable condition when the strategy needs one, no eviction strategy anywhere, or a strategy VirtLens does not know.
- **When the cell is a dash:** A dash when the running instances (VirtualMachineInstances) could not be read: the user's rights do not allow listing all of them, or the list was refused. A count of 0 then would read as no VMs.
- **Type:** whole number.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Not known`.

### Blocked by

Each blocking VM, with the reason the cluster gives. Empty when none blocks.

- **Key:** `blockedBy`
- **Where the value comes from:** The blocking instances of the node, each as namespace/name and the reason the instance gives, joined with semicolons.
- **When the cell is a dash:** A dash when no instance blocks, and also when the instances could not be read.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Blocked by`.


## Columns (part 3 of 3)

### Room elsewhere

Whether the other nodes that take new VMs have the cores and memory for the instances that would migrate, placed one by one, largest memory first, each on the first node with room. A different order can fit where this says No. Not needed when nothing migrates. Not checked: PodDisruptionBudgets of other workloads, node selectors and affinity, and draining one node at a time (a second drain later finds less room). Placement is first-fit and can be pessimistic.

- **Key:** `room`
- **Where the value comes from:** Worked out from the other nodes: those that take new VMs are given the migrating instances one by one, largest memory first, each on the first node with room. Room is the node's allocatable times the CPU ratio setting (memory times the cluster's memory overcommit) less what its instances hold. Not needed when nothing migrates.
- **When the cell is a dash:** A dash when it is not known: the instances could not be read, a migrating instance has no known size, or another node's room is not known and the instances did not fit on the nodes whose room is known.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Room elsewhere`.

### Verdict

Blocked, else No room, else Not known, else Shuts VMs down, else Ready. Ready is said only when every instance is known and the ones that migrate have room. Not checked: PodDisruptionBudgets of other workloads, node selectors and affinity, and draining one node at a time (a second drain later finds less room).

- **Key:** `verdict`
- **Where the value comes from:** Rule: Blocked when any instance blocks; else No room; else Not known; else Shuts VMs down; else Ready.
- **When the cell is a dash:** Never. When the answer cannot be reached the verdict is the word Not known, not an empty cell.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Verdict`.

### Console

Link to the node in the OpenShift web console. Empty when the console address could not be read.

- **Key:** `console`
- **Where the value comes from:** The web console address (Console `status.consoleURL`, an http or https address only) joined to the kind, namespace and name of the node.
- **When the cell is a dash:** When the console address cannot be read or is not an http or https address, or when the row stands for something that has no page in the console.
- **Type:** web address.
- **Filter:** none.
- **Sort:** no.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Console`.


## Next steps

- [Find a VirtLens table and read its columns and sources](reference-tables.md)
- [Read the node drain readiness report in VirtLens](report-drain.md)
- [Filter a VirtLens table with key:value search tokens](search-tokens.md)
- [Save, import and share a view of a VirtLens table](saved-views.md)
- [Find why VirtLens shows Not known or a dash in a cell](troubleshoot-not-known.md)
- [Export the VirtLens inventory to an Excel workbook](tutorial-export-workbook.md)
