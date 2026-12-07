# Read the activity table in VirtLens: columns and sources

One row per thing that happened to a VM: its creation, a start, a stop or crash, a live migration, a snapshot, a restore, or a cluster event.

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

One row per thing that happened to a VM: its creation, a start, a stop or crash, a live migration, a snapshot, a restore, or a cluster event. It is newest first, and it answers what happened to a VM and, where the cluster shows it, what caused it.

## Where the rows come from

- **Rows:** one per object listed from `virtualmachines.kubevirt.io`, read with your own token. You need the right to list it.

## When the table is not known

A dash (`–`) is how an empty cell looks. It means one of two things: VirtLens could not find out the value (not known), or there is nothing to show (none). It is empty in a CSV file and a workbook, and it is never 0. Each column section says when its cell is a dash and which of the two it means. See [what a dash means](not-known.md). The whole table can also be not known, and then it shows one of these sentences:

- **The cluster does not serve it:** `virtualmachines.kubevirt.io` is not installed on this cluster (the cluster does not serve it), so there is nothing to list here.
- **Your rights do not allow listing it:** Not readable: your rights do not allow listing `virtualmachines.kubevirt.io`. The notice at the top of the page says which role would allow it.

With several clusters, a table read across them has a first column, **Cluster**: The cluster the row was read from: the name in the clusters file.

## Columns (part 1 of 5)

### Time

When it happened, in your browser's time zone. Empty when the object records no time.

- **Key:** `time`
- **Where the value comes from:** The time of the thing. Created: `metadata.creationTimestamp` of the VM. Stopped from the VM: lastTransitionTime of its Ready condition when that is False. Started and Stopped or Crashed from the instance: the time of the Running, Succeeded or Failed entry in `status.phaseTransitionTimestamps` of the VMI; for a start that did not reach Running, the earliest of those entries, or the VMI's `metadata.creationTimestamp`. Migration: the start time of the row in the migrations table. Snapshot: the created time of the row in the snapshots table. Restore: `status.restoreTime` of the VM restore when it is complete, else its `metadata.creationTimestamp`. Event: the time of the row in the events table.
- **When the cell is a dash:** Not known when the object records no valid time, for example a VM that is Stopped with no Ready condition that is False, or an event with no time. The row is then listed after the rows that have a time.
- **Type:** date and time.
- **Filter:** none.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Time`.

### Task

Created, Started, Restarted, Stopped, Crashed, Migration, Snapshot, Restore, or Event for a cluster event with no more specific name.

- **Key:** `task`
- **Where the value comes from:** Worked out from the source row. VM: Created, or Stopped. VM instance: Started, Stopped or Crashed. Live migration: Migration. VM snapshot or volume snapshot: Snapshot. VM restore: Restore. Event: the task the reason means for the kind of object (for example SuccessfulCreate on a VM is Started), or Event when the table has no word for the reason. A start that follows a crash within ten minutes is Restarted when the VM's run strategy is Always or RerunOnFailure.
- **When the cell is a dash:** Never. Every row is given a task when it is made, and Event is the fallback.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Task`.


## Columns (part 2 of 5)

### Outcome

Succeeded, Failed, In progress, Not complete, Refused (the cluster said it would not) or Warning. Empty when the record does not say.

- **Key:** `outcome`
- **Where the value comes from:** VM instance start: Succeeded when the VMI reached Running, Failed when its phase is Failed or Succeeded without reaching Running, else In progress. Live migration: from the migration phase (Succeeded, Failed, or In progress); a migration with a failure reason is Failed. Snapshot: Failed when it has an error or its phase is Failed, Succeeded when it is Ready, else In progress. Restore: Succeeded when `status.complete` is true, Failed when its Ready condition is False with a reason that holds "fail", else Not complete. Event: Warning for a Warning event, or the outcome the reason means (for example FailedCreate on a VM is Failed, UnauthorizedDataVolumeCreate is Refused).
- **When the cell is a dash:** Not known for a VM's creation, a stop read from the VM or the instance, a migration with no phase that did not fail, and an event whose reason has no outcome and is not a Warning. It means the record does not say.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Outcome`.

### VM

The VM it happened to. Opens the VM's page.

- **Key:** `vm`
- **Where the value comes from:** The name of the VM (`metadata.name`) the row is about. Every row is built for one VM; events, migrations and snapshots are matched to the VM by the vm cell of their own table.
- **When the cell is a dash:** Never. A row is only built for a VM that is in the snapshot, and it takes that VM's name.
- **Type:** text that names an object of another table.
- **Opens:** the [Virtual machines](table-vms.md) table, filtered to rows whose VM equals the cell.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `VM`.

### Namespace

The namespace of the VM.

- **Key:** `namespace`
- **Where the value comes from:** The namespace (`metadata.namespace`) of the VM the row is about.
- **When the cell is a dash:** Never. A row is only built for a VM that is in the snapshot, and every VM has a namespace.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Namespace`.


## Columns (part 3 of 5)

### Who

The cluster, when KubeVirt's own code shows it did this on its own (a drain, an automated update, a restart after a crash). A person's name comes from the cluster's audit log, which VirtLens reads on the VM's page and not for this table; a request made on behalf of a user is credited to the user. Empty when it is not known. The Basis column says how each is known, or why not.

- **Key:** `initiator`
- **Where the value comes from:** Set only where the cluster proves who did it. The cluster: a live migration whose reason is Evacuation or Workload update, an event that KubeVirt's workload updater raised (SuccessfulEvict, FailedEvict), or a start renamed Restarted after a crash. MTV plan \<name\> or MTV: a VM that carries the plan and vmID labels. A person's name or a service account would come from the audit log, which this table does not read, so it is empty in this table.
- **When the cell is a dash:** Not known when nothing on the objects or events shows who did it. This is most rows. The table does not read the audit log, so a person is never named here. The Basis column says why.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Who`.

### Detail

What happened. For a failed migration, how far it got; for an event, what the cluster said, with addresses replaced.

- **Key:** `detail`
- **Where the value comes from:** Created: where the VM came from (the source of the row in the vms table), or Created; or Imported by MTV plan \<name\>. Stopped, Started and Crashed from the VM or the instance: a fixed sentence about what the object records. Migration: the source node and target node, or how far a failed migration got and what the source said. Snapshot and Restore: the name of the snapshot, with the error or whether it is ready. Event: the message of the event, or its reason and message.
- **When the cell is a dash:** Not known for a migration that has no phase and did not fail, for a start or a stop read from an instance that reached Running or ended normally with no detail to give, and for an event with neither a reason nor a message.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Detail`.


## Columns (part 4 of 5)

### Took

For the current run's start, the time from the instance being created to its running. For a migration, the time from when the source node began to when it ended. Empty for anything else, and for a start of an earlier run.

- **Key:** `took`
- **Where the value comes from:** For a Started row from a VM instance that reached Running: the seconds from the earliest entry of `status.phaseTransitionTimestamps` of the VMI to its Running entry. For a Migration row: the duration of the row in the migrations table.
- **When the cell is a dash:** Not known for every other row, for a start that did not reach Running, and for a migration with no duration. A start of an earlier run is not known, because only the current instance exists.
- **Type:** length of time in seconds.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Took (seconds)`.

### Basis

How the Who column is known, or why it is not.

- **Key:** `basis`
- **Where the value comes from:** A sentence made when the row is built. It says how the Who column is known, or why it is not: the rule that proved the cluster did it, the MTV labels, or the reason no name is known. Where no name is known, the reason says that the table does not read the audit log.
- **When the cell is a dash:** Never. Every row is given a basis, and a row with no known name carries the reason.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Basis`.

### Client

What made the request, from the audit log: Browser, Command line (oc, kubectl or virtctl), Other program or Not recorded. Empty when no audit log entry was found.

- **Key:** `client`
- **Where the value comes from:** Taken from the audit log entry that names the request: Browser, Command line, Other program or Not recorded. This table does not read the audit log, so it takes nothing from it.
- **When the cell is a dash:** Not known for every row of this table, because the table does not read the audit log. The VM page reads it, and shows the client there.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Client`.


## Columns (part 5 of 5)

### Audit ID

The audit ID of the request, which finds the record in the log store even after the object is gone. Empty when no audit log entry was found.

- **Key:** `auditId`
- **Where the value comes from:** The audit ID of the audit log entry that names the request. This table does not read the audit log, so it takes nothing from it.
- **When the cell is a dash:** Not known for every row of this table, because the table does not read the audit log. The VM page reads it, and shows the ID there.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Audit ID`.

### Read from

VM, Instance, Migration, Snapshot, Restore, Event or Audit log; a row two of them record reads "X and Event". Pod event is a Normal event about the VM's launcher pod (a volume mount, an image pull, a container start), which the VM page hides unless asked.

- **Key:** `source`
- **Where the value comes from:** Set when the row is made, from the kind it was read from: VM, Instance, Migration, Snapshot or Restore. An event is Event, or Pod event when it is a Normal event about a launcher pod. An event that records the same thing as an object row is folded into it, and the row then reads "X and Event". On the VM page an audit log entry that is folded in adds Audit log.
- **When the cell is a dash:** Never. Every row is made from a named kind.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Read from`.


## Next steps

- [Find a VirtLens table and read its columns and sources](reference-tables.md)
- [Filter a VirtLens table with key:value search tokens](search-tokens.md)
- [Save, import and share a view of a VirtLens table](saved-views.md)
- [Find why VirtLens shows Not known or a dash in a cell](troubleshoot-not-known.md)
- [Export the VirtLens inventory to an Excel workbook](tutorial-export-workbook.md)
