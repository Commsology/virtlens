# Read the events table in VirtLens: columns and sources

One row per event the cluster holds about a VM, an instance, a live migration, a DataVolume, a PVC or a virt-launcher pod, from the last 24 hours.

![Read a VirtLens table page: rows, columns and sources: a diagram of Table page, One table per kind of object, Column: source and dash rule, API server, Same columns in CSV and workbook, drawn inside Your browser, VirtLens, OpenShift cluster.](images/reference-tables.drawio.svg)

[Download the diagram](images/reference-tables.drawio.svg) to open and edit it in draw.io.

Bold labels show what a table page describes. Grey frames show the surrounding context.

1. A table lists one kind of object.
2. Each column states where its value comes from.
3. The screen, the CSV file and the workbook use the same columns.

This page is made from VirtLens's own registries, so it always matches the version that you run.

## Terms used in this page

- **Row**: one line of the table. The first section of this page says what a row is.
- **Resource**: a kind of Kubernetes object, named by its plural name and API group, such as `events`. VirtLens lists it with your own token.
- **Key**: the short name of a column, such as `status`. A filter and a search token use it.
- **Dash**: how an empty cell looks (`–`). It means that the value is not known, or that there is nothing to show. It is never 0.
- **not known**: VirtLens could not find out the value, for example because your rights do not allow it to read the object. The cell or the table says why.
- **None**: there is nothing to show, for example a VM that has no backup.

One row per event the cluster holds about a VM, an instance, a live migration, a DataVolume, a PVC or a virt-launcher pod, from the last 24 hours. It shows what the cluster reported about those objects.

## Where the rows come from

- **Rows:** one per object listed from `events`, read with your own token. You need the right to list it.

## When the table is not known

A dash (`–`) is how an empty cell looks. It means one of two things: VirtLens could not find out the value (not known), or there is nothing to show (none). It is empty in a CSV file and a workbook, and it is never 0. Each column section says when its cell is a dash and which of the two it means. See [what a dash means](not-known.md). The whole table can also be not known, and then it shows one of these sentences:

- **The cluster does not serve it:** events is not installed on this cluster (the cluster does not serve it), so there is nothing to list here.
- **Your rights do not allow listing it:** Not readable: your rights do not allow listing events. The notice at the top of the page says which role would allow it.

With several clusters, a table read across them has a first column, **Cluster**: The cluster the row was read from: the name in the clusters file.

## Columns (part 1 of 2)

### Time

When the event last happened. The cluster keeps an event for about an hour; VirtLens shows the last 24 hours it could read.

- **Key:** `time`
- **Where the value comes from:** The first valid time among `series.lastObservedTime`, lastTimestamp, eventTime, firstTimestamp and `metadata.creationTimestamp` of the event.
- **When the cell is a dash:** Not known when none of them is a valid time. The event is then listed after the others.
- **Type:** date and time.
- **Filter:** none.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Time`.

### Type

Normal or Warning.

- **Key:** `type`
- **Where the value comes from:** type of the event.
- **When the cell is a dash:** Not known when the event has no type.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Type`.

### Reason

A short machine word for why the event happened.

- **Key:** `reason`
- **Where the value comes from:** reason of the event.
- **When the cell is a dash:** Not known when the event has no reason.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Reason`.

### Object kind

VirtualMachine, VirtualMachineInstance, VirtualMachineInstanceMigration, DataVolume, PersistentVolumeClaim, or Pod (a virt-launcher pod).

- **Key:** `kind`
- **Where the value comes from:** `involvedObject.kind` of the event.
- **When the cell is a dash:** Never. Only events about the kinds listed in the Help text are shown.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Object kind`.

### Object

The name of the object the event is about.

- **Key:** `object`
- **Where the value comes from:** `involvedObject.name` of the event.
- **When the cell is a dash:** Not known when the event names no object.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** searched as text, anywhere in the cell, ignoring case.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Object`.

### Namespace

The namespace of the event.

- **Key:** `namespace`
- **Where the value comes from:** `metadata.namespace` of the event.
- **When the cell is a dash:** Not known when the event is not in a namespace.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** searched as text, anywhere in the cell, ignoring case.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Namespace`.


## Columns (part 2 of 2)

### VM

The VM the event is about. For a launcher pod it is read from the pod's name; for a migration, from the migration. Empty for a DataVolume or PVC.

- **Key:** `vm`
- **Where the value comes from:** Kind VirtualMachine or VirtualMachineInstance: `involvedObject.name`. Kind Pod: the VM name cut from the launcher pod's name virt-launcher-\<VM\>-\<suffix\>. Kind VirtualMachineInstanceMigration: `spec.vmiName` of the migration of that name in the same namespace.
- **When the cell is a dash:** Always not known for a DataVolume and a PVC. Not known when a launcher pod's name cannot be cut, or when the migration is not found.
- **Type:** text that names an object of another table.
- **Opens:** the [Virtual machines](table-vms.md) table, filtered to rows whose VM equals the cell.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `VM`.

### Message

What the cluster said. IP and MAC addresses in it are replaced with \[address\].

- **Key:** `message`
- **Where the value comes from:** message of the event, with IP and MAC addresses replaced by \[address\].
- **When the cell is a dash:** Not known when the event has no message.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Message`.

### Count

How many times the event happened, when the cluster counted.

- **Key:** `count`
- **Where the value comes from:** count of the event; if it is missing, `series.count`.
- **When the cell is a dash:** Not known when the cluster did not count the event.
- **Type:** whole number.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Count`.

### Source

The component that raised the event, and the node it ran on when the event names one.

- **Key:** `source`
- **Where the value comes from:** `source.component` of the event, followed by `source.host` in brackets when there is one; `source.host` alone when there is no component.
- **When the cell is a dash:** Not known when the event has neither.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Source`.


## Next steps

- [Find a VirtLens table and read its columns and sources](reference-tables.md)
- [Filter a VirtLens table with key:value search tokens](search-tokens.md)
- [Save, import and share a view of a VirtLens table](saved-views.md)
- [Find why VirtLens shows Not known or a dash in a cell](troubleshoot-not-known.md)
- [Export the VirtLens inventory to an Excel workbook](tutorial-export-workbook.md)
