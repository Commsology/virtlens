# Read the PVCs table in VirtLens: columns and sources

One row is a PersistentVolumeClaim (PVC), a request for storage. This page describes all 19 columns. Each column names its source.

![Read a VirtLens table page: rows, columns and sources: a diagram of Table page, One table per kind of object, Column: source and dash rule, API server, Same columns in CSV and workbook, drawn inside Your browser, VirtLens, OpenShift cluster.](images/reference-tables.drawio.svg)

[Download the diagram](images/reference-tables.drawio.svg) to open and edit it in draw.io.

Bold labels show what a table page describes. Grey frames show the surrounding context.

1. A table lists one kind of object.
2. Each column states where its value comes from.
3. The screen, the CSV file and the workbook use the same columns.

This page is made from VirtLens's own registries, so it always matches the version that you run.

## Terms used in this page

- **Row**: one line of the table. The first section of this page says what a row is.
- **Resource**: a kind of Kubernetes object, named by its plural name and API group, such as `persistentvolumeclaims`. VirtLens lists it with your own token.
- **Key**: the short name of a column, such as `status`. A filter and a search token use it.
- **Dash**: how an empty cell looks (`–`). It means that the value is not known, or that there is nothing to show. It is never 0.
- **not known**: VirtLens could not find out the value, for example because your rights do not allow it to read the object. The cell or the table says why.
- **None**: there is nothing to show, for example a VM that has no backup.

One row is a PersistentVolumeClaim (PVC), a request for storage. Use the table to see what each claim is for, which VM uses it, how full it is and whether it is left over and could be reviewed for deletion.

## Where the rows come from

- **Rows:** one per object listed from `persistentvolumeclaims`, read with your own token. You need the right to list it.

## When the table is not known

A dash (`–`) is how an empty cell looks. It means one of two things: VirtLens could not find out the value (not known), or there is nothing to show (none). It is empty in a CSV file and a workbook, and it is never 0. Each column section says when its cell is a dash and which of the two it means. See [what a dash means](not-known.md). The whole table can also be not known, and then it shows one of these sentences:

- **The cluster does not serve it:** persistentvolumeclaims is not installed on this cluster (the cluster does not serve it), so there is nothing to list here.
- **Your rights do not allow listing it:** Not readable: your rights do not allow listing persistentvolumeclaims. The notice at the top of the page says which role would allow it.

With several clusters, a table read across them has a first column, **Cluster**: The cluster the row was read from: the name in the clusters file.

## Columns (part 1 of 5)

### Namespace

The namespace of the claim.

- **Key:** `namespace`
- **Where the value comes from:** `metadata.namespace` of the PersistentVolumeClaim.
- **When the cell is a dash:** Never. Every claim is in a namespace.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** searched as text, anywhere in the cell, ignoring case.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Namespace`.

### PVC

The name of the claim.

- **Key:** `name`
- **Where the value comes from:** `metadata.name` of the PersistentVolumeClaim.
- **When the cell is a dash:** Never. Every claim has a name.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** searched as text, anywhere in the cell, ignoring case.
- **Export:** a CSV file and a workbook sheet hold it under the heading `PVC`.

### Status

Bound, Pending (no volume yet) or Lost.

- **Key:** `status`
- **Where the value comes from:** `status.phase` of the PersistentVolumeClaim.
- **When the cell is a dash:** A dash when the claim has no `status.phase` yet.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Status`.

### Capacity

The size of the volume. Empty while the claim is Pending.

- **Key:** `capacity`
- **Where the value comes from:** `status.capacity.storage` of the PersistentVolumeClaim, read as bytes.
- **When the cell is a dash:** Empty while the claim is Pending, or when the quantity is missing or not greater than zero.
- **Type:** size in bytes. The screen shows it in KiB, MiB or GiB; a CSV file and a workbook hold the number of bytes.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Capacity (bytes)`.

### Requested

The size the claim asks for. A claim still waiting for a volume shows this, never 0.

- **Key:** `requested`
- **Where the value comes from:** `spec.resources.requests.storage` of the PersistentVolumeClaim, read as bytes.
- **When the cell is a dash:** A dash when the claim has no storage request, or the quantity is not greater than zero.
- **Type:** size in bytes. The screen shows it in KiB, MiB or GiB; a CSV file and a workbook hold the number of bytes.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Requested (bytes)`.


## Columns (part 2 of 5)

### Used

Bytes in use on the volume, as the kubelet counts them on the node that mounts it. Not known for a block-mode claim: the kubelet asks the storage driver, and for a raw block device the driver reports the device's size, not what the guest wrote (the CSI specification lets a driver omit used and available for block volumes; the kubelet itself reads only the size). Not known either when no pod mounts the claim. The next column says which.

- **Key:** `used`
- **Where the value comes from:** Metrics: the series `kubelet_volume_stats_used_bytes` (template m16-pvc-used) for this namespace and claim, highest value when several nodes report it. Never read for a claim whose `spec.volumeMode` is Block.
- **When the cell is a dash:** A dash for a Block claim, when no pod mounts the claim, when Prometheus has no series for it, and when metrics were not read. The Used: why not known column says which.
- **Type:** size in bytes. The screen shows it in KiB, MiB or GiB; a CSV file and a workbook hold the number of bytes.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Used (bytes)`.

### Used: why not known

Why Used is empty: block volume (the driver cannot see what the guest wrote), claim not mounted on a node (the kubelet measures only volumes a pod has mounted), no series for this claim (Prometheus has no kubelet figure for it), or metrics not read. Empty when Used has a figure.

- **Key:** `usedReason`
- **Where the value comes from:** Set by VirtLens when Used is empty: Block volume; metrics not read; claim not mounted on a node (only when the pods were read); or no series for this claim.
- **When the cell is a dash:** A dash when Used has a figure. Without metrics the cell always has the reason metrics not read, or the Block reason.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Used: why not known`.

### Storage class

Opens the class in the Storage table.

- **Key:** `storageClass`
- **Where the value comes from:** `spec.storageClassName` of the PersistentVolumeClaim.
- **When the cell is a dash:** A dash when the claim names no storage class.
- **Type:** text that names an object of another table.
- **Opens:** the [Storage classes](table-storage-classes.md) table, filtered to rows whose Storage class equals the cell.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Storage class`.

### Volume mode

Block or Filesystem: how the volume is given to the pod.

- **Key:** `volumeMode`
- **Where the value comes from:** `spec.volumeMode` of the PersistentVolumeClaim.
- **When the cell is a dash:** A dash when the object has no `spec.volumeMode`.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Volume mode`.


## Columns (part 3 of 5)

### Access modes

How many nodes may use the volume at once, as the claim lists them (ReadWriteOnce, ReadWriteMany and so on).

- **Key:** `accessModes`
- **Where the value comes from:** `spec.accessModes` of the PersistentVolumeClaim, else `status.accessModes`.
- **When the cell is a dash:** A dash when neither field lists a mode.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Access modes`.

### Category

What the claim is for, by the first rule that fits: VM state (a vTPM or EFI claim KubeVirt keeps for a VM), Export (made for a VM export), Golden image (a data source or import cron uses it), Clone source (data volumes or VM templates copy from it and no VM uses it), Hotplug (a VM or instance attaches it as a hot-plugged volume), VM disk (a VM uses it, or CDI made it for a disk), App data (anything else).

- **Key:** `category`
- **Where the value comes from:** Worked out by VirtLens by the first rule that fits, from the claim's labels, owner references and annotations, and from which VMs, data volumes, data sources and import crons refer to it.
- **When the cell is a dash:** Never. The last rule, App data, fits any claim the other rules do not.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Category`.

### VM

The VMs that use the claim or own it, or the VM whose state it holds.

- **Key:** `vm`
- **Where the value comes from:** Worked out by VirtLens: the VMs whose volumes (in the VirtualMachine template or the VMI) or data volume templates use the claim, the VirtualMachine named in an owner reference, and the VM named in the persistent-state-for label.
- **When the cell is a dash:** A dash when no VM uses or owns the claim, or when the VMs could not be read.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `VM`.

### DataVolume

The data volume of the same name, or the one that owns the claim.

- **Key:** `dataVolume`
- **Where the value comes from:** Worked out by VirtLens: the DataVolume that has the same name as the claim, else the DataVolume named by an owner reference of the claim when that DataVolume exists.
- **When the cell is a dash:** A dash when neither exists, or when DataVolumes could not be read.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `DataVolume`.


## Columns (part 4 of 5)

### Orphan

Yes: made for a VM or data volume and nothing references it now: no VM, pod, data volume (including one that copies from it), golden image, snapshot, restore or export. Review: it may belong to a migration that is not finished, to a VM restore, or to a VM that may come back; or it looks like application data that no pod mounts now but a workload scaled to zero may use later. No: something uses it. Not known: a list needed to tell (VMs, pods, data volumes, snapshots, restores or exports) was not readable.

- **Key:** `orphan`
- **Where the value comes from:** Worked out by VirtLens by the rules in the Help text, from the VMs, VMIs, pods, DataVolumes, data sources, import crons, VM snapshots, restores, exports and migration plans that refer to the claim.
- **When the cell is a dash:** Not known when a list needed to decide could not be read: VMs and VMIs, DataVolumes, VM snapshots, restores and exports, data sources and import crons, or pods. A rule that already found a use or an owner is applied first, so this happens only for a claim nothing else claimed.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Orphan`.

### Orphan reason

Why the Orphan column says what it says.

- **Key:** `orphanReason`
- **Where the value comes from:** Written by VirtLens together with the Orphan verdict.
- **When the cell is a dash:** Never. Every verdict has a reason, including Not known.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Orphan reason`.

### Frees space on delete

Yes if the volume's reclaim policy is Delete, so deleting the claim frees its capacity; No if it is Retain, so the volume stays; empty claims that hold no volume free nothing.

- **Key:** `freesSpaceOnDelete`
- **Where the value comes from:** The persistentVolumeReclaimPolicy of the PersistentVolume named in `spec.volumeName`, else the reclaimPolicy of the claim's StorageClass. Delete gives Yes, Retain or Recycle gives No. A Pending claim with no volume gives No.
- **When the cell is a dash:** A dash when the claim has no volume and is not Pending, or when neither the PersistentVolume nor the StorageClass could be read or says a policy.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Frees space on delete`.

### Volume

The PersistentVolume the claim is bound to.

- **Key:** `pv`
- **Where the value comes from:** `spec.volumeName` of the PersistentVolumeClaim.
- **When the cell is a dash:** A dash when the claim is not bound to a volume yet.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** searched as text, anywhere in the cell, ignoring case.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Volume`.


## Columns (part 5 of 5)

### Created

When the claim was created.

- **Key:** `created`
- **Where the value comes from:** `metadata.creationTimestamp` of the PersistentVolumeClaim.
- **When the cell is a dash:** A dash when the object carries no creationTimestamp.
- **Type:** date and time.
- **Filter:** none.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Created`.

### Console

Link to the PVC in the OpenShift web console. Empty when the console address could not be read.

- **Key:** `console`
- **Where the value comes from:** The web console address (Console `status.consoleURL`, an http or https address only) joined to the kind, namespace and name of the PVC.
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
