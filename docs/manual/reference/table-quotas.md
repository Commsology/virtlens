# Read the quotas table in VirtLens: columns and sources

One row per resource that a ResourceQuota limits, so a quota that limits cpu and memory gives two rows. It shows how much of each limit a namespace has used.

![Read a VirtLens table page: rows, columns and sources: a diagram of Table page, One table per kind of object, Column: source and dash rule, API server, Same columns in CSV and workbook, drawn inside Your browser, VirtLens, OpenShift cluster.](images/reference-tables.drawio.svg)

[Download the diagram](images/reference-tables.drawio.svg) to open and edit it in draw.io.

Bold labels show what a table page describes. Grey frames show the surrounding context.

1. A table lists one kind of object.
2. Each column states where its value comes from.
3. The screen, the CSV file and the workbook use the same columns.

This page is made from VirtLens's own registries, so it always matches the version that you run.

## Terms used in this page

- **Row**: one line of the table. The first section of this page says what a row is.
- **Resource**: a kind of Kubernetes object, named by its plural name and API group, such as `resourcequotas`. VirtLens lists it with your own token.
- **Key**: the short name of a column, such as `status`. A filter and a search token use it.
- **Dash**: how an empty cell looks (`–`). It means that the value is not known, or that there is nothing to show. It is never 0.
- **not known**: VirtLens could not find out the value, for example because your rights do not allow it to read the object. The cell or the table says why.
- **None**: there is nothing to show, for example a VM that has no backup.

## Where the rows come from

- **Rows:** one per object listed from `resourcequotas`, read with your own token. You need the right to list it.

## When the table is not known

A dash (`–`) is how an empty cell looks. It means one of two things: VirtLens could not find out the value (not known), or there is nothing to show (none). It is empty in a CSV file and a workbook, and it is never 0. Each column section says when its cell is a dash and which of the two it means. See [what a dash means](not-known.md). The whole table can also be not known, and then it shows one of these sentences:

- **The cluster does not serve it:** resourcequotas is not installed on this cluster (the cluster does not serve it), so there is nothing to list here.
- **Your rights do not allow listing it:** Not readable: your rights do not allow listing resourcequotas. The notice at the top of the page says which role would allow it.

With several clusters, a table read across them has a first column, **Cluster**: The cluster the row was read from: the name in the clusters file.

## Columns (part 1 of 2)

### Namespace

The namespace the quota is in.

- **Key:** `namespace`
- **Where the value comes from:** `metadata.namespace` of the ResourceQuota.
- **When the cell is a dash:** Never. A ResourceQuota is always in a namespace.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** searched as text, anywhere in the cell, ignoring case.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Namespace`.

### Quota

The name of the ResourceQuota.

- **Key:** `name`
- **Where the value comes from:** `metadata.name` of the ResourceQuota.
- **When the cell is a dash:** Never. Every object has a name.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** searched as text, anywhere in the cell, ignoring case.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Quota`.

### Resource

What the quota limits: cpu, memory, pods, `requests.storage`, or an object count such as count/`virtualmachines.kubevirt.io`.

- **Key:** `resource`
- **Where the value comes from:** A key of `status.hard` of the ResourceQuota; `spec.hard` when `status.hard` is empty.
- **When the cell is a dash:** Not known for a quota that has no hard limit at all. It then gets one row with the resource, used, hard limit and % used cells not known.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Resource`.

### Used

What the namespace uses now, as the quota reports it. Empty before the quota controller has filled the quota in.

- **Key:** `used`
- **Where the value comes from:** `status.used` of the ResourceQuota, for this resource.
- **When the cell is a dash:** Not known when the quota has no used value for this resource, which is the case before the quota controller has filled the quota in. Not known for a quota that has no hard limit.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Used`.

### Hard limit

The most the quota allows.

- **Key:** `hard`
- **Where the value comes from:** `status.hard` of the ResourceQuota for this resource; `spec.hard` when `status.hard` is empty.
- **When the cell is a dash:** Not known only for a quota that has no hard limit at all.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Hard limit`.


## Columns (part 2 of 2)

### % used

Used as a percentage of the hard limit. Over 100 when more is used than is allowed (a limit lowered after the use). Empty when either is not known or the limit is 0.

- **Key:** `percent`
- **Where the value comes from:** Worked out by VirtLens: used divided by hard limit, times 100, rounded to a hundredth of a percent. Both values are read as Kubernetes quantities.
- **When the cell is a dash:** Not known when the used value is not known, when either value cannot be read as a quantity, or when the hard limit is 0.
- **Type:** decimal number, kept as whole hundredths, so 320 is 3.2. A CSV file holds the decimal.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `% used (%)`.

### Scopes

The scopes that decide which pods the quota counts, such as NotTerminating.

- **Key:** `scopes`
- **Where the value comes from:** `spec.scopes` of the ResourceQuota, joined with commas.
- **When the cell is a dash:** Not known when the quota has no scopes.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Scopes`.

### Console

Link to the quota in the OpenShift web console. Empty when the console address could not be read.

- **Key:** `console`
- **Where the value comes from:** The web console address (Console `status.consoleURL`, an http or https address only) joined to the kind, namespace and name of the quota.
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
