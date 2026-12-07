# Read the MTV plans table in VirtLens: columns and sources

One row per Migration Toolkit for Virtualization plan, migration run or provider. This page describes all 18 columns. Each column names its source.

![Read a VirtLens table page: rows, columns and sources: a diagram of Table page, One table per kind of object, Column: source and dash rule, API server, Same columns in CSV and workbook, drawn inside Your browser, VirtLens, OpenShift cluster.](images/reference-tables.drawio.svg)

[Download the diagram](images/reference-tables.drawio.svg) to open and edit it in draw.io.

Bold labels show what a table page describes. Grey frames show the surrounding context.

1. A table lists one kind of object.
2. Each column states where its value comes from.
3. The screen, the CSV file and the workbook use the same columns.

This page is made from VirtLens's own registries, so it always matches the version that you run.

## Terms used in this page

- **Row**: one line of the table. The first section of this page says what a row is.
- **Resource**: a kind of Kubernetes object, named by its plural name and API group, such as `plans.forklift.konveyor.io`. VirtLens lists it with your own token.
- **Key**: the short name of a column, such as `status`. A filter and a search token use it.
- **Dash**: how an empty cell looks (`–`). It means that the value is not known, or that there is nothing to show. It is never 0.
- **not known**: VirtLens could not find out the value, for example because your rights do not allow it to read the object. The cell or the table says why.
- **None**: there is nothing to show, for example a VM that has no backup.

One row per Migration Toolkit for Virtualization plan, migration run or provider. It shows what is set to move, how each run went and which platforms it moves between.

## Where the rows come from

- **Rows:** listed from `plans.forklift.konveyor.io`, and from `migrations.forklift.konveyor.io` and `providers.forklift.konveyor.io`, read with your own token. You need the right to list at least one of them.

## When the table is not known

A dash (`–`) is how an empty cell looks. It means one of two things: VirtLens could not find out the value (not known), or there is nothing to show (none). It is empty in a CSV file and a workbook, and it is never 0. Each column section says when its cell is a dash and which of the two it means. See [what a dash means](not-known.md). The whole table can also be not known, and then it shows one of these sentences:

- **The cluster does not serve it:** `plans.forklift.konveyor.io`, `migrations.forklift.konveyor.io` and `providers.forklift.konveyor.io` are not installed on this cluster (the cluster does not serve them), so there is nothing to list here.
- **Your rights do not allow listing it:** Not readable: your rights do not allow listing `plans.forklift.konveyor.io`, `migrations.forklift.konveyor.io` and `providers.forklift.konveyor.io`. The notice at the top of the page says which role would allow it.

With several clusters, a table read across them has a first column, **Cluster**: The cluster the row was read from: the name in the clusters file.

## Columns (part 1 of 4)

### Name

The object's name.

- **Key:** `name`
- **Where the value comes from:** `metadata.name` of the plan, migration or provider.
- **When the cell is a dash:** Never. Every object has a name.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** searched as text, anywhere in the cell, ignoring case.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Name`.

### Kind

Plan (what to move), Migration (one run of a plan) or Provider (a source or target platform).

- **Key:** `kind`
- **Where the value comes from:** Set by the resource the row is read from: Plan, Migration or Provider.
- **When the cell is a dash:** Never. Every row comes from one of those three.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Kind`.

### Namespace

The namespace of the object.

- **Key:** `namespace`
- **Where the value comes from:** `metadata.namespace` of the object.
- **When the cell is a dash:** Never. The objects are in a namespace.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** searched as text, anywhere in the cell, ignoring case.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Namespace`.

### Plan

For a migration, the plan it runs.

- **Key:** `plan`
- **Where the value comes from:** Migration row: `spec.plan.name` of the migration.
- **When the cell is a dash:** Always not known for a plan row and a provider row. For a migration, not known when it names no plan.
- **Type:** text that names an object of another table.
- **Opens:** the [MTV plans](table-mtv.md) table, filtered to rows whose Name equals the cell.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** searched as text, anywhere in the cell, ignoring case.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Plan`.

### Source provider

The provider the VMs are moved from.

- **Key:** `source`
- **Where the value comes from:** Plan row: `spec.provider.source.name` of the plan. Migration row: the same field of the plan it runs.
- **When the cell is a dash:** Not known for a provider row, for a migration whose plan is not found, and when the plan names no source.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Source provider`.


## Columns (part 2 of 4)

### Target provider

The provider the VMs are moved to.

- **Key:** `target`
- **Where the value comes from:** Plan row: `spec.provider.destination.name` of the plan. Migration row: the same field of the plan it runs.
- **When the cell is a dash:** Not known for a provider row, for a migration whose plan is not found, and when the plan names no target.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Target provider`.

### Provider type

The source provider's type (vsphere, ovirt, openstack, ova, openshift...), or for a provider row its own. Empty when the provider could not be read.

- **Key:** `sourceType`
- **Where the value comes from:** `spec.type` of the source Provider object, found by the name in the plan, in the namespace the plan gives or else the plan's own. A provider row shows its own `spec.type`.
- **When the cell is a dash:** Not known when the provider cannot be read or has no type, for a plan or migration that names no source, and for a migration whose plan is not found.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Provider type`.

### VMs

VMs a plan names; VMs a migration has reached.

- **Key:** `vmCount`
- **Where the value comes from:** Plan row: the number of entries in `spec.vms`. Migration row: the number of entries in `status.vms`.
- **When the cell is a dash:** Not known for a provider row, and for a migration that has no `status.vms`.
- **Type:** whole number.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `VMs`.

### Phase

A plan or migration: Ready, Running, Succeeded, Failed, Canceled, or Not ready when a critical condition is true. A provider's own phase.

- **Key:** `phase`
- **Where the value comes from:** Plan and migration: worked out from `status.conditions` that are True, in this order: Canceled, Failed, Succeeded, Executing (shown as Running), Ready; else Not ready when a true condition has the category Critical. Provider: `status.phase`.
- **When the cell is a dash:** Not known for a plan or migration when none of those conditions is true. Not known for a provider that has no phase.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Phase`.

### Started

When the plan or the migration started.

- **Key:** `started`
- **Where the value comes from:** Plan row: `status.migration.started`. Migration row: `status.started`.
- **When the cell is a dash:** Not known for a provider row, and when the plan or migration has not started or the time cannot be read.
- **Type:** date and time.
- **Filter:** none.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Started`.


## Columns (part 3 of 4)

### Completed

When the plan or the migration finished.

- **Key:** `completed`
- **Where the value comes from:** Plan row: `status.migration.completed`. Migration row: `status.completed`.
- **When the cell is a dash:** Not known for a provider row, and while it has not finished or the time cannot be read.
- **Type:** date and time.
- **Filter:** none.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Completed`.

### Warm

Yes when the plan copies the disks while the VM still runs and cuts over at the end.

- **Key:** `warm`
- **Where the value comes from:** `spec.warm` of the plan, shown as Yes or No. A migration row uses the plan it runs.
- **When the cell is a dash:** Not known for a provider row and for a migration whose plan is not found.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Warm`.

### VMs succeeded

VMs that finished. Empty for a plan that has not been run, which is not the same as none.

- **Key:** `succeeded`
- **Where the value comes from:** Counts the VM entries with a condition of type Succeeded that is True. Plan row: `status.migration.vms`. Migration row: `status.vms`.
- **When the cell is a dash:** Not known for a provider row and when the object has no VM entries.
- **Type:** whole number.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `VMs succeeded`.

### VMs failed

VMs that failed, or that have an error.

- **Key:** `failed`
- **Where the value comes from:** Counts the VM entries that have an error field or a condition of type Failed that is True. Plan row: `status.migration.vms`. Migration row: `status.vms`.
- **When the cell is a dash:** Not known for a provider row and when the object has no VM entries.
- **Type:** whole number.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `VMs failed`.

### Runs

Migration objects the plan has.

- **Key:** `migrations`
- **Where the value comes from:** Worked out by VirtLens: the number of Migration objects whose `spec.plan` names the plan.
- **When the cell is a dash:** Not known for a migration row and a provider row. For a plan, not known when the Migration objects could not be read.
- **Type:** whole number.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Runs`.


## Columns (part 4 of 4)

### Message

Says to see the plan in the console when a VM failed or a critical condition is true. The reasons themselves are not stored: they name VMware VMs, datastores and hosts.

- **Key:** `message`
- **Where the value comes from:** Fixed text that points to the plan in the console. It is shown when a VM entry has an error, or when a condition with the category Critical, Error or Warn is True.
- **When the cell is a dash:** Not known when there is no such VM error or condition.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Message`.

### Conditions

The conditions of the object, as type=status.

- **Key:** `conditions`
- **Where the value comes from:** type and status of each entry of `status.conditions`, in order.
- **When the cell is a dash:** Not known when the object has no conditions.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Conditions`.

### Console

Link to the plan, migration or provider in the OpenShift web console. Empty when the console address could not be read.

- **Key:** `console`
- **Where the value comes from:** The web console address (Console `status.consoleURL`, an http or https address only) joined to the kind, namespace and name of the plan, migration or provider.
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
