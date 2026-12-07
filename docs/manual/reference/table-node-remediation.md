# Read the node failure handling table in VirtLens

One row per node health check (NodeHealthCheck or MachineHealthCheck), and one row per worker node that no check that acts is known to cover.

![Read a VirtLens table page: rows, columns and sources: a diagram of Table page, One table per kind of object, Column: source and dash rule, API server, Same columns in CSV and workbook, drawn inside Your browser, VirtLens, OpenShift cluster.](images/reference-tables.drawio.svg)

[Download the diagram](images/reference-tables.drawio.svg) to open and edit it in draw.io.

Bold labels show what a table page describes. Grey frames show the surrounding context.

1. A table lists one kind of object.
2. Each column states where its value comes from.
3. The screen, the CSV file and the workbook use the same columns.

This page is made from VirtLens's own registries, so it always matches the version that you run.

## Terms used in this page

- **Row**: one line of the table. The first section of this page says what a row is.
- **Key**: the short name of a column, such as `status`. A filter and a search token use it.
- **Dash**: how an empty cell looks (`–`). It means that the value is not known, or that there is nothing to show. It is never 0.
- **not known**: VirtLens could not find out the value, for example because your rights do not allow it to read the object. The cell or the table says why.
- **None**: there is nothing to show, for example a VM that has no backup.

One row per node health check (NodeHealthCheck or MachineHealthCheck), and one row per worker node that no check that acts is known to cover. It shows whether VMs would be recovered when a node fails. It judges configuration, not whether recovery would work.

## Where the rows come from

- **Rows:** made from results over several kinds of object, not from one list. Each column gives its own source.

## When the table is not known

A dash (`–`) is how an empty cell looks. It means one of two things: VirtLens could not find out the value (not known), or there is nothing to show (none). It is empty in a CSV file and a workbook, and it is never 0. Each column section says when its cell is a dash and which of the two it means. See [what a dash means](not-known.md). The whole table can also be not known, and then it shows one of these sentences:

- **Not built from one resource:** the table has no single resource that can be missing. Its note, when it has one, says what could not be read.

With several clusters, a table read across them has a first column, **Cluster**: The cluster the row was read from: the name in the clusters file.

## Columns (part 1 of 4)

### Kind

NodeHealthCheck or MachineHealthCheck: a check that decides a node or machine is unhealthy. Node: a worker that no NodeHealthCheck that acts is known to select; the State says whether it is not covered or not known.

- **Key:** `kind`
- **Where the value comes from:** The kind of the object the row is about: NodeHealthCheck, MachineHealthCheck, or Node for a worker that is not covered or not known to be covered.
- **When the cell is a dash:** Never. Every row is about one of those three kinds.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Kind`.

### Name

The check's name, or for a Node row the worker's name.

- **Key:** `name`
- **Where the value comes from:** The object's `metadata.name`: the check's name, or the node's name.
- **When the cell is a dash:** Never. Every object has a name.
- **Type:** text that names an object of another table.
- **Opens:** the table that lists the kind of object named in the Kind column, when a table lists that kind. A kind no table lists opens nothing. `DataVolume` opens [DataVolumes](table-data-volumes.md); `Node` opens [Nodes](table-nodes.md); `PersistentVolumeClaim` opens [PVCs](table-pvcs.md); `StorageClass` opens [Storage classes](table-storage-classes.md); `VirtualMachine` opens [Virtual machines](table-vms.md); `VirtualMachineSnapshot` opens [Snapshots](table-snapshots.md); `VolumeSnapshot` opens [Snapshots](table-snapshots.md); `VolumeSnapshotContent` opens [Orphaned snapshot contents](table-snapshot-contents.md).
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** searched as text, anywhere in the cell, ignoring case.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Name`.

### Namespace

Only a MachineHealthCheck is in a namespace.

- **Key:** `namespace`
- **Where the value comes from:** MachineHealthCheck `metadata.namespace`.
- **When the cell is a dash:** Always for a NodeHealthCheck and for a Node row, which have no namespace.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Namespace`.


## Columns (part 2 of 4)

### State

For a NodeHealthCheck, the phase its operator reports: Enabled and Remediating act; Paused and Disabled start no remediation. Empty when it reports none. A MachineHealthCheck reports no phase. For a Node: Not covered (every kind that could cover it was read and none selects it) or Not known (a kind was refused or never captured, or a MachineHealthCheck exists: its selector is over Machines, which VirtLens does not read). Only a check's phase is read: its minHealthy limit, an active storm (StormActive) and a check that is enabled but throttled are not modelled.

- **Key:** `state`
- **Where the value comes from:** The `status.phase` of a NodeHealthCheck. A MachineHealthCheck has none. For a Node row it is one of two words that VirtLens sets. Not covered: every kind that could cover the node was read, and no NodeHealthCheck in phase Enabled or Remediating selects it by its labels. Not known: a kind was refused or not captured, a selector cannot be read, a selecting check reports no phase, or a MachineHealthCheck exists, because its selector is over Machines, which VirtLens does not read. A worker that is covered has no row.
- **When the cell is a dash:** A dash for a NodeHealthCheck that reports no phase, and for every MachineHealthCheck. A Node row shows the words Not known, never a dash.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `State`.

### Selector

The label selector the check applies. A NodeHealthCheck selects nodes; with no selector it selects every node. A MachineHealthCheck selects Machines.

- **Key:** `selector`
- **Where the value comes from:** `spec.selector` of the check (matchLabels and matchExpressions), written as text. An empty selector is shown as the words all nodes.
- **When the cell is a dash:** For a Node row.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Selector`.

### Workers selected

Worker nodes whose labels match a NodeHealthCheck's selector. Empty for a MachineHealthCheck, whose Machines VirtLens does not read.

- **Key:** `workers`
- **Where the value comes from:** Rule: the number of worker nodes whose labels match the NodeHealthCheck's `spec.selector`. A selector with an operator VirtLens does not know counts as matching none.
- **When the cell is a dash:** For a MachineHealthCheck, whose selector is over Machines that VirtLens does not read, and for a Node row. A NodeHealthCheck that selects no worker shows 0.
- **Type:** whole number.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Workers selected`.

### Workers

The workers counted in Workers selected.

- **Key:** `workerNames`
- **Where the value comes from:** The names of the workers counted in Workers selected, joined with commas.
- **When the cell is a dash:** For a MachineHealthCheck and a Node row, and for a NodeHealthCheck that selects no worker.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Workers`.


## Columns (part 3 of 4)

### VMs running

VMs running now on the workers selected, or on the worker. Empty when the VMs or their instances could not be read.

- **Key:** `vms`
- **Where the value comes from:** Rule: the number of VMs whose VirtualMachineInstance `status.nodeName` is one of the selected workers; for a Node row, the number on that worker.
- **When the cell is a dash:** When the VirtualMachines or the VirtualMachineInstances were not read in full (not served, refused, or not captured in the bundle), and for a MachineHealthCheck.
- **Type:** whole number.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `VMs running`.

### Unhealthy when

The node conditions and how long each must last before the node is called unhealthy, as the check says them.

- **Key:** `unhealthy`
- **Where the value comes from:** The check's `spec.unhealthyConditions`, each as type=status for duration (a MachineHealthCheck uses its timeout).
- **When the cell is a dash:** When the check lists no unhealthy conditions, and for a Node row.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Unhealthy when`.

### Threshold

min healthy: remediation is allowed only while at least that many selected nodes are healthy. max unhealthy: only while no more than that many are not. Empty when the check sets neither.

- **Key:** `threshold`
- **Where the value comes from:** The check's `spec.minHealthy` and `spec.maxUnhealthy`, each shown as min healthy or max unhealthy with its value.
- **When the cell is a dash:** When the check sets neither, and for a Node row.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Threshold`.

### Remediator

The kind of template the check creates its remediation from (SelfNodeRemediationTemplate, FenceAgentsRemediationTemplate, or another provider's). An escalating check lists them in the order it tries them.

- **Key:** `remediator`
- **Where the value comes from:** The kind of `spec.remediationTemplate`. For a check with `spec.escalatingRemediations`, the kind of each step's remediationTemplate, in the order of the steps, joined with the words then.
- **When the cell is a dash:** When the check names no template, and for a Node row.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Remediator`.

### Nodes observed

From the check's status.

- **Key:** `observed`
- **Where the value comes from:** NodeHealthCheck `status.observedNodes`.
- **When the cell is a dash:** When the check's status has no observedNodes, and always for a MachineHealthCheck and a Node row.
- **Type:** whole number.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Nodes observed`.


## Columns (part 4 of 4)

### Nodes healthy

From the check's status.

- **Key:** `healthy`
- **Where the value comes from:** NodeHealthCheck `status.healthyNodes`.
- **When the cell is a dash:** When the check's status has no healthyNodes, and always for a MachineHealthCheck and a Node row.
- **Type:** whole number.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Nodes healthy`.

### Remediating now

Nodes the check is remediating at this moment (its status lists a remediation for them).

- **Key:** `remediating`
- **Where the value comes from:** Rule: the number of entries of the NodeHealthCheck's `status.unhealthyNodes` that list at least one remediation.
- **When the cell is a dash:** For a MachineHealthCheck and a Node row.
- **Type:** whole number.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Remediating now`.

### Reason

For a check that is not acting, what its operator says. For a Node, why it is not covered or not known.

- **Key:** `reason`
- **Where the value comes from:** For a NodeHealthCheck that is not Enabled or Remediating, the message of its Disabled condition when that is true, otherwise `status.reason`. For a Node row, a sentence VirtLens writes from the coverage rule in State, naming what was or was not selected or read.
- **When the cell is a dash:** For a check that is acting, for a MachineHealthCheck, and when the operator gives no reason.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Reason`.

### Console

Link to the health check or node in the OpenShift web console. Empty when the console address could not be read.

- **Key:** `console`
- **Where the value comes from:** The web console address (Console `status.consoleURL`, an http or https address only) joined to the kind, namespace and name of the health check or node.
- **When the cell is a dash:** When the console address cannot be read or is not an http or https address, or when the row stands for something that has no page in the console.
- **Type:** web address.
- **Filter:** none.
- **Sort:** no.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Console`.


## Next steps

- [Find a VirtLens table and read its columns and sources](reference-tables.md)
- [Filter a VirtLens table with key:value search tokens](search-tokens.md)
- [Save, import and share a view of a VirtLens table](saved-views.md)
- [Find why VirtLens shows Not known or a dash in a cell](troubleshoot-not-known.md)
- [Export the VirtLens inventory to an Excel workbook](tutorial-export-workbook.md)
