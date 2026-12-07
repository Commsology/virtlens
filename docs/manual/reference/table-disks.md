# Read the disks table in VirtLens: columns and sources

One row per volume of a VM, including a volume that only the running instance has. This page describes all 23 columns. Each column names its source.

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
- **RVTools layout**: a workbook layout that tools built for RVTools can read. It is an export option, and the page names the RVTools sheet and heading of each value.

One row per volume of a VM, including a volume that only the running instance has. It shows how each disk is attached, where it is stored, how big it is and how busy it is.

## Where the rows come from

- **Rows:** one per object listed from `virtualmachines.kubevirt.io`, read with your own token. You need the right to list it.
- **Better with:** `persistentvolumeclaims`. Without the right to list it, the table is partly shown: capacity is the running instance's size or the size requested, and the storage class, volume mode and access modes come from the data volume or the VM's template or are not known.
- **Better with:** `datavolumes.cdi.kubevirt.io`. Without the right to list it, the table is partly shown: a volume whose claim does not exist yet shows the size requested in the VM's template, or none.
- **RVTools layout:** the rows are written to the RVTools sheet `vDisk`.

## When the table is not known

A dash (`–`) is how an empty cell looks. It means one of two things: VirtLens could not find out the value (not known), or there is nothing to show (none). It is empty in a CSV file and a workbook, and it is never 0. Each column section says when its cell is a dash and which of the two it means. See [what a dash means](not-known.md). The whole table can also be not known, and then it shows one of these sentences:

- **The cluster does not serve it:** `virtualmachines.kubevirt.io` is not installed on this cluster (the cluster does not serve it), so there is nothing to list here.
- **Your rights do not allow listing it:** Not readable: your rights do not allow listing `virtualmachines.kubevirt.io`. The notice at the top of the page says which role would allow it.

With several clusters, a table read across them has a first column, **Cluster**: The cluster the row was read from: the name in the clusters file.

### When your rights do not allow listing `persistentvolumeclaims`

Partly shown: your rights do not allow listing persistentvolumeclaims, so capacity is the running instance's size or the size requested, and the storage class, volume mode and access modes come from the data volume or the VM's template or are not known. The notice at the top of the page says which role would allow it.

### When your rights do not allow listing `datavolumes.cdi.kubevirt.io`

Partly shown: your rights do not allow listing `datavolumes.cdi.kubevirt.io`, so a volume whose claim does not exist yet shows the size requested in the VM's template, or none. The notice at the top of the page says which role would allow it.

## Columns (part 1 of 6)

### VM

Opens the VM's page.

- **Key:** `vm`
- **Where the value comes from:** VirtualMachine `metadata.name`.
- **When the cell is a dash:** Never. Every VM has a name.
- **Type:** text that names an object of another table.
- **Opens:** the [Virtual machines](table-vms.md) table, filtered to rows whose VM equals the cell.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `VM`. The RVTools layout writes it as `VM`.

### Namespace

The namespace the VM is in.

- **Key:** `namespace`
- **Where the value comes from:** VirtualMachine `metadata.namespace`.
- **When the cell is a dash:** Never. Every VM is in a namespace.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Namespace`.

### Disk

The name of the volume in the VM's spec.

- **Key:** `disk`
- **Where the value comes from:** The volume name in VirtualMachine `spec.template.spec.volumes`; a volume that only the running instance has is read from VirtualMachineInstance `spec.volumes`.
- **When the cell is a dash:** Never. Every volume has a name.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Disk`. The RVTools layout writes it as `Disk`.

### Device

How the guest sees the volume: a disk, a CD-ROM or a LUN. Empty for a volume with no disk entry, such as a config map.

- **Key:** `device`
- **Where the value comes from:** The entry in `domain.devices.disks` with the same name as the volume (the running instance's entry first, else the VM's): which of the keys disk, cdrom or lun it has.
- **When the cell is a dash:** When the volume has no disk entry, such as a config map, or the entry has none of those keys.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Device`.

### Bus

virtio, sata or scsi. Empty for a VM that is not running and leaves it to its preference.

- **Key:** `bus`
- **Where the value comes from:** The bus of the disk, cdrom or lun key in the volume's entry in `domain.devices.disks` (the running instance's entry first, else the VM's).
- **When the cell is a dash:** When the volume has no disk entry, or the entry sets no bus.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Bus`.


## Columns (part 2 of 6)

### Cache

The cache mode the VM asks for. Empty when it asks for none, and the hypervisor picks.

- **Key:** `cache`
- **Where the value comes from:** The cache field of the volume's entry in `domain.devices.disks` (the running instance's entry first, else the VM's).
- **When the cell is a dash:** When the volume has no disk entry, or the entry asks for no cache mode.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Cache`.

### I/O mode

native or threads. Empty when the VM asks for none, and the hypervisor picks.

- **Key:** `io`
- **Where the value comes from:** The io field of the volume's entry in `domain.devices.disks` (the running instance's entry first, else the VM's).
- **When the cell is a dash:** When the volume has no disk entry, or the entry asks for no I/O mode.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `I/O mode`.

### Boot order

Where the volume comes in the boot order. Empty when the VM sets none.

- **Key:** `bootOrder`
- **Where the value comes from:** The bootOrder field of the volume's entry in `domain.devices.disks` (the running instance's entry first, else the VM's), when it is greater than 0.
- **When the cell is a dash:** When the volume has no disk entry, or the entry sets no boot order.
- **Type:** whole number.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Boot order`.

### Volume type

What backs the volume, as the VM's spec names it: dataVolume, persistentVolumeClaim, containerDisk, cloudInitNoCloud, emptyDisk and so on.

- **Key:** `volumeType`
- **Where the value comes from:** The names of the keys of the volume in the VM's spec other than name, in alphabetical order, joined with commas.
- **When the cell is a dash:** When the volume has no key other than its name.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Volume type`.

### PVC

The persistent volume claim behind the volume. A data volume's claim has the data volume's name.

- **Key:** `pvc`
- **Where the value comes from:** The volume's `persistentVolumeClaim.claimName`; else its `dataVolume.name`; else VirtualMachineInstance `status.volumeStatus` `persistentVolumeClaimInfo.claimName`.
- **When the cell is a dash:** When the volume is not backed by a claim or a data volume, such as a container disk, a cloud-init disk or an empty disk.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** searched as text, anywhere in the cell, ignoring case.
- **Export:** a CSV file and a workbook sheet hold it under the heading `PVC`.


## Columns (part 3 of 6)

### Storage class

From the claim; from the data volume or the VM's data volume template while the claim does not exist. Not known when none of them is readable or names one.

- **Key:** `storageClass`
- **Where the value comes from:** The claim's `spec.storageClassName`; else storageClassName in `spec.storage` or `spec.pvc` of the data volume that has the claim's name; else the same fields of the VM's dataVolumeTemplates entry of that name.
- **When the cell is a dash:** When the volume has no claim, or none of those places names a storage class.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Storage class`.

### Capacity

The claim's size. While a claim is still binding, the size that was asked for. When claims cannot be read, the running instance's size, else the size requested. Empty when no source gives a size.

- **Key:** `capacity`
- **Where the value comes from:** The first positive size of: the claim's `status.capacity.storage`; the running instance's `status.volumeStatus` claim capacity; the claim's `spec.resources.requests.storage`; the instance's requested size; the size in the data volume or the VM's data volume template. A volume with no claim uses the emptyDisk capacity, else the size the instance reports in `status.volumeStatus`.
- **When the cell is a dash:** When no source gives a positive size.
- **Type:** size in bytes. The screen shows it in KiB, MiB or GiB; a CSV file and a workbook hold the number of bytes.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Capacity (bytes)`. The RVTools layout writes it as `Capacity MiB`.

### Read IOPS

Read operations each second over the last five minutes. Empty when the VM is not running or Prometheus has no figure for the drive. Matched to the drive of the same name.

- **Key:** `iopsRead`
- **Where the value comes from:** Prometheus, template m6-iops-read: the rate over five minutes of `kubevirt_vmi_storage_iops_read_total` for the drive whose name is the disk name.
- **When the cell is a dash:** When the VM has no running instance, Prometheus was not read, or it has no series for the drive.
- **Type:** decimal number, kept as whole hundredths, so 320 is 3.2. A CSV file holds the decimal.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Read IOPS`.

### Write IOPS

Write operations each second over the last five minutes. Empty when the VM is not running or Prometheus has no figure for the drive. Matched to the drive of the same name.

- **Key:** `iopsWrite`
- **Where the value comes from:** Prometheus, template m6-iops-write: the rate over five minutes of `kubevirt_vmi_storage_iops_write_total` for the drive whose name is the disk name.
- **When the cell is a dash:** When the VM has no running instance, Prometheus was not read, or it has no series for the drive.
- **Type:** decimal number, kept as whole hundredths, so 320 is 3.2. A CSV file holds the decimal.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Write IOPS`.


## Columns (part 4 of 6)

### Read latency (ms)

Average time a read took over the last five minutes, in milliseconds. Empty when the drive did fewer than one read a second, because the average of almost nothing says nothing. Matched to the drive of the same name.

- **Key:** `latencyRead`
- **Where the value comes from:** Prometheus, template m7-latency-read: 1000 times the rate of `kubevirt_vmi_storage_read_times_seconds_total` divided by the rate of `kubevirt_vmi_storage_iops_read_total`, over five minutes, for the drive whose name is the disk name.
- **When the cell is a dash:** When the VM has no running instance, Prometheus has no series for the drive, or the drive did fewer than one read a second.
- **Type:** decimal number, kept as whole hundredths, so 320 is 3.2. A CSV file holds the decimal.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Read latency (ms)`.

### Write latency (ms)

Average time a write took over the last five minutes, in milliseconds. Empty when the drive did fewer than one write a second. Matched to the drive of the same name.

- **Key:** `latencyWrite`
- **Where the value comes from:** Prometheus, template m7-latency-write: 1000 times the rate of `kubevirt_vmi_storage_write_times_seconds_total` divided by the rate of `kubevirt_vmi_storage_iops_write_total`, over five minutes, for the drive whose name is the disk name.
- **When the cell is a dash:** When the VM has no running instance, Prometheus has no series for the drive, or the drive did fewer than one write a second.
- **Type:** decimal number, kept as whole hundredths, so 320 is 3.2. A CSV file holds the decimal.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Write latency (ms)`.

### Read throughput (per second)

Bytes read each second over the last five minutes. Empty when the VM is not running or Prometheus has no figure for it. Matched to the drive of the same name.

- **Key:** `throughputRead`
- **Where the value comes from:** Prometheus, template m8-throughput-read: the rate over five minutes of `kubevirt_vmi_storage_read_traffic_bytes_total` for the drive whose name is the disk name.
- **When the cell is a dash:** When the VM has no running instance, Prometheus was not read, or it has no series for the drive.
- **Type:** size in bytes. The screen shows it in KiB, MiB or GiB; a CSV file and a workbook hold the number of bytes.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Read throughput (per second) (bytes)`.


## Columns (part 5 of 6)

### Write throughput (per second)

Bytes written each second over the last five minutes. Empty when the VM is not running or Prometheus has no figure for it. Matched to the drive of the same name.

- **Key:** `throughputWrite`
- **Where the value comes from:** Prometheus, template m8-throughput-write: the rate over five minutes of `kubevirt_vmi_storage_write_traffic_bytes_total` for the drive whose name is the disk name.
- **When the cell is a dash:** When the VM has no running instance, Prometheus was not read, or it has no series for the drive.
- **Type:** size in bytes. The screen shows it in KiB, MiB or GiB; a CSV file and a workbook hold the number of bytes.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Write throughput (per second) (bytes)`.

### Volume mode

Filesystem or Block.

- **Key:** `volumeMode`
- **Where the value comes from:** The claim's `spec.volumeMode`; else the running instance's `status.volumeStatus` `persistentVolumeClaimInfo.volumeMode`; else volumeMode in `spec.storage` or `spec.pvc` of the data volume or the VM's data volume template.
- **When the cell is a dash:** When the volume has no claim, or none of those places sets a mode.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Volume mode`.

### Access modes

The claim's access modes. ReadWriteMany is what live migration needs.

- **Key:** `accessModes`
- **Where the value comes from:** The claim's `spec.accessModes`; else the running instance's `status.volumeStatus` `persistentVolumeClaimInfo.accessModes`; else accessModes in `spec.storage` or `spec.pvc` of the data volume or the VM's data volume template.
- **When the cell is a dash:** When the volume has no claim, or none of those places lists a mode.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Access modes`.

### Hot-plug

Yes for a volume added to a VM that was already running: the instance reports it as hot-plugged, or the VM marks it hot-pluggable. A volume added without --persist is only in the instance and is listed all the same.

- **Key:** `hotplug`
- **Where the value comes from:** Yes when the running instance's `status.volumeStatus` has a hotplugVolume entry for the volume, or the volume's persistentVolumeClaim or dataVolume has hotpluggable true; otherwise No.
- **When the cell is a dash:** Never. The volume's own spec is always read.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Hot-plug`.


## Columns (part 6 of 6)

### Dedicated I/O thread

Whether the disk has an I/O thread of its own. Empty for a volume with no disk entry.

- **Key:** `dedicatedIOThread`
- **Where the value comes from:** The dedicatedIOThread field of the volume's entry in `domain.devices.disks`: Yes when true, otherwise No.
- **When the cell is a dash:** When the volume has no disk entry.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Dedicated I/O thread`.

### Node

The node the VM runs on. Empty when the VM is not running. Opens the node in the Nodes table.

- **Key:** `node`
- **Where the value comes from:** VirtualMachineInstance `status.nodeName`.
- **When the cell is a dash:** When the VM has no running instance, or the instance has no node name yet. A stopped VM has no node.
- **Type:** text that names an object of another table.
- **Opens:** the [Nodes](table-nodes.md) table, filtered to rows whose Node equals the cell.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Node`. The RVTools layout writes it as `Host`.


## Next steps

- [Find a VirtLens table and read its columns and sources](reference-tables.md)
- [Filter a VirtLens table with key:value search tokens](search-tokens.md)
- [Save, import and share a view of a VirtLens table](saved-views.md)
- [Find why VirtLens shows Not known or a dash in a cell](troubleshoot-not-known.md)
- [Export the VirtLens inventory to an Excel workbook](tutorial-export-workbook.md)
