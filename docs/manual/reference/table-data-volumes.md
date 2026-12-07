# Read the DataVolumes table in VirtLens: columns and sources

One row is a CDI DataVolume, an import, clone or upload that fills a claim with data. This page describes all 12 columns. Each column names its source.

![Read a VirtLens table page: rows, columns and sources: a diagram of Table page, One table per kind of object, Column: source and dash rule, API server, Same columns in CSV and workbook, drawn inside Your browser, VirtLens, OpenShift cluster.](images/reference-tables.drawio.svg)

[Download the diagram](images/reference-tables.drawio.svg) to open and edit it in draw.io.

Bold labels show what a table page describes. Grey frames show the surrounding context.

1. A table lists one kind of object.
2. Each column states where its value comes from.
3. The screen, the CSV file and the workbook use the same columns.

This page is made from VirtLens's own registries, so it always matches the version that you run.

## Terms used in this page

- **Row**: one line of the table. The first section of this page says what a row is.
- **Resource**: a kind of Kubernetes object, named by its plural name and API group, such as `datavolumes.cdi.kubevirt.io`. VirtLens lists it with your own token.
- **Key**: the short name of a column, such as `status`. A filter and a search token use it.
- **Dash**: how an empty cell looks (`–`). It means that the value is not known, or that there is nothing to show. It is never 0.
- **not known**: VirtLens could not find out the value, for example because your rights do not allow it to read the object. The cell or the table says why.
- **None**: there is nothing to show, for example a VM that has no backup.

One row is a CDI DataVolume, an import, clone or upload that fills a claim with data. Use the table to follow the progress of a copy and find the VM it belongs to.

## Where the rows come from

- **Rows:** one per object listed from `datavolumes.cdi.kubevirt.io`, read with your own token. You need the right to list it.

## When the table is not known

A dash (`–`) is how an empty cell looks. It means one of two things: VirtLens could not find out the value (not known), or there is nothing to show (none). It is empty in a CSV file and a workbook, and it is never 0. Each column section says when its cell is a dash and which of the two it means. See [what a dash means](not-known.md). The whole table can also be not known, and then it shows one of these sentences:

- **The cluster does not serve it:** `datavolumes.cdi.kubevirt.io` is not installed on this cluster (the cluster does not serve it), so there is nothing to list here.
- **Your rights do not allow listing it:** Not readable: your rights do not allow listing `datavolumes.cdi.kubevirt.io`. The notice at the top of the page says which role would allow it.

With several clusters, a table read across them has a first column, **Cluster**: The cluster the row was read from: the name in the clusters file.

## Columns (part 1 of 3)

### Namespace

The namespace of the DataVolume.

- **Key:** `namespace`
- **Where the value comes from:** `metadata.namespace` of the DataVolume.
- **When the cell is a dash:** Never. Every DataVolume is in a namespace.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** searched as text, anywhere in the cell, ignoring case.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Namespace`.

### DataVolume

The name of the DataVolume.

- **Key:** `name`
- **Where the value comes from:** `metadata.name` of the DataVolume.
- **When the cell is a dash:** Never. Every DataVolume has a name.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** searched as text, anywhere in the cell, ignoring case.
- **Export:** a CSV file and a workbook sheet hold it under the heading `DataVolume`.

### Phase

Where the import or clone is: Pending, WaitForFirstConsumer, ImportInProgress, CloneInProgress, Succeeded, Failed and others.

- **Key:** `phase`
- **Where the value comes from:** `status.phase` of the DataVolume.
- **When the cell is a dash:** A dash when CDI has not written `status.phase` yet.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Phase`.

### Progress

How much of the copy is done, as CDI reports it.

- **Key:** `progress`
- **Where the value comes from:** `status.progress` of the DataVolume.
- **When the cell is a dash:** A dash when CDI has not written `status.progress`.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Progress`.

### Source

Where the data comes from: http, registry, pvc, snapshot, upload, blank, vddk (VMware), imageio (oVirt), or dataSource when the volume names a golden image.

- **Key:** `source`
- **Where the value comes from:** The one key under `spec.source` of the DataVolume. When `spec.source` is empty and `spec.sourceRef` is set, it is dataSource.
- **When the cell is a dash:** A dash when the DataVolume has no `spec.source` and no `spec.sourceRef`, or has more than one `spec.source` key (VirtLens does not guess).
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Source`.


## Columns (part 2 of 3)

### Storage class

Opens the class in the Storage table. When the data volume names no class, this is the class of its bound claim: CDI picks the cluster's default virtualization class when none is given.

- **Key:** `storageClass`
- **Where the value comes from:** `spec.storage.storageClassName` of the DataVolume, else `spec.pvc.storageClassName`, else the `spec.storageClassName` of its claim (the claim in `status.claimName`, or the one with the same name as the DataVolume).
- **When the cell is a dash:** A dash when the DataVolume names no class and its claim does not exist or names none.
- **Type:** text that names an object of another table.
- **Opens:** the [Storage classes](table-storage-classes.md) table, filtered to rows whose Storage class equals the cell.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Storage class`.

### Size

The size the data volume asks for.

- **Key:** `size`
- **Where the value comes from:** `spec.storage.resources.requests.storage` of the DataVolume, else `spec.pvc.resources.requests.storage`, read as bytes.
- **When the cell is a dash:** A dash when neither field is set or the quantity is not greater than zero.
- **Type:** size in bytes. The screen shows it in KiB, MiB or GiB; a CSV file and a workbook hold the number of bytes.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Size (bytes)`.

### VM

The VM that owns the data volume, or lists it. Not known if you may not read the VMs.

- **Key:** `ownerVM`
- **Where the value comes from:** The VirtualMachine named in an owner reference of the DataVolume. Failing that, the first VM that lists the DataVolume in `spec.dataVolumeTemplates` or uses it in a template volume (templates first).
- **When the cell is a dash:** A dash when no VM owns or lists the DataVolume, or when the VMs could not be read and no owner reference names one.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `VM`.

### Conditions

Each condition CDI reports, with the reason and message of one that is not True.

- **Key:** `conditions`
- **Where the value comes from:** Each entry of `status.conditions` as Type=Status. A condition that is not True also shows its reason and message.
- **When the cell is a dash:** A dash when the DataVolume has no conditions.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Conditions`.

### Restarts

How many times the import or clone pod restarted, as CDI reports it. Empty if CDI does not report it.

- **Key:** `restarts`
- **Where the value comes from:** `status.restartCount` of the DataVolume.
- **When the cell is a dash:** A dash when CDI does not report `status.restartCount`.
- **Type:** whole number.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Restarts`.


## Columns (part 3 of 3)

### Created

When the DataVolume was created.

- **Key:** `created`
- **Where the value comes from:** `metadata.creationTimestamp` of the DataVolume.
- **When the cell is a dash:** A dash when the object carries no creationTimestamp.
- **Type:** date and time.
- **Filter:** none.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Created`.

### Console

Link to the DataVolume in the OpenShift web console. Empty when the console address could not be read.

- **Key:** `console`
- **Where the value comes from:** The web console address (Console `status.consoleURL`, an http or https address only) joined to the kind, namespace and name of the DataVolume.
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
