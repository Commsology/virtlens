# Read the snapshots table in VirtLens: columns and sources

One row is a KubeVirt VirtualMachineSnapshot or a CSI VolumeSnapshot. The volume snapshots that a VM snapshot made have rows too. Each column names its source.

![Read a VirtLens table page: rows, columns and sources: a diagram of Table page, One table per kind of object, Column: source and dash rule, API server, Same columns in CSV and workbook, drawn inside Your browser, VirtLens, OpenShift cluster.](images/reference-tables.drawio.svg)

[Download the diagram](images/reference-tables.drawio.svg) to open and edit it in draw.io.

Bold labels show what a table page describes. Grey frames show the surrounding context.

1. A table lists one kind of object.
2. Each column states where its value comes from.
3. The screen, the CSV file and the workbook use the same columns.

This page is made from VirtLens's own registries, so it always matches the version that you run.

## Terms used in this page

- **Row**: one line of the table. The first section of this page says what a row is.
- **Resource**: a kind of Kubernetes object, named by its plural name and API group, such as `volumesnapshots.snapshot.storage.k8s.io`. VirtLens lists it with your own token.
- **Key**: the short name of a column, such as `status`. A filter and a search token use it.
- **Dash**: how an empty cell looks (`–`). It means that the value is not known, or that there is nothing to show. It is never 0.
- **not known**: VirtLens could not find out the value, for example because your rights do not allow it to read the object. The cell or the table says why.
- **None**: there is nothing to show, for example a VM that has no backup.
- **RVTools layout**: a workbook layout that tools built for RVTools can read. It is an export option, and the page names the RVTools sheet and heading of each value.

One row is a KubeVirt VirtualMachineSnapshot or a CSI VolumeSnapshot. The volume snapshots that a VM snapshot made have rows too. Use the table to see which snapshots exist, whether they are ready, how big they are and which VM they belong to.

## Where the rows come from

- **Rows:** listed from `volumesnapshots.snapshot.storage.k8s.io`, and from `virtualmachinesnapshots.snapshot.kubevirt.io`, read with your own token. You need the right to list at least one of them.
- **RVTools layout:** the rows are written to the RVTools sheet `vSnapshot`.

## When the table is not known

A dash (`–`) is how an empty cell looks. It means one of two things: VirtLens could not find out the value (not known), or there is nothing to show (none). It is empty in a CSV file and a workbook, and it is never 0. Each column section says when its cell is a dash and which of the two it means. See [what a dash means](not-known.md). The whole table can also be not known, and then it shows one of these sentences:

- **The cluster does not serve it:** `volumesnapshots.snapshot.storage.k8s.io` and `virtualmachinesnapshots.snapshot.kubevirt.io` are not installed on this cluster (the cluster does not serve them), so there is nothing to list here.
- **Your rights do not allow listing it:** Not readable: your rights do not allow listing `volumesnapshots.snapshot.storage.k8s.io` and `virtualmachinesnapshots.snapshot.kubevirt.io`. The notice at the top of the page says which role would allow it.

With several clusters, a table read across them has a first column, **Cluster**: The cluster the row was read from: the name in the clusters file.

## Columns (part 1 of 4)

### Name

The name of the snapshot.

- **Key:** `name`
- **Where the value comes from:** `metadata.name` of the VirtualMachineSnapshot or VolumeSnapshot.
- **When the cell is a dash:** Never. Every object has a name.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** searched as text, anywhere in the cell, ignoring case.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Name`. The RVTools layout writes it as `Name`.

### Namespace

The namespace of the snapshot.

- **Key:** `namespace`
- **Where the value comes from:** `metadata.namespace` of the VirtualMachineSnapshot or VolumeSnapshot.
- **When the cell is a dash:** Never. Every snapshot is in a namespace.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** searched as text, anywhere in the cell, ignoring case.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Namespace`.

### Kind

VMSnapshot is a KubeVirt snapshot of a whole VM. VolumeSnapshot is a CSI snapshot of one claim; a VM snapshot makes one for each of its volumes.

- **Key:** `kind`
- **Where the value comes from:** Set by VirtLens from the kind of object the row is made from: VMSnapshot or VolumeSnapshot.
- **When the cell is a dash:** Never. Every row is made from one of the two kinds.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Kind`.

### VM

For a VM snapshot, the VM it was taken of. For a volume snapshot a VM snapshot manages, that VM. For one made by hand, the one VM that uses the claim it was taken of; empty when two VMs do, or when you cannot read every VM.

- **Key:** `vm`
- **Where the value comes from:** VM snapshot: `spec.source.name` when `spec.source.kind` is VirtualMachine or empty. Volume snapshot made by a VM snapshot: the VM of that VM snapshot. Other volume snapshot: the one VM whose volumes use `spec.source.persistentVolumeClaimName`.
- **When the cell is a dash:** A dash when the VM snapshot's source is another kind or has no name. For a volume snapshot made by hand it is also empty when no VM or two or more VMs use the claim, or when you may not read the VMs of every namespace.
- **Type:** text that names an object of another table.
- **Opens:** the [Virtual machines](table-vms.md) table, filtered to rows whose VM equals the cell.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `VM`. The RVTools layout writes it as `VM`.


## Columns (part 2 of 4)

### Ready

Ready when the snapshot can be restored from. Empty when the cluster has not said yet.

- **Key:** `ready`
- **Where the value comes from:** `status.readyToUse` of the snapshot: true shows Ready, false shows Not ready.
- **When the cell is a dash:** A dash when the cluster has not written `status.readyToUse` yet.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Ready`.

### Phase

A VM snapshot's phase: InProgress, Succeeded, Failed or Deleting. A volume snapshot has none.

- **Key:** `phase`
- **Where the value comes from:** `status.phase` of the VirtualMachineSnapshot.
- **When the cell is a dash:** Always empty for a volume snapshot, which has no phase. Empty for a VM snapshot that has no phase yet.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Phase`.

### Created

When the snapshot was created.

- **Key:** `created`
- **Where the value comes from:** `metadata.creationTimestamp` of the snapshot.
- **When the cell is a dash:** A dash when the object carries no creationTimestamp.
- **Type:** date and time.
- **Filter:** none.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Created`. The RVTools layout writes it as `Date / time`.

### Age

Time from the snapshot's creation to the moment the inventory was read.

- **Key:** `age`
- **Where the value comes from:** Worked out by VirtLens: the time the inventory was read minus `metadata.creationTimestamp`.
- **When the cell is a dash:** A dash when the creation time or the time the inventory was read is missing, or the read time is before the creation time.
- **Type:** length of time in seconds.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Age (seconds)`.

### Size

The size of the volume the snapshot restores to (restore size). For a VM snapshot, the sum over its volume snapshots; empty when one of them has no size. Not the space the snapshot uses on the storage.

- **Key:** `size`
- **Where the value comes from:** Volume snapshot: `status.restoreSize`, else the restoreSize of its bound VolumeSnapshotContent. VM snapshot: the sum over the volume snapshots it made.
- **When the cell is a dash:** A dash when the driver gave no size (a size of 0 counts as none). For a VM snapshot it is also empty when it made no volume snapshot yet, when any of them has no size, or when fewer were found than its content lists.
- **Type:** size in bytes. The screen shows it in KiB, MiB or GiB; a CSV file and a workbook hold the number of bytes.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Size (bytes)`.


## Columns (part 3 of 4)

### Source claim

The claim the snapshot was taken of. A VM snapshot lists every claim it copied.

- **Key:** `sourcePVC`
- **Where the value comes from:** Volume snapshot: `spec.source.persistentVolumeClaimName`. VM snapshot: every `persistentVolumeClaim.metadata.name` in `spec.volumeBackups` of its VirtualMachineSnapshotContent (named in `status.virtualMachineSnapshotContentName`).
- **When the cell is a dash:** A dash for a volume snapshot made from existing content, which names no claim. Empty for a VM snapshot whose content was not found.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Source claim`.

### Snapshot class

The VolumeSnapshotClass. A volume snapshot made without one names the class its content was given.

- **Key:** `snapshotClass`
- **Where the value comes from:** Volume snapshot: `spec.volumeSnapshotClassName`, else the one of its bound VolumeSnapshotContent. VM snapshot: the classes of the volume snapshots it made.
- **When the cell is a dash:** A dash when no class is named, and for a VM snapshot that made no volume snapshot yet.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Snapshot class`.

### Deletion policy

Delete removes the snapshot on the storage when the object is deleted; Retain leaves it there. For a volume snapshot, its content's policy, else its class's. For a VM snapshot, whether the content is kept when the VM snapshot is deleted.

- **Key:** `deletionPolicy`
- **Where the value comes from:** Volume snapshot: `spec.deletionPolicy` of its bound VolumeSnapshotContent, else the deletionPolicy of its VolumeSnapshotClass. VM snapshot: `spec.deletionPolicy`.
- **When the cell is a dash:** A dash when none of those holds Delete or Retain: for example the content or class could not be read.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Deletion policy`.

### Managed by VM snapshot

For a volume snapshot a VM snapshot made, that VM snapshot. Empty for the others. Delete the VM snapshot, not its volume snapshots.

- **Key:** `vmSnapshot`
- **Where the value comes from:** Worked out by VirtLens: the VirtualMachineSnapshot that made the volume snapshot, found from an owner reference of kind VirtualMachineSnapshotContent, or from the volume backups of a VM snapshot content.
- **When the cell is a dash:** A dash for every VM snapshot row, and for a volume snapshot made by hand.
- **Type:** text that names an object of another table.
- **Opens:** the [Snapshots](table-snapshots.md) table, filtered to rows whose Name equals the cell.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Managed by VM snapshot`.


## Columns (part 4 of 4)

### Indications

A VM snapshot's indications: Online (the VM ran), GuestAgent (the guest was quiesced) or NoGuestAgent (it ran with no agent, so the guest's disks may be inconsistent).

- **Key:** `indications`
- **Where the value comes from:** `status.indications` of the VirtualMachineSnapshot, joined with commas.
- **When the cell is a dash:** A dash for every volume snapshot, and for a VM snapshot that lists none.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Indications`.

### Content

The VolumeSnapshotContent a volume snapshot is bound to.

- **Key:** `content`
- **Where the value comes from:** `status.boundVolumeSnapshotContentName` of the VolumeSnapshot.
- **When the cell is a dash:** A dash for every VM snapshot, and for a volume snapshot that is not bound yet.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Content`.

### Error

What the snapshot controller said went wrong. Addresses in it are replaced.

- **Key:** `error`
- **Where the value comes from:** `status.error.message` of the snapshot, with addresses replaced.
- **When the cell is a dash:** A dash when the snapshot reports no error.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Error`.

### Console

Link to the snapshot in the OpenShift web console. Empty when the console address could not be read.

- **Key:** `console`
- **Where the value comes from:** The web console address (Console `status.consoleURL`, an http or https address only) joined to the kind, namespace and name of the snapshot.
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
