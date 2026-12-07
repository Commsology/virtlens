# Read the CD-ROMs table in VirtLens: columns and sources

One row per drive of a VM that is a CD-ROM. It shows the volume behind the drive and, where known, where the disc image came from. Each column names its source.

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

## Where the rows come from

- **Rows:** one per object listed from `virtualmachines.kubevirt.io`, read with your own token. You need the right to list it.
- **Better with:** `datavolumes.cdi.kubevirt.io`. Without the right to list it, the table is partly shown: the image of a drive made from a data volume is the one in the VM's template, or not known.
- **RVTools layout:** the rows are written to the RVTools sheet `vCD`.

## When the table is not known

A dash (`–`) is how an empty cell looks. It means one of two things: VirtLens could not find out the value (not known), or there is nothing to show (none). It is empty in a CSV file and a workbook, and it is never 0. Each column section says when its cell is a dash and which of the two it means. See [what a dash means](not-known.md). The whole table can also be not known, and then it shows one of these sentences:

- **The cluster does not serve it:** `virtualmachines.kubevirt.io` is not installed on this cluster (the cluster does not serve it), so there is nothing to list here.
- **Your rights do not allow listing it:** Not readable: your rights do not allow listing `virtualmachines.kubevirt.io`. The notice at the top of the page says which role would allow it.

With several clusters, a table read across them has a first column, **Cluster**: The cluster the row was read from: the name in the clusters file.

### When your rights do not allow listing `datavolumes.cdi.kubevirt.io`

Partly shown: your rights do not allow listing `datavolumes.cdi.kubevirt.io`, so the image of a drive made from a data volume is the one in the VM's template, or not known. The notice at the top of the page says which role would allow it.

## Columns (part 1 of 3)

### VM

The VM the drive belongs to. Opens the VM's page.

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

### Drive

The name of the drive in the VM's spec.

- **Key:** `disk`
- **Where the value comes from:** The name of an entry in `domain.devices.disks` that has a cdrom key, in VirtualMachine `spec.template.spec` or, for a drive only the running instance has, VirtualMachineInstance spec.
- **When the cell is a dash:** Never. Every drive has a name.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Drive`.

### Bus

sata or scsi (virtio does not work for a CD-ROM). Empty when the VM leaves it to the default.

- **Key:** `bus`
- **Where the value comes from:** The `cdrom.bus` field of the drive's entry in `domain.devices.disks` (the running instance's entry first, else the VM's).
- **When the cell is a dash:** When the entry sets no bus.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Bus`.

### Volume type

What backs the drive: dataVolume, persistentVolumeClaim, containerDisk and so on. Empty for a drive with no disc in it.

- **Key:** `volumeType`
- **Where the value comes from:** The names of the keys of the volume with the drive's name, other than name, in alphabetical order, joined with commas.
- **When the cell is a dash:** When the drive has no volume with its name (no disc), or the volume has no key other than its name.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Volume type`.


## Columns (part 2 of 3)

### Volume

The data volume or persistent volume claim behind the drive. Empty for a container disk and for a drive with no disc.

- **Key:** `volume`
- **Where the value comes from:** The `persistentVolumeClaim.claimName` of the drive's volume; else its `dataVolume.name`.
- **When the cell is a dash:** When the drive's volume is a container disk or has no claim or data volume, or the drive has no volume.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Volume`.

### Image

Where the disc's image came from: for a container disk its image; for a data volume its source as the VM's own data volume template gives it (an address, a registry image, a claim, an upload or a data source), with any user name, password and query left out. That is what the template says now, and can differ from the import if the template was edited after it. Without a template, only the kind of source (such as http) is known. Empty when the source is not known, including for a claim that was not made from a data volume.

- **Key:** `image`
- **Where the value comes from:** For a container disk, `containerDisk.image` of the volume. For a data volume, its source in the VM's own dataVolumeTemplates entry (`spec.source`, with user name, password and query removed from an address), else in the DataVolume object of that name; the kind alone when only the kind is known.
- **When the cell is a dash:** When the drive has no container disk or data volume, or no object gives a source. A claim that was not made from a data volume has none.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Image`.

### Tray

open or closed, as the running instance says, else the VM. Closed unless one of them says open: that is KubeVirt's default.

- **Key:** `tray`
- **Where the value comes from:** The `cdrom.tray` field of the drive's entry in `domain.devices.disks` (the running instance's entry first, else the VM's); closed when neither sets one.
- **When the cell is a dash:** Never. A drive that sets no tray shows closed.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Tray`.

### Hot-plug

Yes for a disc added to a VM that was already running: the instance reports it as hot-plugged, or the VM marks it hot-pluggable.

- **Key:** `hotplug`
- **Where the value comes from:** Yes when the running instance's `status.volumeStatus` has a hotplugVolume entry for the drive, or the volume's persistentVolumeClaim or dataVolume has hotpluggable true; otherwise No.
- **When the cell is a dash:** Never. The volume's own spec is always read.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Hot-plug`.


## Columns (part 3 of 3)

### Node

The node the VM runs on. Empty when the VM is not running.

- **Key:** `node`
- **Where the value comes from:** VirtualMachineInstance `status.nodeName`.
- **When the cell is a dash:** When the VM has no running instance, or the instance has no node name yet. A stopped VM has no node.
- **Type:** text that names an object of another table.
- **Opens:** the [Nodes](table-nodes.md) table, filtered to rows whose Node equals the cell.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Node`.


## Next steps

- [Find a VirtLens table and read its columns and sources](reference-tables.md)
- [Filter a VirtLens table with key:value search tokens](search-tokens.md)
- [Save, import and share a view of a VirtLens table](saved-views.md)
- [Find why VirtLens shows Not known or a dash in a cell](troubleshoot-not-known.md)
- [Export the VirtLens inventory to an Excel workbook](tutorial-export-workbook.md)
