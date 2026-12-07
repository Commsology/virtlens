# Read the showback table in VirtLens: columns and sources

One row is one namespace. It shows what is allocated, not what was used. This page describes all 9 columns. Each column names its source.

![Read a VirtLens table page: rows, columns and sources: a diagram of Table page, One table per kind of object, Column: source and dash rule, API server, Same columns in CSV and workbook, drawn inside Your browser, VirtLens, OpenShift cluster.](images/reference-tables.drawio.svg)

[Download the diagram](images/reference-tables.drawio.svg) to open and edit it in draw.io.

Bold labels show what a table page describes. Grey frames show the surrounding context.

1. A table lists one kind of object.
2. Each column states where its value comes from.
3. The screen, the CSV file and the workbook use the same columns.

This page is made from VirtLens's own registries, so it always matches the version that you run.

## Terms used in this page

- **Row**: one line of the table. The first section of this page says what a row is.
- **Resource**: a kind of Kubernetes object, named by its plural name and API group, such as `virtualmachines.kubevirt.io`. VirtLens lists it with your own token.
- **Key**: the short name of a column, such as `status`. A filter and a search token use it.
- **Dash**: how an empty cell looks (`–`). It means that the value is not known, or that there is nothing to show. It is never 0.
- **not known**: VirtLens could not find out the value, for example because your rights do not allow it to read the object. The cell or the table says why.
- **None**: there is nothing to show, for example a VM that has no backup.

One row is one namespace. The table adds up the VMs, vCPUs, memory and provisioned storage of the namespace so that its allocation can be shared out to the team that owns it. It shows what is allocated, not what was used.

This is the table of the [Showback report](report-showback.md). The report summarises this table in numbers.

## Where the rows come from

- **Rows:** one per object listed from `virtualmachines.kubevirt.io`, read with your own token. You need the right to list it.

## When the table is not known

A dash (`–`) is how an empty cell looks. It means one of two things: VirtLens could not find out the value (not known), or there is nothing to show (none). It is empty in a CSV file and a workbook, and it is never 0. Each column section says when its cell is a dash and which of the two it means. See [what a dash means](not-known.md). The whole table can also be not known, and then it shows one of these sentences:

- **The cluster does not serve it:** `virtualmachines.kubevirt.io` is not installed on this cluster (the cluster does not serve it), so there is nothing to list here.
- **Your rights do not allow listing it:** Not readable: your rights do not allow listing `virtualmachines.kubevirt.io`. The notice at the top of the page says which role would allow it.

With several clusters, a table read across them has a first column, **Cluster**: The cluster the row was read from: the name in the clusters file.

## Columns (part 1 of 2)

### Namespace

Opens the namespace's VMs in the VMs table.

- **Key:** `namespace`
- **Where the value comes from:** The namespace column of the VMs table; VMs are grouped by it.
- **When the cell is a dash:** Never. Every VM has a namespace, and a row exists only for a namespace that has a VM.
- **Type:** text that names an object of another table.
- **Opens:** the [Virtual machines](table-vms.md) table, filtered to rows whose Namespace equals the cell.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Namespace`.

### VMs

Every VM in the namespace, in any state.

- **Key:** `vms`
- **Where the value comes from:** Count of the rows of the VMs table in the namespace.
- **When the cell is a dash:** Never. It is a count of the VMs listed.
- **Type:** whole number.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `VMs`.

### Running VMs

VMs that are running, migrating or paused. Each holds its vCPUs and memory on a node.

- **Key:** `vmsRunning`
- **Where the value comes from:** Count of the VMs in the namespace whose status in the VMs table is Running, Migrating or Paused.
- **When the cell is a dash:** Never. It is a count, and a VM with no status is not counted.
- **Type:** whole number.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Running VMs`.

### vCPUs

The vCPUs of the VMs that hold an instance. A stopped VM holds none. Empty when one of them has no known vCPUs: a total that left one out would read as the whole.

- **Key:** `vcpus`
- **Where the value comes from:** Sum of the vCPUs column of the VMs table over the VMs of the namespace that are Running, Migrating or Paused.
- **When the cell is a dash:** A dash when one of those VMs has no known vCPUs; a total that left one out would read as the whole.
- **Type:** whole number.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `vCPUs`.

### VMs with no vCPU figure

How many VMs that hold an instance have no known vCPUs, which is why a namespace's vCPUs may be empty.

- **Key:** `vcpusUnknownVMs`
- **Where the value comes from:** Count of the VMs of the namespace that are Running, Migrating or Paused and have no value in the vCPUs column of the VMs table.
- **When the cell is a dash:** Never. It is a count, and 0 means every such VM has a figure.
- **Type:** whole number.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `VMs with no vCPU figure`.


## Columns (part 2 of 2)

### Memory

The guest memory of the VMs that hold an instance. Empty when one of them has no known memory.

- **Key:** `memory`
- **Where the value comes from:** Sum of the memory column of the VMs table over the VMs of the namespace that are Running, Migrating or Paused.
- **When the cell is a dash:** A dash when one of those VMs has no known memory.
- **Type:** size in bytes. The screen shows it in KiB, MiB or GiB; a CSV file and a workbook hold the number of bytes.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Memory (bytes)`.

### Provisioned storage

The provisioned storage of every VM in the namespace, as the VMs table works it out. Empty when any VM's is not known: a total that left one out would read as the whole.

- **Key:** `storage`
- **Where the value comes from:** Sum of the provisioned storage column of the VMs table over every VM of the namespace.
- **When the cell is a dash:** A dash when any VM of the namespace has no known provisioned storage.
- **Type:** size in bytes. The screen shows it in KiB, MiB or GiB; a CSV file and a workbook hold the number of bytes.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Provisioned storage (bytes)`.

### VMs with no storage figure

How many VMs' provisioned storage is not known, which is why a namespace's storage may be empty.

- **Key:** `storageUnknownVMs`
- **Where the value comes from:** Count of the VMs of the namespace with no value in the provisioned storage column of the VMs table.
- **When the cell is a dash:** Never. It is a count, and 0 means every VM has a figure.
- **Type:** whole number.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `VMs with no storage figure`.

### Console

Link to the namespace in the OpenShift web console. Empty when the console address could not be read.

- **Key:** `console`
- **Where the value comes from:** The web console address (Console `status.consoleURL`, an http or https address only) joined to the kind, namespace and name of the namespace.
- **When the cell is a dash:** When the console address cannot be read or is not an http or https address, or when the row stands for something that has no page in the console.
- **Type:** web address.
- **Filter:** none.
- **Sort:** no.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Console`.


## Next steps

- [Find a VirtLens table and read its columns and sources](reference-tables.md)
- [Read the showback report in VirtLens](report-showback.md)
- [Filter a VirtLens table with key:value search tokens](search-tokens.md)
- [Save, import and share a view of a VirtLens table](saved-views.md)
- [Find why VirtLens shows Not known or a dash in a cell](troubleshoot-not-known.md)
- [Export the VirtLens inventory to an Excel workbook](tutorial-export-workbook.md)
