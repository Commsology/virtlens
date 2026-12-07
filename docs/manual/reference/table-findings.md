# Read the health findings table in VirtLens: every column

One row per health finding that VirtLens's checks raise about the cluster, worst first. It says what is wrong or at risk, what it costs and what to do about it.

![Read a VirtLens table page: rows, columns and sources: a diagram of Table page, One table per kind of object, Column: source and dash rule, API server, Same columns in CSV and workbook, drawn inside Your browser, VirtLens, OpenShift cluster.](images/reference-tables.drawio.svg)

[Download the diagram](images/reference-tables.drawio.svg) to open and edit it in draw.io.

Bold labels show what a table page describes. Grey frames show the surrounding context.

1. A table lists one kind of object.
2. Each column states where its value comes from.
3. The screen, the CSV file and the workbook use the same columns.

This page is made from VirtLens's own registries, so it always matches the version that you run.

## Terms used in this page

- **Row**: one line of the table. The first section of this page says what a row is.
- **Key**: the short name of a column, such as `status`. A filter and a search token use it.
- **Dash**: how an empty cell looks (`–`). It means that the value is not known, or that there is nothing to show. It is never 0.
- **not known**: VirtLens could not find out the value, for example because your rights do not allow it to read the object. The cell or the table says why.
- **None**: there is nothing to show, for example a VM that has no backup.
- **RVTools layout**: a workbook layout that tools built for RVTools can read. It is an export option, and the page names the RVTools sheet and heading of each value.

## Where the rows come from

- **Rows:** made from results over several kinds of object, not from one list. Each column gives its own source.
- **RVTools layout:** the rows are written to the RVTools sheet `vHealth`.

## When the table is not known

A dash (`–`) is how an empty cell looks. It means one of two things: VirtLens could not find out the value (not known), or there is nothing to show (none). It is empty in a CSV file and a workbook, and it is never 0. Each column section says when its cell is a dash and which of the two it means. See [what a dash means](not-known.md). The whole table can also be not known, and then it shows one of these sentences:

- **Not built from one resource:** the table has no single resource that can be missing. Its note, when it has one, says what could not be read.

With several clusters, a table read across them has a first column, **Cluster**: The cluster the row was read from: the name in the clusters file.

## Columns (part 1 of 3)

### Severity

error, warning or info. An error means something does not work or will not start; a warning, something at risk; info, something to tune.

- **Key:** `severity`
- **Where the value comes from:** Set by the check that raised the finding.
- **When the cell is a dash:** Never. Every check gives its finding a severity.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Severity`. The RVTools layout writes it as `Message type`.

### Check

The ID of the rule that found it, such as VM004.

- **Key:** `check`
- **Where the value comes from:** The ID of the check that raised the finding.
- **When the cell is a dash:** Never. Every finding comes from a check.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Check`.

### Type

What the finding is about: vm, node, storage, network, snapshot or platform.

- **Key:** `kind`
- **Where the value comes from:** Set by the check that raised the finding.
- **When the cell is a dash:** Never. Every check says what kind of object it is about.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Type`.

### Namespace

The namespace of the object. Empty for a finding about a set of objects, which lists them under Related.

- **Key:** `namespace`
- **Where the value comes from:** The namespace of the object the check names.
- **When the cell is a dash:** Not known for a finding about a set of objects, and for an object that is not in a namespace.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Namespace`.


## Columns (part 2 of 3)

### Object

The object the finding is about. Opens it in its table, which depends on its kind: a VM opens its page, a node the Nodes table. Not a link when no table lists that kind (a firing alert). Empty for a finding about a set of objects.

- **Key:** `object`
- **Where the value comes from:** The name of the object the check names.
- **When the cell is a dash:** Not known for a finding about a set of objects.
- **Type:** text that names an object of another table.
- **Opens:** the table that lists the kind of object named in the Object kind column, when a table lists that kind. A kind no table lists opens nothing. `DataVolume` opens [DataVolumes](table-data-volumes.md); `Node` opens [Nodes](table-nodes.md); `PersistentVolumeClaim` opens [PVCs](table-pvcs.md); `StorageClass` opens [Storage classes](table-storage-classes.md); `VirtualMachine` opens [Virtual machines](table-vms.md); `VirtualMachineSnapshot` opens [Snapshots](table-snapshots.md); `VolumeSnapshot` opens [Snapshots](table-snapshots.md); `VolumeSnapshotContent` opens [Orphaned snapshot contents](table-snapshot-contents.md).
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Object`. The RVTools layout writes it as `Name`.

### Object kind

The Kubernetes kind of the object, such as VirtualMachine, Node or PersistentVolumeClaim.

- **Key:** `objectKind`
- **Where the value comes from:** The Kubernetes kind of the object the check names.
- **When the cell is a dash:** Not known for a finding about a set of objects.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Object kind`.

### What

What is the matter.

- **Key:** `message`
- **Where the value comes from:** Written by the check that raised the finding.
- **When the cell is a dash:** Never. Every check writes what is the matter.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `What`. The RVTools layout writes it as `Message`.

### Impact

What it costs if it is left.

- **Key:** `impact`
- **Where the value comes from:** Written by the check that raised the finding.
- **When the cell is a dash:** Never. Every check writes what it costs.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Impact`.

### Fix

What to do about it.

- **Key:** `fix`
- **Where the value comes from:** Written by the check that raised the finding.
- **When the cell is a dash:** Never. Every check writes what to do.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Fix`.


## Columns (part 3 of 3)

### Related

Other objects the finding concerns: the VMs of a fleet line, or the others in a conflict.

- **Key:** `related`
- **Where the value comes from:** The other objects the check names, as namespace/name, joined with commas.
- **When the cell is a dash:** Not known when the finding names no other object.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Related`.

### Documentation

The KubeVirt alert runbook or user guide page for the fix.

- **Key:** `docUrl`
- **Where the value comes from:** The documentation address the check names.
- **When the cell is a dash:** Not known when the check names none.
- **Type:** web address.
- **Filter:** none.
- **Sort:** no.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Documentation`.

### Console

Link to the object the finding is about in the OpenShift web console. Empty when the console address could not be read.

- **Key:** `console`
- **Where the value comes from:** The web console address (Console `status.consoleURL`, an http or https address only) joined to the kind, namespace and name of the object the finding is about.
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
