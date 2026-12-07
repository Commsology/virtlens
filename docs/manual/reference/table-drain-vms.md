# Read the what a drain does to each VM table in VirtLens

One row is one running VM instance (a VirtualMachineInstance on a node that has not finished). This page describes all 10 columns. Each column names its source.

![Read a VirtLens table page: rows, columns and sources: a diagram of Table page, One table per kind of object, Column: source and dash rule, API server, Same columns in CSV and workbook, drawn inside Your browser, VirtLens, OpenShift cluster.](images/reference-tables.drawio.svg)

[Download the diagram](images/reference-tables.drawio.svg) to open and edit it in draw.io.

Bold labels show what a table page describes. Grey frames show the surrounding context.

1. A table lists one kind of object.
2. Each column states where its value comes from.
3. The screen, the CSV file and the workbook use the same columns.

This page is made from VirtLens's own registries, so it always matches the version that you run.

## Terms used in this page

- **Row**: one line of the table. The first section of this page says what a row is.
- **Resource**: a kind of Kubernetes object, named by its plural name and API group, such as `virtualmachineinstances.kubevirt.io`. VirtLens lists it with your own token.
- **Key**: the short name of a column, such as `status`. A filter and a search token use it.
- **Dash**: how an empty cell looks (`–`). It means that the value is not known, or that there is nothing to show. It is never 0.
- **not known**: VirtLens could not find out the value, for example because your rights do not allow it to read the object. The cell or the table says why.
- **None**: there is nothing to show, for example a VM that has no backup.

One row is one running VM instance (a VirtualMachineInstance on a node that has not finished). The table says what a drain of its node would do to it and why, and it lists the facts the answer rests on.

This is a second table of the [Node drain readiness report](report-drain.md).

## Where the rows come from

- **Rows:** one per object listed from `virtualmachineinstances.kubevirt.io`, read with your own token. You need the right to list it.

## When the table is not known

A dash (`–`) is how an empty cell looks. It means one of two things: VirtLens could not find out the value (not known), or there is nothing to show (none). It is empty in a CSV file and a workbook, and it is never 0. Each column section says when its cell is a dash and which of the two it means. See [what a dash means](not-known.md). The whole table can also be not known, and then it shows one of these sentences:

- **The cluster does not serve it:** `virtualmachineinstances.kubevirt.io` is not installed on this cluster (the cluster does not serve it), so there is nothing to list here.
- **Your rights do not allow listing it:** Not readable: your rights do not allow listing `virtualmachineinstances.kubevirt.io`. The notice at the top of the page says which role would allow it.

With several clusters, a table read across them has a first column, **Cluster**: The cluster the row was read from: the name in the clusters file.

## Columns (part 1 of 2)

### VM

Opens the VM in the VMs table.

- **Key:** `vm`
- **Where the value comes from:** `metadata.name` of the VirtualMachineInstance.
- **When the cell is a dash:** Never. Every instance has a name.
- **Type:** text that names an object of another table.
- **Opens:** the [Virtual machines](table-vms.md) table, filtered to rows whose VM equals the cell.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `VM`.

### Namespace

The namespace the VM is in.

- **Key:** `namespace`
- **Where the value comes from:** `metadata.namespace` of the VirtualMachineInstance.
- **When the cell is a dash:** Never. Every instance has a namespace.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Namespace`.

### Node

Opens the node in the Nodes table.

- **Key:** `node`
- **Where the value comes from:** `status.nodeName` of the VirtualMachineInstance. Instances with no node are not listed.
- **When the cell is a dash:** Never. A row is made only for an instance that has a node.
- **Type:** text that names an object of another table.
- **Opens:** the [Nodes](table-nodes.md) table, filtered to rows whose Node equals the cell.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Node`.

### On drain

Migrates, Shuts down, Blocks the drain, or Not known.

- **Key:** `outcome`
- **Where the value comes from:** Rule: the instance's eviction strategy and LiveMigratable condition give Migrates, Shuts down, Blocks the drain or Not known.
- **When the cell is a dash:** Never. When the answer cannot be reached the word is Not known, not an empty cell.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `On drain`.

### Reason

Why, in the cluster's own words where it gave a reason the instance cannot be live-migrated.

- **Key:** `reason`
- **Where the value comes from:** A sentence the report writes from the eviction strategy and, when the instance cannot be live-migrated, the message or reason of its LiveMigratable condition.
- **When the cell is a dash:** Never. Every outcome has a sentence.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Reason`.


## Columns (part 2 of 2)

### Eviction strategy

The instance's eviction strategy; when the VM set none, the cluster default already in the instance.

- **Key:** `eviction`
- **Where the value comes from:** `spec.evictionStrategy` of the VirtualMachineInstance; else `spec.template.spec.evictionStrategy` of its VirtualMachine; else `spec.configuration.evictionStrategy` of the KubeVirt object.
- **When the cell is a dash:** A dash when none of the three sets one.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Eviction strategy`.

### Live-migratable

The instance's LiveMigratable condition.

- **Key:** `liveMigratable`
- **Where the value comes from:** The status of the LiveMigratable condition in `status.conditions` of the VirtualMachineInstance: Yes for True, No for False.
- **When the cell is a dash:** A dash when the instance reports no such condition, or the condition has any other status.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Live-migratable`.

### vCPUs

The vCPUs the instance has.

- **Key:** `vcpus`
- **Where the value comes from:** `status.currentCPUTopology` of the VirtualMachineInstance, else its `spec.domain.cpu`, else its CPU request.
- **When the cell is a dash:** A dash when the instance's vCPUs or its memory cannot be worked out; both are then empty.
- **Type:** whole number.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `vCPUs`.

### Memory

The memory the instance has.

- **Key:** `memory`
- **Where the value comes from:** `status.memory.guestCurrent` of the VirtualMachineInstance, else its `spec.domain.memory.guest`, else its memory request.
- **When the cell is a dash:** A dash when the instance's vCPUs or its memory cannot be worked out; both are then empty.
- **Type:** size in bytes. The screen shows it in KiB, MiB or GiB; a CSV file and a workbook hold the number of bytes.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Memory (bytes)`.

### Console

Link to the VM in the OpenShift web console. Empty when the console address could not be read.

- **Key:** `console`
- **Where the value comes from:** The web console address (Console `status.consoleURL`, an http or https address only) joined to the kind, namespace and name of the VM.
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
