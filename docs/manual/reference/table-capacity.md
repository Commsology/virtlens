# Read the capacity headroom table in VirtLens: every column

One row is one node. This page describes all 14 columns. Each column names its source. Each column says where its value comes from.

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

One row is one node. The table counts the cores and memory the node still has for new VMs, and how many VMs of four sizes would fit, so that growth and the loss of the largest node can be planned.

This is the table of the [Capacity headroom report](report-capacity.md). The report summarises this table in numbers.

## Where the rows come from

- **Rows:** one per object listed from `nodes`, read with your own token. You need the right to list it.
- **Better with:** `virtualmachineinstances.kubevirt.io`. Without the right to list it, the table is partly shown: the load, free room and VM counts show –.

## When the table is not known

A dash (`–`) is how an empty cell looks. It means one of two things: VirtLens could not find out the value (not known), or there is nothing to show (none). It is empty in a CSV file and a workbook, and it is never 0. Each column section says when its cell is a dash and which of the two it means. See [what a dash means](not-known.md). The whole table can also be not known, and then it shows one of these sentences:

- **The cluster does not serve it:** nodes is not installed on this cluster (the cluster does not serve it), so there is nothing to list here.
- **Your rights do not allow listing it:** Not readable: your rights do not allow listing nodes. The notice at the top of the page says which role would allow it.

With several clusters, a table read across them has a first column, **Cluster**: The cluster the row was read from: the name in the clusters file.

### When your rights do not allow listing `virtualmachineinstances.kubevirt.io`

Partly shown: your rights do not allow listing `virtualmachineinstances.kubevirt.io`, so the load, free room and VM counts show –. The notice at the top of the page says which role would allow it.

## Columns (part 1 of 4)

### Node

Opens the node in the Nodes table.

- **Key:** `node`
- **Where the value comes from:** The name of the node (the Nodes table).
- **When the cell is a dash:** Never. Every node has a name.
- **Type:** text that names an object of another table.
- **Opens:** the [Nodes](table-nodes.md) table, filtered to rows whose Node equals the cell.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Node`.

### Takes new VMs

Yes, or why not: the node is not ready or not reporting, is cordoned, virt-handler says VMs may not start there, or it has a NoSchedule or NoExecute taint (a VM may tolerate a taint, which VirtLens does not check). A node that takes none counts for no room.

- **Key:** `accepts`
- **Where the value comes from:** Worked out from the Nodes table's cells for the node: its Ready status, whether it is cordoned, whether virt-handler allows VMs there, and its taints.
- **When the cell is a dash:** A dash when the Nodes table has no status for the node.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Takes new VMs`.

### CPU counted

The node's allocatable cores times the CPU ratio of the report (--capacity-cpu-ratio).

- **Key:** `cpuLimit`
- **Where the value comes from:** The node's allocatable CPU from the Nodes table times the report's CPU ratio (--capacity-cpu-ratio).
- **When the cell is a dash:** A dash when the node's allocatable CPU or memory is not known, or when the cluster's memory overcommit setting is greater than 1000 %, which VirtLens does not trust.
- **Type:** number of cores, kept as whole millicores, so 95500 is 95.5 cores. A CSV file holds the decimal.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `CPU counted (cores)`.

### CPU allocated

The vCPUs of the instances on the node, as the Nodes table counts them: a VM that is migrating counts on both nodes until it ends.

- **Key:** `cpuAllocated`
- **Where the value comes from:** The vCPUs allocated column of the Nodes table: the vCPUs of the instances on the node.
- **When the cell is a dash:** A dash when the instances could not all be read, or one of them has no known size.
- **Type:** number of cores, kept as whole millicores, so 95500 is 95.5 cores. A CSV file holds the decimal.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `CPU allocated (cores)`.


## Columns (part 2 of 4)

### CPU free

CPU counted less CPU allocated, never less than 0. Not known when the node's allocatable or the load on it is not known; never 0 for want of data.

- **Key:** `cpuFree`
- **Where the value comes from:** CPU counted less CPU allocated, never less than 0.
- **When the cell is a dash:** A dash when CPU counted or CPU allocated is not known.
- **Type:** number of cores, kept as whole millicores, so 95500 is 95.5 cores. A CSV file holds the decimal.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `CPU free (cores)`.

### Memory counted

The node's allocatable memory times the cluster's memory overcommit (the HyperConverged setting, 100 % when it sets none).

- **Key:** `memLimit`
- **Where the value comes from:** The node's allocatable memory from the Nodes table times the memory overcommit percentage of the HyperConverged object (`spec.higherWorkloadDensity.memoryOvercommitPercentage`; 100 % when it sets none).
- **When the cell is a dash:** A dash when the node's allocatable CPU or memory is not known, or when the cluster's memory overcommit setting is greater than 1000 %, which VirtLens does not trust.
- **Type:** size in bytes. The screen shows it in KiB, MiB or GiB; a CSV file and a workbook hold the number of bytes.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Memory counted (bytes)`.

### Memory allocated

The guest memory of the instances on the node.

- **Key:** `memAllocated`
- **Where the value comes from:** The memory allocated column of the Nodes table: the guest memory of the instances on the node.
- **When the cell is a dash:** A dash when the instances could not all be read, or one of them has no known size.
- **Type:** size in bytes. The screen shows it in KiB, MiB or GiB; a CSV file and a workbook hold the number of bytes.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Memory allocated (bytes)`.

### Memory free

Memory counted less memory allocated, never less than 0. Not known when the node's allocatable or the load on it is not known; never 0 for want of data.

- **Key:** `memFree`
- **Where the value comes from:** Memory counted less memory allocated, never less than 0.
- **When the cell is a dash:** A dash when memory counted or memory allocated is not known.
- **Type:** size in bytes. The screen shows it in KiB, MiB or GiB; a CSV file and a workbook hold the number of bytes.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Memory free (bytes)`.


## Columns (part 3 of 4)

### Small VMs that fit

How many more VMs of 2 vCPUs and 4 GiB fit on this node: the smaller of what its free cores and its free memory allow. 0 on a node that takes none.

- **Key:** `fitSmall`
- **Where the value comes from:** The smaller of the free cores divided by 2 and the free memory divided by 4 GiB, rounded down.
- **When the cell is a dash:** A dash when it is not known whether the node takes new VMs, or when the node takes them and its free room is not known. A node that takes no VMs shows 0.
- **Type:** whole number.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Small VMs that fit`.

### Medium VMs that fit

The same for 4 vCPUs and 16 GiB.

- **Key:** `fitMedium`
- **Where the value comes from:** The smaller of the free cores divided by 4 and the free memory divided by 16 GiB, rounded down.
- **When the cell is a dash:** A dash when it is not known whether the node takes new VMs, or when the node takes them and its free room is not known. A node that takes no VMs shows 0.
- **Type:** whole number.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Medium VMs that fit`.

### Large VMs that fit

The same for 8 vCPUs and 32 GiB.

- **Key:** `fitLarge`
- **Where the value comes from:** The smaller of the free cores divided by 8 and the free memory divided by 32 GiB, rounded down.
- **When the cell is a dash:** A dash when it is not known whether the node takes new VMs, or when the node takes them and its free room is not known. A node that takes no VMs shows 0.
- **Type:** whole number.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Large VMs that fit`.

### Custom VMs that fit

The same for your own size, set with --capacity-vcpus and --capacity-memory-gib.

- **Key:** `fitCustom`
- **Where the value comes from:** The smaller of the free cores and free memory divided by the custom size (--capacity-vcpus, --capacity-memory-gib), rounded down.
- **When the cell is a dash:** A dash when it is not known whether the node takes new VMs, or when the node takes them and its free room is not known. A node that takes no VMs shows 0.
- **Type:** whole number.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Custom VMs that fit`.


## Columns (part 4 of 4)

### Removed in N+1

Yes for the node the N+1 figures take away: the node with the most allocatable memory (then the most cores, then the first name) among those that take new VMs. Between near-identical nodes this choice is arbitrary. Not known when a node's allocatable is not.

- **Key:** `largest`
- **Where the value comes from:** Rule: among nodes that take new VMs, the node with the most allocatable memory, then the most allocatable cores, then the first name.
- **When the cell is a dash:** A dash when it is not known whether a node takes VMs, or a node that takes them has no known allocatable. When no node takes VMs every node shows No.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Removed in N+1`.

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
- [Read the capacity headroom report in VirtLens](report-capacity.md)
- [Filter a VirtLens table with key:value search tokens](search-tokens.md)
- [Save, import and share a view of a VirtLens table](saved-views.md)
- [Find why VirtLens shows Not known or a dash in a cell](troubleshoot-not-known.md)
- [Export the VirtLens inventory to an Excel workbook](tutorial-export-workbook.md)
