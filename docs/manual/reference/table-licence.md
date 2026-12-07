# Read the licence counts table in VirtLens: every column

One row is one node. It is a count only and makes no statement about licences needed. This page describes all 12 columns. Each column names its source.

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

One row is one node. The table counts the physical cores of the node and the VMs placed on it, with the Windows and Red Hat Enterprise Linux guests, as the numbers a licence count starts from. It is a count only and makes no statement about licences needed.

This is the table of the [Licence counts report](report-licence.md). The report summarises this table in numbers.

## Where the rows come from

- **Rows:** one per object listed from `nodes`, read with your own token. You need the right to list it.
- **Better with:** `virtualmachines.kubevirt.io`. Without the right to list it, the table is partly shown: the VM counts show –.

## When the table is not known

A dash (`–`) is how an empty cell looks. It means one of two things: VirtLens could not find out the value (not known), or there is nothing to show (none). It is empty in a CSV file and a workbook, and it is never 0. Each column section says when its cell is a dash and which of the two it means. See [what a dash means](not-known.md). The whole table can also be not known, and then it shows one of these sentences:

- **The cluster does not serve it:** nodes is not installed on this cluster (the cluster does not serve it), so there is nothing to list here.
- **Your rights do not allow listing it:** Not readable: your rights do not allow listing nodes. The notice at the top of the page says which role would allow it.

With several clusters, a table read across them has a first column, **Cluster**: The cluster the row was read from: the name in the clusters file.

### When your rights do not allow listing `virtualmachines.kubevirt.io`

Partly shown: your rights do not allow listing `virtualmachines.kubevirt.io`, so the VM counts show –. The notice at the top of the page says which role would allow it.

## Columns (part 1 of 3)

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

### Sockets

Physical CPU sockets. No source VirtLens may use gives this number, so it is not known on any node.

- **Key:** `sockets`
- **Where the value comes from:** The sockets column of the Nodes table. No source VirtLens may use gives a socket count, so the Nodes table leaves it empty.
- **When the cell is a dash:** Always empty (shown as a dash): the socket count is not known on any node.
- **Type:** whole number.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Sockets`.

### Physical cores

Physical cores on the whole node, as the Nodes table works them out: only for a bare metal profile whose name gives its logical processors, when the node says whether hyper-threading is on. Otherwise not known.

- **Key:** `cores`
- **Where the value comes from:** The cores column of the Nodes table: for a bare metal profile whose name gives its logical processors, with the node's hyper-threading label (`feature.node.kubernetes.io/cpu-hardware_multithreading`) saying whether hyper-threading is on.
- **When the cell is a dash:** A dash when the node is not a bare metal profile that gives its logical processors, or when the node carries no hyper-threading label.
- **Type:** whole number.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Physical cores`.

### Hyper-threading

The node's own hyper-threading label. Empty when the node carries none.

- **Key:** `hyperthreading`
- **Where the value comes from:** The label `feature.node.kubernetes.io/cpu-hardware_multithreading` of the Node: Yes for true, No for false.
- **When the cell is a dash:** A dash when the node carries no such label, or a value other than true or false.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Hyper-threading`.

### VMs

VMs with a running instance on the node. Counts the VMs placed on the node that you can read.

- **Key:** `vms`
- **Where the value comes from:** Count of the rows of the VMs table whose node column is this node (VMs with a running instance on it).
- **When the cell is a dash:** A dash when the VMs could not be read: the user's rights do not allow listing them, or the cluster does not serve them. A count of 0 then would read as no VMs.
- **Type:** whole number.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `VMs`.


## Columns (part 2 of 3)

### vCPUs

Their vCPUs. Counts the VMs placed on the node that you can read. Not known when any of them has no known vCPUs: a total that left one out would read as the whole.

- **Key:** `vcpus`
- **Where the value comes from:** Sum of the vCPUs column of the VMs table over those VMs.
- **When the cell is a dash:** A dash when the VMs could not be read, or when one of those VMs has no known vCPUs.
- **Type:** whole number.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `vCPUs`.

### Windows VMs

VMs whose guest OS is Windows, from the guest agent or else the VM's OS annotation. Counts the VMs placed on the node that you can read.

- **Key:** `windowsVMs`
- **Where the value comes from:** Count of those VMs whose guest OS in the VMs table is Windows: the guest agent's prettyName contains windows, or the VM's OS annotation or preference name starts with win or windows followed by a digit or 2k.
- **When the cell is a dash:** A dash when the VMs could not be read: the user's rights do not allow listing them, or the cluster does not serve them. A count of 0 then would read as no VMs.
- **Type:** whole number.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Windows VMs`.

### Windows vCPUs

The vCPUs of those VMs. Counts the VMs placed on the node that you can read. Not known when any of them has no known vCPUs.

- **Key:** `windowsVCPUs`
- **Where the value comes from:** Sum of the vCPUs column of the VMs table over those Windows VMs.
- **When the cell is a dash:** A dash when the VMs could not be read, or when one of the Windows VMs has no known vCPUs.
- **Type:** whole number.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Windows vCPUs`.

### RHEL guests

VMs whose guest OS is Red Hat Enterprise Linux. Counts the VMs placed on the node that you can read.

- **Key:** `rhelVMs`
- **Where the value comes from:** Count of those VMs whose guest OS in the VMs table is Red Hat Enterprise Linux: the name contains red hat enterprise linux or starts with rhel.
- **When the cell is a dash:** A dash when the VMs could not be read: the user's rights do not allow listing them, or the cluster does not serve them. A count of 0 then would read as no VMs.
- **Type:** whole number.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `RHEL guests`.


## Columns (part 3 of 3)

### VMs with no vCPU figure

How many of the VMs on the node have no known vCPUs, which is why the vCPU columns may be empty. Counts the VMs placed on the node that you can read.

- **Key:** `vcpusUnknownVMs`
- **Where the value comes from:** Count of those VMs with no value in the vCPUs column of the VMs table.
- **When the cell is a dash:** A dash when the VMs could not be read: the user's rights do not allow listing them, or the cluster does not serve them. A count of 0 then would read as no VMs.
- **Type:** whole number.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `VMs with no vCPU figure`.

### VMs with no guest OS

How many of the VMs on the node have no known guest OS. They are in neither the Windows nor the RHEL count, and may be either. Counts the VMs placed on the node that you can read.

- **Key:** `osUnknownVMs`
- **Where the value comes from:** Count of those VMs with no value in the guest OS column of the VMs table (no guest agent name, no annotation, no preference).
- **When the cell is a dash:** A dash when the VMs could not be read: the user's rights do not allow listing them, or the cluster does not serve them. A count of 0 then would read as no VMs.
- **Type:** whole number.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `VMs with no guest OS`.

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
- [Read the licence counts report in VirtLens](report-licence.md)
- [Filter a VirtLens table with key:value search tokens](search-tokens.md)
- [Save, import and share a view of a VirtLens table](saved-views.md)
- [Find why VirtLens shows Not known or a dash in a cell](troubleshoot-not-known.md)
- [Export the VirtLens inventory to an Excel workbook](tutorial-export-workbook.md)
