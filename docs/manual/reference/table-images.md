# Read the golden images table in VirtLens: every column

One row is a golden image: a DataSource, joined with the DataImportCron that keeps it up to date. A cron whose DataSource does not exist has a row of its own.

![Read a VirtLens table page: rows, columns and sources: a diagram of Table page, One table per kind of object, Column: source and dash rule, API server, Same columns in CSV and workbook, drawn inside Your browser, VirtLens, OpenShift cluster.](images/reference-tables.drawio.svg)

[Download the diagram](images/reference-tables.drawio.svg) to open and edit it in draw.io.

Bold labels show what a table page describes. Grey frames show the surrounding context.

1. A table lists one kind of object.
2. Each column states where its value comes from.
3. The screen, the CSV file and the workbook use the same columns.

This page is made from VirtLens's own registries, so it always matches the version that you run.

## Terms used in this page

- **Row**: one line of the table. The first section of this page says what a row is.
- **Resource**: a kind of Kubernetes object, named by its plural name and API group, such as `datasources.cdi.kubevirt.io`. VirtLens lists it with your own token.
- **Key**: the short name of a column, such as `status`. A filter and a search token use it.
- **Dash**: how an empty cell looks (`–`). It means that the value is not known, or that there is nothing to show. It is never 0.
- **not known**: VirtLens could not find out the value, for example because your rights do not allow it to read the object. The cell or the table says why.
- **None**: there is nothing to show, for example a VM that has no backup.

One row is a golden image: a DataSource, joined with the DataImportCron that keeps it up to date. A cron whose DataSource does not exist has a row of its own. Use the table to see which images are ready, where they come from and which VMs use them.

## Where the rows come from

- **Rows:** one per object listed from `datasources.cdi.kubevirt.io`, read with your own token. You need the right to list it.

## When the table is not known

A dash (`–`) is how an empty cell looks. It means one of two things: VirtLens could not find out the value (not known), or there is nothing to show (none). It is empty in a CSV file and a workbook, and it is never 0. Each column section says when its cell is a dash and which of the two it means. See [what a dash means](not-known.md). The whole table can also be not known, and then it shows one of these sentences:

- **The cluster does not serve it:** `datasources.cdi.kubevirt.io` is not installed on this cluster (the cluster does not serve it), so there is nothing to list here.
- **Your rights do not allow listing it:** Not readable: your rights do not allow listing `datasources.cdi.kubevirt.io`. The notice at the top of the page says which role would allow it.

With several clusters, a table read across them has a first column, **Cluster**: The cluster the row was read from: the name in the clusters file.

## Columns (part 1 of 3)

### Namespace

Golden images are usually in openshift-virtualization-os-images.

- **Key:** `namespace`
- **Where the value comes from:** `metadata.namespace` of the DataSource, or of the DataImportCron when the row is made from a cron alone.
- **When the cell is a dash:** Never. Every object is in a namespace.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** searched as text, anywhere in the cell, ignoring case.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Namespace`.

### Image

The data source's name, which a VM's data volume template refers to.

- **Key:** `name`
- **Where the value comes from:** `metadata.name` of the DataSource, or `spec.managedDataSource` of the DataImportCron when the row is made from a cron alone.
- **When the cell is a dash:** Never. A cron without a managed data source has no row.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** searched as text, anywhere in the cell, ignoring case.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Image`.

### Ready

Whether CDI says the data source can be cloned from. Empty for an import cron whose data source does not exist.

- **Key:** `ready`
- **Where the value comes from:** The Ready condition of the DataSource (`status.conditions`): True shows Ready, False shows Not ready.
- **When the cell is a dash:** A dash when the DataSource has no Ready condition or its status is Unknown, and for a row made from a cron alone.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Ready`.

### Source kind

pvc or snapshot: what a new VM's disk is copied from.

- **Key:** `sourceKind`
- **Where the value comes from:** Whether `spec.source` of the DataSource names a pvc or a snapshot, else the same in `status.source`.
- **When the cell is a dash:** A dash when neither names a claim or snapshot, and for a row made from a cron alone.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Source kind`.

### Source

The claim or snapshot a new disk is copied from.

- **Key:** `source`
- **Where the value comes from:** The name of that claim or snapshot, from `spec.source` of the DataSource, else from `status.source`.
- **When the cell is a dash:** A dash when neither names a claim or snapshot, and for a row made from a cron alone.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Source`.


## Columns (part 2 of 3)

### Size

The capacity of the source claim. Empty for a snapshot, or when the claim cannot be read.

- **Key:** `size`
- **Where the value comes from:** For a pvc source: `status.capacity.storage` of that PersistentVolumeClaim, read as bytes. The claim's namespace is the one in the source, else the DataSource's.
- **When the cell is a dash:** A dash for a snapshot source, when there is no source, when the claim was not found or not read, and when it has no capacity.
- **Type:** size in bytes. The screen shows it in KiB, MiB or GiB; a CSV file and a workbook hold the number of bytes.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Size (bytes)`.

### Import schedule

The cron schedule on which the image is imported again. Empty when no cron keeps this image up to date.

- **Key:** `schedule`
- **Where the value comes from:** `spec.schedule` of the DataImportCron whose `spec.managedDataSource` is this DataSource, in the same namespace.
- **When the cell is a dash:** A dash when no cron manages the image, or the cron has no schedule.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Import schedule`.

### Imports kept

How many past imports the cron keeps.

- **Key:** `importsToKeep`
- **Where the value comes from:** `spec.importsToKeep` of the DataImportCron that manages the image.
- **When the cell is a dash:** A dash when no cron manages the image, or the cron does not set it.
- **Type:** whole number.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Imports kept`.

### Last import

When the cron last imported the image.

- **Key:** `lastImport`
- **Where the value comes from:** `status.lastImportTimestamp` of the DataImportCron that manages the image.
- **When the cell is a dash:** A dash when no cron manages the image, or the cron has not imported yet.
- **Type:** date and time.
- **Filter:** none.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Last import`.

### VMs using it

VMs whose data volume template names this data source. Not known unless you may read the VMs of every namespace.

- **Key:** `usedBy`
- **Where the value comes from:** Counted by VirtLens: the VMs that have an entry in `spec.dataVolumeTemplates` whose `spec.sourceRef` names this DataSource (kind DataSource or none). The namespace is the sourceRef's, else the VM's. It is 0 when no VM does.
- **When the cell is a dash:** Empty unless your user read the VMs of every namespace.
- **Type:** whole number.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `VMs using it`.


## Columns (part 3 of 3)

### Imported from

The registry address the cron imports from.

- **Key:** `importSource`
- **Where the value comes from:** `spec.template.spec.source.registry.url` of the DataImportCron that manages the image.
- **When the cell is a dash:** A dash when no cron manages the image, or the cron does not import from a registry.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Imported from`.

### Import cron

The name of the DataImportCron that keeps the image up to date.

- **Key:** `cron`
- **Where the value comes from:** `metadata.name` of the DataImportCron whose `spec.managedDataSource` is this DataSource.
- **When the cell is a dash:** A dash when no cron manages the image.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Import cron`.

### Created

When the data source was created.

- **Key:** `created`
- **Where the value comes from:** `metadata.creationTimestamp` of the DataSource.
- **When the cell is a dash:** A dash for a row made from a cron alone, because it has no DataSource.
- **Type:** date and time.
- **Filter:** none.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Created`.

### Console

Link to the DataSource in the OpenShift web console. Empty when the console address could not be read.

- **Key:** `console`
- **Where the value comes from:** The web console address (Console `status.consoleURL`, an http or https address only) joined to the kind, namespace and name of the DataSource.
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
