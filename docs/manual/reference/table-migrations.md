# Read the live migrations table in VirtLens: every column

One row per VirtualMachineInstanceMigration, the object KubeVirt makes to move a running VM to another node. This page describes all 17 columns.

![Read a VirtLens table page: rows, columns and sources: a diagram of Table page, One table per kind of object, Column: source and dash rule, API server, Same columns in CSV and workbook, drawn inside Your browser, VirtLens, OpenShift cluster.](images/reference-tables.drawio.svg)

[Download the diagram](images/reference-tables.drawio.svg) to open and edit it in draw.io.

Bold labels show what a table page describes. Grey frames show the surrounding context.

1. A table lists one kind of object.
2. Each column states where its value comes from.
3. The screen, the CSV file and the workbook use the same columns.

This page is made from VirtLens's own registries, so it always matches the version that you run.

## Terms used in this page

- **Row**: one line of the table. The first section of this page says what a row is.
- **Resource**: a kind of Kubernetes object, named by its plural name and API group, such as `virtualmachineinstancemigrations.kubevirt.io`. VirtLens lists it with your own token.
- **Key**: the short name of a column, such as `status`. A filter and a search token use it.
- **Dash**: how an empty cell looks (`–`). It means that the value is not known, or that there is nothing to show. It is never 0.
- **not known**: VirtLens could not find out the value, for example because your rights do not allow it to read the object. The cell or the table says why.
- **None**: there is nothing to show, for example a VM that has no backup.
- **RVTools layout**: a workbook layout that tools built for RVTools can read. It is an export option, and the page names the RVTools sheet and heading of each value.

One row per VirtualMachineInstanceMigration, the object KubeVirt makes to move a running VM to another node. It shows how each migration went and how often the migrations of its VM fail.

## Where the rows come from

- **Rows:** one per object listed from `virtualmachineinstancemigrations.kubevirt.io`, read with your own token. You need the right to list it.
- **RVTools layout:** the rows are written to the RVTools sheet `vMigration`.

## When the table is not known

A dash (`–`) is how an empty cell looks. It means one of two things: VirtLens could not find out the value (not known), or there is nothing to show (none). It is empty in a CSV file and a workbook, and it is never 0. Each column section says when its cell is a dash and which of the two it means. See [what a dash means](not-known.md). The whole table can also be not known, and then it shows one of these sentences:

- **The cluster does not serve it:** `virtualmachineinstancemigrations.kubevirt.io` is not installed on this cluster (the cluster does not serve it), so there is nothing to list here.
- **Your rights do not allow listing it:** Not readable: your rights do not allow listing `virtualmachineinstancemigrations.kubevirt.io`. The notice at the top of the page says which role would allow it.

With several clusters, a table read across them has a first column, **Cluster**: The cluster the row was read from: the name in the clusters file.

## Columns (part 1 of 4)

### VM

The VM the migration moves. Opens the VM's page.

- **Key:** `vm`
- **Where the value comes from:** `spec.vmiName` of the VirtualMachineInstanceMigration, which is the name of the VM's instance and of the VM.
- **When the cell is a dash:** Not known when the migration names no instance.
- **Type:** text that names an object of another table.
- **Opens:** the [Virtual machines](table-vms.md) table, filtered to rows whose VM equals the cell.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `VM`.

### Namespace

The namespace of the migration.

- **Key:** `namespace`
- **Where the value comes from:** `metadata.namespace` of the migration.
- **When the cell is a dash:** Never. A migration is always in a namespace.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** searched as text, anywhere in the cell, ignoring case.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Namespace`.

### Migration

The name of the migration object.

- **Key:** `name`
- **Where the value comes from:** `metadata.name` of the migration.
- **When the cell is a dash:** Never. Every object has a name.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** searched as text, anywhere in the cell, ignoring case.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Migration`.

### Phase

Pending, Scheduling, Scheduled, PreparingTarget, TargetReady, Running, Succeeded or Failed.

- **Key:** `phase`
- **Where the value comes from:** `status.phase` of the migration.
- **When the cell is a dash:** Not known when the migration has no phase yet.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Phase`.

### Source node

The node the VM ran on. Empty when the migration never got as far as a node.

- **Key:** `sourceNode`
- **Where the value comes from:** `status.migrationState.sourceNode` of the migration.
- **When the cell is a dash:** Not known until the migration reports a source node.
- **Type:** text that names an object of another table.
- **Opens:** the [Nodes](table-nodes.md) table, filtered to rows whose Node equals the cell.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Source node`.

### Target node

The node the VM was moved to. Empty when none was chosen.

- **Key:** `targetNode`
- **Where the value comes from:** `status.migrationState.targetNode` of the migration.
- **When the cell is a dash:** Not known until a target node is chosen.
- **Type:** text that names an object of another table.
- **Opens:** the [Nodes](table-nodes.md) table, filtered to rows whose Node equals the cell.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Target node`.


## Columns (part 2 of 4)

### Start

When the migration started on the source node; else when it first changed phase; else when the object was created.

- **Key:** `start`
- **Where the value comes from:** `status.migrationState.startTimestamp`; if it is missing, the earliest time in `status.phaseTransitionTimestamps`; if that is missing too, `metadata.creationTimestamp`.
- **When the cell is a dash:** Not known when none of the three is a valid time.
- **Type:** date and time.
- **Filter:** none.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Start`.

### End

When it ended. Empty while it runs.

- **Key:** `end`
- **Where the value comes from:** `status.migrationState.endTimestamp`; if it is missing, the last phaseTransitionTimestamp whose phase is Succeeded or Failed.
- **When the cell is a dash:** Not known while the migration runs, or when neither is a valid time.
- **Type:** date and time.
- **Filter:** none.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `End`.

### Duration

End minus the start the source node reported. Empty while it runs, and for a migration that never began on a source node: its Start then includes queued time.

- **Key:** `duration`
- **Where the value comes from:** Worked out by VirtLens: End minus Start, in whole seconds. Only when Start is the source node's own start time.
- **When the cell is a dash:** Not known while the migration runs, when End is before Start, and when Start was taken from a phase change or from creation, because that time includes the time spent waiting.
- **Type:** length of time in seconds.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Duration (seconds)`.

### Start taken from

Source node: the source reported when the migration began. First phase change or creation: it never reported one, so Start includes the time it waited and Duration is not known.

- **Key:** `startBasis`
- **Where the value comes from:** Says which of the three sources gave Start: the source node, the first phase change or creation.
- **When the cell is a dash:** Not known when Start is not known.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Start taken from`.

### Mode

PreCopy or PostCopy, as the source reports it.

- **Key:** `mode`
- **Where the value comes from:** `status.migrationState.mode` of the migration.
- **When the cell is a dash:** Not known until the source reports a mode.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Mode`.


## Columns (part 3 of 4)

### Reason

Evacuation (a drain), Workload update (an operator upgrade) or Manual (virtctl or the console), from the annotations and generated names KubeVirt's own controllers and API use. Empty for any other migration: the cause is not known.

- **Key:** `reason`
- **Where the value comes from:** Worked out by VirtLens from the migration's own name and annotations. The annotation `kubevirt.io/evacuationMigration` or the name prefix kubevirt-evacuation- gives Evacuation. The annotation `kubevirt.io/workloadUpdateMigration` or the prefix kubevirt-workload-update- gives Workload update. The prefix kubevirt-migrate-vm- gives Manual.
- **When the cell is a dash:** Not known for any other migration (made by hand, by MTV or by another controller), because the cause is then not recorded.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Reason`.

### Failure reason

What the source said when the migration failed, with addresses replaced. Empty when it did not fail or the cluster recorded no reason.

- **Key:** `failureReason`
- **Where the value comes from:** `status.migrationState.failureReason` of the migration, read only when the phase is Failed or `migrationState.failed` is true. IP and MAC addresses in it are replaced.
- **When the cell is a dash:** Not known when the migration did not fail, or when the cluster recorded no reason.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Failure reason`.

### VM failures

How many migrations of this VM failed, among those the cluster still holds. A VM that fails again and again shows the same number on every row.

- **Key:** `failures`
- **Where the value comes from:** Worked out by VirtLens: the number of migrations in the same namespace with the same `spec.vmiName` that failed (phase Failed or `migrationState.failed` true), among the migrations the cluster still holds.
- **When the cell is a dash:** Not known when the migration names no instance.
- **Type:** whole number.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `VM failures`.

### VM attempts

How many migrations of this VM the cluster still holds.

- **Key:** `attempts`
- **Where the value comes from:** Worked out by VirtLens: the number of migrations in the same namespace with the same `spec.vmiName` that the cluster still holds.
- **When the cell is a dash:** Not known when the migration names no instance.
- **Type:** whole number.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `VM attempts`.


## Columns (part 4 of 4)

### Cross-cluster

Yes when the migration sends the VM to, or receives it from, another cluster.

- **Key:** `crossCluster`
- **Where the value comes from:** Yes when `spec.sendTo` or `spec.receive` is set on the migration, otherwise No.
- **When the cell is a dash:** Never. A migration without those fields is shown as No.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Cross-cluster`.

### Console

Link to the live migration in the OpenShift web console. Empty when the console address could not be read.

- **Key:** `console`
- **Where the value comes from:** The web console address (Console `status.consoleURL`, an http or https address only) joined to the kind, namespace and name of the live migration.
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
