# Read the orphaned snapshot contents table in VirtLens

One row is a VolumeSnapshotContent that no VolumeSnapshot, VM snapshot or group snapshot uses, so it is left behind on the storage.

![Read a VirtLens table page: rows, columns and sources: a diagram of Table page, One table per kind of object, Column: source and dash rule, API server, Same columns in CSV and workbook, drawn inside Your browser, VirtLens, OpenShift cluster.](images/reference-tables.drawio.svg)

[Download the diagram](images/reference-tables.drawio.svg) to open and edit it in draw.io.

Bold labels show what a table page describes. Grey frames show the surrounding context.

1. A table lists one kind of object.
2. Each column states where its value comes from.
3. The screen, the CSV file and the workbook use the same columns.

This page is made from VirtLens's own registries, so it always matches the version that you run.

## Terms used in this page

- **Row**: one line of the table. The first section of this page says what a row is.
- **Resource**: a kind of Kubernetes object, named by its plural name and API group, such as `volumesnapshotcontents.snapshot.storage.k8s.io`. VirtLens lists it with your own token.
- **Key**: the short name of a column, such as `status`. A filter and a search token use it.
- **Dash**: how an empty cell looks (`–`). It means that the value is not known, or that there is nothing to show. It is never 0.
- **not known**: VirtLens could not find out the value, for example because your rights do not allow it to read the object. The cell or the table says why.
- **None**: there is nothing to show, for example a VM that has no backup.

One row is a VolumeSnapshotContent that no VolumeSnapshot, VM snapshot or group snapshot uses, so it is left behind on the storage. Use the table to find stored snapshots that can be deleted and how much space that could free.

## Where the rows come from

- **Rows:** one per object listed from `volumesnapshotcontents.snapshot.storage.k8s.io`, read with your own token. You need the right to list it.
- **Totals:** the table adds up the column Size, grouped by Snapshot class or Driver or Source namespace. Only rows whose Status is `Orphan` are added; the others are listed but not counted. The total of what deleting would free counts the rows whose Frees space on delete is `Yes`.

## When the table is not known

A dash (`–`) is how an empty cell looks. It means one of two things: VirtLens could not find out the value (not known), or there is nothing to show (none). It is empty in a CSV file and a workbook, and it is never 0. Each column section says when its cell is a dash and which of the two it means. See [what a dash means](not-known.md). The whole table can also be not known, and then it shows one of these sentences:

- **The cluster does not serve it:** `volumesnapshotcontents.snapshot.storage.k8s.io` is not installed on this cluster (the cluster does not serve it), so there is nothing to list here.
- **Your rights do not allow listing it:** Not readable: your rights do not allow listing `volumesnapshotcontents.snapshot.storage.k8s.io`. The notice at the top of the page says which role would allow it.

With several clusters, a table read across them has a first column, **Cluster**: The cluster the row was read from: the name in the clusters file.

## Columns (part 1 of 3)

### Content

The name of the VolumeSnapshotContent.

- **Key:** `name`
- **Where the value comes from:** `metadata.name` of the VolumeSnapshotContent.
- **When the cell is a dash:** Never. Every object has a name.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** searched as text, anywhere in the cell, ignoring case.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Content`.

### Status

Orphan: no VolumeSnapshot, VM snapshot or group snapshot uses this content. Waiting to be bound: a pre-provisioned content whose VolumeSnapshot has not been created yet. Being deleted: it has a deletion time. Not known: a kind that could say it is in use could not be read. Only orphans are counted in the totals.

- **Key:** `status`
- **Where the value comes from:** Worked out by VirtLens from the VolumeSnapshots, VM snapshot contents and group snapshot contents that refer to the content, and from `metadata.deletionTimestamp`.
- **When the cell is a dash:** Never. Every row has one of four values; Not known is a value.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Status`.

### Frees space on delete

Yes when the policy is Delete: deleting this object makes the driver delete the snapshot on the storage. No when it is Retain: the snapshot stays on the storage, and the space is freed only by deleting it there. How much is freed is at most the size: the size is that of the volume, and the space really freed can be smaller (Ceph snapshots share blocks with the volume). Empty for a content that is not an orphan, or whose policy is not known.

- **Key:** `freesSpace`
- **Where the value comes from:** Worked out by VirtLens: for an Orphan row, Yes when `spec.deletionPolicy` is Delete and No when it is Retain.
- **When the cell is a dash:** A dash for a row that is not an Orphan, and when `spec.deletionPolicy` is neither Delete nor Retain.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Frees space on delete`.

### Size

The size of the volume the snapshot restores to (restore size). The space the snapshot uses on the storage can be smaller. Empty when the driver did not say.

- **Key:** `size`
- **Where the value comes from:** `status.restoreSize` of the VolumeSnapshotContent, in bytes.
- **When the cell is a dash:** A dash when the driver gave no size (absent or 0).
- **Type:** size in bytes. The screen shows it in KiB, MiB or GiB; a CSV file and a workbook hold the number of bytes.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Size (bytes)`.


## Columns (part 2 of 3)

### Deletion policy

Delete removes the snapshot on the storage when the content is deleted; Retain leaves it there.

- **Key:** `deletionPolicy`
- **Where the value comes from:** `spec.deletionPolicy` of the VolumeSnapshotContent.
- **When the cell is a dash:** A dash when `spec.deletionPolicy` is neither Delete nor Retain.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Deletion policy`.

### Driver

The CSI driver that made the snapshot.

- **Key:** `driver`
- **Where the value comes from:** `spec.driver` of the VolumeSnapshotContent.
- **When the cell is a dash:** Never. The field is required on a VolumeSnapshotContent.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Driver`.

### Snapshot handle

The storage driver's own id of the snapshot: what an administrator looks for on the storage to delete it there.

- **Key:** `snapshotHandle`
- **Where the value comes from:** `status.snapshotHandle` of the VolumeSnapshotContent, else `spec.source.snapshotHandle`.
- **When the cell is a dash:** A dash when neither is set: the driver has not made the snapshot yet.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Snapshot handle`.

### Source namespace

The namespace of the VolumeSnapshot the content was made for.

- **Key:** `sourceNamespace`
- **Where the value comes from:** `spec.volumeSnapshotRef.namespace` of the VolumeSnapshotContent.
- **When the cell is a dash:** Never. The field is required on a VolumeSnapshotContent.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Source namespace`.

### VolumeSnapshot

namespace/name of the VolumeSnapshot the content was made for.

- **Key:** `snapshot`
- **Where the value comes from:** `spec.volumeSnapshotRef.namespace` and `spec.volumeSnapshotRef.name` of the VolumeSnapshotContent, as namespace/name.
- **When the cell is a dash:** Never. The reference is required on a VolumeSnapshotContent.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `VolumeSnapshot`.

### Snapshot class

The VolumeSnapshotClass of the content.

- **Key:** `class`
- **Where the value comes from:** `spec.volumeSnapshotClassName` of the VolumeSnapshotContent.
- **When the cell is a dash:** A dash when the content names no class.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Snapshot class`.


## Columns (part 3 of 3)

### Why it is an orphan

Why the row is listed, and what it means.

- **Key:** `reason`
- **Where the value comes from:** Written by VirtLens together with the Status.
- **When the cell is a dash:** Never. Every row has a reason.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Why it is an orphan`.

### Created

When the content was created.

- **Key:** `created`
- **Where the value comes from:** `metadata.creationTimestamp` of the VolumeSnapshotContent.
- **When the cell is a dash:** A dash when the object carries no creationTimestamp.
- **Type:** date and time.
- **Filter:** none.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Created`.

### Age

Time from the creation of the content to the moment the inventory was read.

- **Key:** `age`
- **Where the value comes from:** Worked out by VirtLens: the time the inventory was read minus `metadata.creationTimestamp`.
- **When the cell is a dash:** A dash when the creation time or the time the inventory was read is missing, or the read time is before the creation time.
- **Type:** length of time in seconds.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Age (seconds)`.

### Ready

Ready when the snapshot on the storage can be restored from.

- **Key:** `ready`
- **Where the value comes from:** `status.readyToUse` of the VolumeSnapshotContent: true shows Ready, false shows Not ready.
- **When the cell is a dash:** A dash when the driver has not written `status.readyToUse`.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Ready`.

### Error

What the snapshot controller said went wrong. Addresses in it are replaced.

- **Key:** `error`
- **Where the value comes from:** `status.error.message` of the VolumeSnapshotContent, with addresses replaced.
- **When the cell is a dash:** A dash when the content reports no error.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Error`.

### Console

Link to the snapshot content in the OpenShift web console. Empty when the console address could not be read.

- **Key:** `console`
- **Where the value comes from:** The web console address (Console `status.consoleURL`, an http or https address only) joined to the kind, namespace and name of the snapshot content.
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
