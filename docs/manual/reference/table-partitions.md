# Read the guest file systems table in VirtLens: every column

One row per file system that the guest agent lists for a running VM. A VM with no file system to show gets one row whose note says why.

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
- **RVTools layout:** the rows are written to the RVTools sheet `vPartition`.

## When the table is not known

A dash (`–`) is how an empty cell looks. It means one of two things: VirtLens could not find out the value (not known), or there is nothing to show (none). It is empty in a CSV file and a workbook, and it is never 0. Each column section says when its cell is a dash and which of the two it means. See [what a dash means](not-known.md). The whole table can also be not known, and then it shows one of these sentences:

- **The cluster does not serve it:** `virtualmachines.kubevirt.io` is not installed on this cluster (the cluster does not serve it), so there is nothing to list here.
- **Your rights do not allow listing it:** Not readable: your rights do not allow listing `virtualmachines.kubevirt.io`. The notice at the top of the page says which role would allow it.

With several clusters, a table read across them has a first column, **Cluster**: The cluster the row was read from: the name in the clusters file.

## Columns (part 1 of 3)

### VM

The VM the file system is in. Opens the VM's page.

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

### Mount point

Where the guest mounts the file system: a path on Linux, a drive letter on Windows.

- **Key:** `mountPoint`
- **Where the value comes from:** The guest agent's file system list for the VM (the user's own read of the instance's filesystemlist), mount point field. When that list was refused, failed, is still loading or was not asked for, the `mount_point` label of the Prometheus series behind templates `m10-fs-capacity` and `m10-fs-used`. The metrics are not used when the VM is not running or its guest agent is not connected: the table then has one note row and no figures.
- **When the cell is a dash:** On a note row, which has no file system, or when the source gives no mount point.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Mount point`.

### Type

The file system type the guest reports, such as xfs, ext4 or NTFS.

- **Key:** `fsType`
- **Where the value comes from:** The file system type in the guest agent's list; when that list was refused, failed, is still loading or was not asked for, the `file_system_type` label of Prometheus templates m10-fs-capacity and m10-fs-used.
- **When the cell is a dash:** On a note row, or when the source gives no type.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Type`.

### Disk

The guest's name for the disk the file system is on (vda1, sda2, C:). It is the guest's own name, not the VM's disk name.

- **Key:** `diskName`
- **Where the value comes from:** The guest's disk name in the guest agent's list; when that list was refused, failed, is still loading or was not asked for, the `disk_name` label of Prometheus templates m10-fs-capacity and m10-fs-used.
- **When the cell is a dash:** On a note row, or when the source gives no disk name.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Disk`.


## Columns (part 2 of 3)

### Capacity

The file system's size as the guest agent reports it. Not known when the agent gave none, which is not a size of 0.

- **Key:** `capacity`
- **Where the value comes from:** The total size in the guest agent's list; when that list was refused, failed, is still loading or was not asked for, Prometheus template `m10-fs-capacity` (`kubevirt_vmi_filesystem_capacity_bytes`).
- **When the cell is a dash:** On a note row, or when the agent or the metrics gave no size. It is never shown as 0.
- **Type:** size in bytes. The screen shows it in KiB, MiB or GiB; a CSV file and a workbook hold the number of bytes.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Capacity (bytes)`.

### Used

Bytes in use inside the guest. Not known when the agent or the metrics gave none.

- **Key:** `used`
- **Where the value comes from:** The used size in the guest agent's list; when that list was refused, failed, is still loading or was not asked for, Prometheus template `m10-fs-used` (`kubevirt_vmi_filesystem_used_bytes`).
- **When the cell is a dash:** On a note row, or when the agent or the metrics gave no figure.
- **Type:** size in bytes. The screen shows it in KiB, MiB or GiB; a CSV file and a workbook hold the number of bytes.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Used (bytes)`.

### Free

Capacity minus used. Not known when either is not known, or when used is greater than the capacity.

- **Key:** `free`
- **Where the value comes from:** Worked out: Capacity minus Used.
- **When the cell is a dash:** When Capacity or Used is not known, when Capacity is 0, or when Used is greater than Capacity.
- **Type:** size in bytes. The screen shows it in KiB, MiB or GiB; a CSV file and a workbook hold the number of bytes.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Free (bytes)`.

### Free %

Free space as a share of the capacity.

- **Key:** `freePct`
- **Where the value comes from:** Worked out: Free divided by Capacity, as a percent rounded to a hundredth.
- **When the cell is a dash:** When Free is not known.
- **Type:** decimal number, kept as whole hundredths, so 320 is 3.2. A CSV file holds the decimal.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Free % (%)`.


## Columns (part 3 of 3)

### Source

Guest agent: the file system list the agent gave the cluster, read with your own rights. Metrics: the figures virt-handler publishes to Prometheus, used when your rights do not allow the list or it could not be read; they are as old as the last scrape.

- **Key:** `source`
- **Where the value comes from:** Set by VirtLens: Guest agent when the figures come from the agent's list, Metrics when they come from Prometheus.
- **When the cell is a dash:** On a note row, which has no file system.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Source`.

### Note

Why a figure is missing or comes from the metrics: the VM is not running, its guest agent is not connected, your rights do not allow the read, or the read failed.

- **Key:** `note`
- **Where the value comes from:** A sentence that VirtLens writes; it is not read from the cluster. It says why a figure is missing or why the figures come from the metrics.
- **When the cell is a dash:** When the figures come from the guest agent's list. No note is needed then.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Note`.


## Next steps

- [Find a VirtLens table and read its columns and sources](reference-tables.md)
- [Filter a VirtLens table with key:value search tokens](search-tokens.md)
- [Save, import and share a view of a VirtLens table](saved-views.md)
- [Find why VirtLens shows Not known or a dash in a cell](troubleshoot-not-known.md)
- [Export the VirtLens inventory to an Excel workbook](tutorial-export-workbook.md)
