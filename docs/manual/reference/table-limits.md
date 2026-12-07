# Read the limit ranges table in VirtLens: columns and sources

One row per type and resource of each LimitRange: the default, minimum and maximum a namespace gives to containers, pods or volume claims.

![Read a VirtLens table page: rows, columns and sources: a diagram of Table page, One table per kind of object, Column: source and dash rule, API server, Same columns in CSV and workbook, drawn inside Your browser, VirtLens, OpenShift cluster.](images/reference-tables.drawio.svg)

[Download the diagram](images/reference-tables.drawio.svg) to open and edit it in draw.io.

Bold labels show what a table page describes. Grey frames show the surrounding context.

1. A table lists one kind of object.
2. Each column states where its value comes from.
3. The screen, the CSV file and the workbook use the same columns.

This page is made from VirtLens's own registries, so it always matches the version that you run.

## Terms used in this page

- **Row**: one line of the table. The first section of this page says what a row is.
- **Resource**: a kind of Kubernetes object, named by its plural name and API group, such as `limitranges`. VirtLens lists it with your own token.
- **Key**: the short name of a column, such as `status`. A filter and a search token use it.
- **Dash**: how an empty cell looks (`–`). It means that the value is not known, or that there is nothing to show. It is never 0.
- **not known**: VirtLens could not find out the value, for example because your rights do not allow it to read the object. The cell or the table says why.
- **None**: there is nothing to show, for example a VM that has no backup.

## Where the rows come from

- **Rows:** one per object listed from `limitranges`, read with your own token. You need the right to list it.

## When the table is not known

A dash (`–`) is how an empty cell looks. It means one of two things: VirtLens could not find out the value (not known), or there is nothing to show (none). It is empty in a CSV file and a workbook, and it is never 0. Each column section says when its cell is a dash and which of the two it means. See [what a dash means](not-known.md). The whole table can also be not known, and then it shows one of these sentences:

- **The cluster does not serve it:** limitranges is not installed on this cluster (the cluster does not serve it), so there is nothing to list here.
- **Your rights do not allow listing it:** Not readable: your rights do not allow listing limitranges. The notice at the top of the page says which role would allow it.

With several clusters, a table read across them has a first column, **Cluster**: The cluster the row was read from: the name in the clusters file.

## Columns (part 1 of 2)

### Namespace

The namespace the limit range is in.

- **Key:** `namespace`
- **Where the value comes from:** `metadata.namespace` of the LimitRange.
- **When the cell is a dash:** Never. A LimitRange is always in a namespace.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** searched as text, anywhere in the cell, ignoring case.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Namespace`.

### Limit range

The name of the LimitRange.

- **Key:** `name`
- **Where the value comes from:** `metadata.name` of the LimitRange.
- **When the cell is a dash:** Never. Every object has a name.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** searched as text, anywhere in the cell, ignoring case.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Limit range`.

### Type

What the limit applies to: Container, Pod or PersistentVolumeClaim.

- **Key:** `type`
- **Where the value comes from:** `spec.limits`\[\].type of the LimitRange.
- **When the cell is a dash:** Not known for a LimitRange that has no limits, or an entry that names no type.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Type`.

### Resource

The resource the limit is about, such as cpu, memory or storage.

- **Key:** `resource`
- **Where the value comes from:** A key found in default, defaultRequest, min, max or maxLimitRequestRatio of the entry in `spec.limits`.
- **When the cell is a dash:** Not known for a LimitRange that has no limits. It then gets one row.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Resource`.

### Default

The limit a container gets when it sets none.

- **Key:** `default`
- **Where the value comes from:** `spec.limits`\[\].default of the LimitRange, for this resource.
- **When the cell is a dash:** Not known when the entry sets no default for this resource.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Default`.

### Default request

The request a container gets when it sets none.

- **Key:** `defaultRequest`
- **Where the value comes from:** `spec.limits`\[\].defaultRequest of the LimitRange, for this resource.
- **When the cell is a dash:** Not known when the entry sets no default request for this resource.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Default request`.


## Columns (part 2 of 2)

### Min

The least a container, pod or claim may ask for.

- **Key:** `min`
- **Where the value comes from:** `spec.limits`\[\].min of the LimitRange, for this resource.
- **When the cell is a dash:** Not known when the entry sets no minimum for this resource.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Min`.

### Max

The most a container, pod or claim may ask for.

- **Key:** `max`
- **Where the value comes from:** `spec.limits`\[\].max of the LimitRange, for this resource.
- **When the cell is a dash:** Not known when the entry sets no maximum for this resource.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Max`.

### Max limit/request ratio

The most a limit may exceed the request, as a multiple.

- **Key:** `maxLimitRequestRatio`
- **Where the value comes from:** `spec.limits`\[\].maxLimitRequestRatio of the LimitRange, for this resource.
- **When the cell is a dash:** Not known when the entry sets no ratio for this resource.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Max limit/request ratio`.

### Console

Link to the limit range in the OpenShift web console. Empty when the console address could not be read.

- **Key:** `console`
- **Where the value comes from:** The web console address (Console `status.consoleURL`, an http or https address only) joined to the kind, namespace and name of the limit range.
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
