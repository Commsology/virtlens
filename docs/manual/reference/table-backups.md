# Read the backup coverage table in VirtLens: every column

One row is one VM. The table says whether a recent KubeVirt snapshot or a recent OADP/Velero backup that VirtLens can see covers the VM.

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

One row is one VM. The table says whether a recent KubeVirt snapshot or a recent OADP/Velero backup that VirtLens can see covers the VM. It does not read other backup tools.

This is the table of the [Backup coverage report](report-backups.md). The report summarises this table in numbers.

## Where the rows come from

- **Rows:** one per object listed from `virtualmachines.kubevirt.io`, read with your own token. You need the right to list it.
- **Better with:** `virtualmachinesnapshots.snapshot.kubevirt.io`. Without the right to list it, the table is partly shown: snapshot coverage is not known.
- **Better with:** `backups.velero.io`. Without the right to list it, the table is partly shown: OADP's backups are not known.

## When the table is not known

A dash (`–`) is how an empty cell looks. It means one of two things: VirtLens could not find out the value (not known), or there is nothing to show (none). It is empty in a CSV file and a workbook, and it is never 0. Each column section says when its cell is a dash and which of the two it means. See [what a dash means](not-known.md). The whole table can also be not known, and then it shows one of these sentences:

- **The cluster does not serve it:** `virtualmachines.kubevirt.io` is not installed on this cluster (the cluster does not serve it), so there is nothing to list here.
- **Your rights do not allow listing it:** Not readable: your rights do not allow listing `virtualmachines.kubevirt.io`. The notice at the top of the page says which role would allow it.

With several clusters, a table read across them has a first column, **Cluster**: The cluster the row was read from: the name in the clusters file.

### When your rights do not allow listing `virtualmachinesnapshots.snapshot.kubevirt.io`

Partly shown: your rights do not allow listing `virtualmachinesnapshots.snapshot.kubevirt.io`, so snapshot coverage is not known. The notice at the top of the page says which role would allow it. VirtLens reads KubeVirt snapshots and OADP/Velero backups and schedules. It does not read Veeam, Cohesity, Kasten, IBM Cloud Backup and Recovery or Regional DR, so a VM shown as having no recent backup VirtLens can see may still be protected by one of them. A backup that selects a VM may not hold its disks: Velero and its KubeVirt plug-in decide, volume by volume, which disks are copied, and VirtLens does not read that. A snapshot or a completed backup covers a VM when it is at most 48 hours old. Your rights do not allow listing VM snapshots.

### When your rights do not allow listing `backups.velero.io`

Partly shown: your rights do not allow listing `backups.velero.io`, so OADP's backups are not known. The notice at the top of the page says which role would allow it. VirtLens reads KubeVirt snapshots and OADP/Velero backups and schedules. It does not read Veeam, Cohesity, Kasten, IBM Cloud Backup and Recovery or Regional DR, so a VM shown as having no recent backup VirtLens can see may still be protected by one of them. A backup that selects a VM may not hold its disks: Velero and its KubeVirt plug-in decide, volume by volume, which disks are copied, and VirtLens does not read that. A snapshot or a completed backup covers a VM when it is at most 48 hours old. Your rights do not allow listing Velero backups, so OADP's backups are not known.

## Columns (part 1 of 3)

### VM

Opens the VM in the VMs table.

- **Key:** `vm`
- **Where the value comes from:** `metadata.name` of the VirtualMachine.
- **When the cell is a dash:** Never. Every VM has a name.
- **Type:** text that names an object of another table.
- **Opens:** the [Virtual machines](table-vms.md) table, filtered to rows whose VM equals the cell.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** searched as text, anywhere in the cell, ignoring case.
- **Export:** a CSV file and a workbook sheet hold it under the heading `VM`.

### Namespace

The namespace the VM is in.

- **Key:** `namespace`
- **Where the value comes from:** `metadata.namespace` of the VirtualMachine.
- **When the cell is a dash:** Never. Every VM has a namespace.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Namespace`.

### Status

The VM's status. A stopped VM is listed: its disks can still be lost.

- **Key:** `status`
- **Where the value comes from:** `status.printableStatus` of the VirtualMachine.
- **When the cell is a dash:** A dash when the VirtualMachine has no printable status.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Status`.

### Coverage

Snapshot: a ready KubeVirt snapshot of the VM is at most 48 hours old. Backup: a completed OADP/Velero backup that selects the VM is at most 48 hours old. No recent backup VirtLens can see: neither. That does not mean the VM is unprotected. VirtLens reads KubeVirt snapshots and OADP/Velero backups and schedules. It does not read Veeam, Cohesity, Kasten, IBM Cloud Backup and Recovery or Regional DR, so a VM shown as having no recent backup VirtLens can see may still be protected by one of them. A backup that selects a VM may not hold its disks: Velero and its KubeVirt plug-in decide, volume by volume, which disks are copied, and VirtLens does not read that. Not known: the answer needs something VirtLens could not read, and the reason column says what.

- **Key:** `coverage`
- **Where the value comes from:** Rule: the newest ready VirtualMachineSnapshot of the VM (`status.readyToUse` and `status.creationTime`) and the newest Completed Velero Backup that selects the VM (`status.startTimestamp`), each tested against the 48-hour window before the inventory was taken.
- **When the cell is a dash:** Never. When the answer cannot be reached the word is Not known, not an empty cell.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Coverage`.


## Columns (part 2 of 3)

### Newest snapshot

When the newest ready KubeVirt snapshot of the VM was taken. Empty when it has none.

- **Key:** `snapshot`
- **Where the value comes from:** `status.creationTime` (else `metadata.creationTimestamp`) of the newest VirtualMachineSnapshot of the VM that is ready to use.
- **When the cell is a dash:** A dash when the VM has no ready snapshot, or when snapshots could not be read.
- **Type:** date and time.
- **Filter:** none.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Newest snapshot`.

### Snapshot age

Time from that snapshot to the moment the inventory was read.

- **Key:** `snapshotAge`
- **Where the value comes from:** The time the inventory was taken minus the time of the newest ready snapshot.
- **When the cell is a dash:** A dash when the VM has no ready snapshot, or the inventory has no time.
- **Type:** length of time in seconds.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Snapshot age (seconds)`.

### Newest backup

The newest OADP/Velero backup that selects the VM, of any phase: its namespace is included and not excluded, its resources include VMs, and the VM's labels match its label selector. Empty when none does, or when OADP's backups could not be read.

- **Key:** `backup`
- **Where the value comes from:** `metadata.name` of the newest Velero Backup, of any phase, that selects the VM: its spec includes the VM's namespace and does not exclude it, its included resources include VMs, and its label selector matches the VM's labels.
- **When the cell is a dash:** A dash when no backup selects the VM, or when Velero's backups could not be read.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Newest backup`.

### Backup phase

The phase of that backup. Only a Completed backup covers a VM; a PartiallyFailed or Failed one does not.

- **Key:** `backupPhase`
- **Where the value comes from:** `status.phase` of that backup.
- **When the cell is a dash:** A dash when there is no such backup, or it has no phase.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Backup phase`.

### Last completed backup

When the newest completed backup that selects the VM started. Velero decides, volume by volume, which disks a backup copies; VirtLens does not read that, so a backup that selects a VM may not hold its disks.

- **Key:** `lastCompleted`
- **Where the value comes from:** `status.startTimestamp` (else `metadata.creationTimestamp`) of the newest Velero Backup in phase Completed that selects the VM.
- **When the cell is a dash:** A dash when no completed backup selects the VM, or when Velero's backups could not be read.
- **Type:** date and time.
- **Filter:** none.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Last completed backup`.


## Columns (part 3 of 3)

### Storage location

The Velero backup storage location of the newest backup.

- **Key:** `location`
- **Where the value comes from:** The `velero.io/storage-location` label (else `spec.storageLocation`) of that backup.
- **When the cell is a dash:** A dash when there is no such backup, or it names no location.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Storage location`.

### Schedule

The Velero schedules whose template selects the VM. A paused schedule says so: it makes no backups.

- **Key:** `schedule`
- **Where the value comes from:** `metadata.name` of each Velero Schedule whose `spec.template` selects the VM, with (paused) when `spec.paused` is true.
- **When the cell is a dash:** A dash when no schedule selects the VM, or when Velero's schedules could not be read.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Schedule`.

### Reason

Why the coverage is not known, or a caution about a known one (a time after the inventory was taken counts as recent). Empty otherwise.

- **Key:** `reason`
- **Where the value comes from:** A sentence the report writes: why coverage is not known, or a caution that a snapshot or backup is dated after the inventory was taken.
- **When the cell is a dash:** A dash when coverage is known and there is nothing to caution about.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Reason`.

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
- [Read the backup coverage report in VirtLens](report-backups.md)
- [Filter a VirtLens table with key:value search tokens](search-tokens.md)
- [Save, import and share a view of a VirtLens table](saved-views.md)
- [Find why VirtLens shows Not known or a dash in a cell](troubleshoot-not-known.md)
- [Export the VirtLens inventory to an Excel workbook](tutorial-export-workbook.md)
