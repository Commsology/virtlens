# Read the platform operators table in VirtLens: every column

This page describes the Platform operators table of VirtLens: what a row is, where the rows come from, and where each column gets its value.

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

One row for each platform operator component VirtLens knows (the OpenShift Virtualization objects, the Migration Toolkit for Virtualization, OADP, NMState, the descheduler and the node failure operators), and one row for each ClusterServiceVersion that OLM installed. It shows whether each is installed and healthy.

## Where the rows come from

- **Rows:** made from results over several kinds of object, not from one list. Each column gives its own source.

## When the table is not known

A dash (`–`) is how an empty cell looks. It means one of two things: VirtLens could not find out the value (not known), or there is nothing to show (none). It is empty in a CSV file and a workbook, and it is never 0. Each column section says when its cell is a dash and which of the two it means. See [what a dash means](not-known.md). The whole table can also be not known, and then it shows one of these sentences:

- **Not built from one resource:** the table has no single resource that can be missing. Its note, when it has one, says what could not be read.

With several clusters, a table read across them has a first column, **Cluster**: The cluster the row was read from: the name in the clusters file.

## Columns (part 1 of 4)

### Operator

The operator that owns the component: OpenShift Virtualization, the Migration Toolkit for Virtualization, OADP, NMState, the descheduler, or one of the node failure operators (Node Health Check, Self Node Remediation, Fence Agents Remediation, Node Maintenance). Empty for a ClusterServiceVersion of an operator VirtLens does not know.

- **Key:** `operator`
- **Where the value comes from:** A fixed product name for each component in the code. For a ClusterServiceVersion, the product whose name prefix matches the start of its `metadata.name`.
- **When the cell is a dash:** For a ClusterServiceVersion of an operator VirtLens does not know.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Operator`.

### Kind

The kind of the object that says whether the component runs, or ClusterServiceVersion for an installed operator.

- **Key:** `kind`
- **Where the value comes from:** A fixed kind for each component (for example HyperConverged or NodeHealthCheck), or ClusterServiceVersion for an installed operator.
- **When the cell is a dash:** Never. Every row has a kind.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Kind`.

### Name

The name of the object the row is about.

- **Key:** `name`
- **Where the value comes from:** `metadata.name` of the object, or of the ClusterServiceVersion.
- **When the cell is a dash:** For a row that has no object: the kind is not installed, you may not list it, the bundle never listed it, or no instance exists.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** searched as text, anywhere in the cell, ignoring case.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Name`.

### Namespace

The namespace of the object the row is about.

- **Key:** `namespace`
- **Where the value comes from:** `metadata.namespace` of the object, or of the ClusterServiceVersion.
- **When the cell is a dash:** For a row that has no object: the kind is not installed, you may not list it, the bundle never listed it, or no instance exists. Also for an object that is not in a namespace.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** searched as text, anywhere in the cell, ignoring case.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Namespace`.


## Columns (part 2 of 4)

### Installed

Installed; Not installed when the cluster does not serve the kind; No instance when the kind is there but nothing was created from it. Empty when you may not list it.

- **Key:** `installed`
- **Where the value comes from:** A rule. Not installed when the cluster does not serve the kind. No instance when the kind is served but nothing was created from it. Installed when at least one object exists. A ClusterServiceVersion row is always Installed.
- **When the cell is a dash:** When you may not list the kind, or a recorded bundle never listed it.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Installed`.

### Version

From the operator's ClusterServiceVersion; when that could not be read, the version the object itself reports.

- **Key:** `version`
- **Where the value comes from:** `spec.version` of the ClusterServiceVersion whose name starts with the component's operator name; when none was read, the object's own figure: the `status.versions` entry named operator, else `status.observedVersion`, `status.observedKubeVirtVersion` or `status.operatorVersion`, the first that is present. A ClusterServiceVersion row shows its own `spec.version`.
- **When the cell is a dash:** When neither the ClusterServiceVersion nor the object gives a version, and when the row has no object.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Version`.

### Phase

The phase the object reports (Deployed, Succeeded, Failed...). Not every operator sets one.

- **Key:** `phase`
- **Where the value comes from:** The object's `status.phase`, or the ClusterServiceVersion's `status.phase`.
- **When the cell is a dash:** When the object reports no phase (not every operator sets one), and when the row has no object.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Phase`.


## Columns (part 3 of 4)

### Status

Degraded when the Degraded condition is true; Unavailable when Available is false; Progressing when Progressing is true; Available when Available is true. Empty when the object has none of these conditions. A DataProtectionApplication has one condition, Reconciled: Degraded when it is false, Available when it is true. A NodeHealthCheck is Available while its phase is Enabled or Remediating and Degraded while it is Disabled or Paused, because it starts no remediation then. The templates and maintenance requests have no status; read the operator's ClusterServiceVersion row.

- **Key:** `status`
- **Where the value comes from:** A rule over `status.conditions`: Degraded when Degraded is True, else Unavailable when Available is False, else Progressing when Progressing is True, else Available when Available is True. A DataProtectionApplication uses its Reconciled condition. A NodeHealthCheck uses `status.phase`. A ClusterServiceVersion row maps `status.phase`: Succeeded is Available, Failed is Degraded, Pending, InstallReady, Installing, Replacing and Deleting are Progressing.
- **When the cell is a dash:** When the object has none of the conditions the rule reads. Always for ForkliftController, the descheduler, the remediation templates and NodeMaintenance, which have no summary condition VirtLens reads. Also when the row has no object.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Status`.

### Conditions

The conditions the object reports, as type=status pairs.

- **Key:** `conditions`
- **Where the value comes from:** The object's `status.conditions` as type=status pairs. For a ClusterServiceVersion row, the phase and reason of the last entry of `status.conditions`.
- **When the cell is a dash:** When the object has no conditions, and when the row has no object.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Conditions`.

### Message

What the operator said about the condition that decided Status, when it is not Available, with addresses replaced.

- **Key:** `message`
- **Where the value comes from:** The message of the condition that decided Status, with addresses replaced. For a ClusterServiceVersion row, `status.message`.
- **When the cell is a dash:** When Status is Available, when the deciding condition has no message, and when the row has no object.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Message`.

### ClusterServiceVersion

The installed operator's ClusterServiceVersion. When two exist (an upgrade in progress), the one that has succeeded.

- **Key:** `csv`
- **Where the value comes from:** `metadata.name` of the ClusterServiceVersion whose name starts with the component's operator name. If several match, the one in phase Succeeded, otherwise the last one read.
- **When the cell is a dash:** When no matching ClusterServiceVersion was read (or they could not be read), when the row has no object, and always for a ClusterServiceVersion row.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `ClusterServiceVersion`.


## Columns (part 4 of 4)

### Console

Link to the operator's object in the OpenShift web console. Empty when the console address could not be read.

- **Key:** `console`
- **Where the value comes from:** The web console address (Console `status.consoleURL`, an http or https address only) joined to the kind, namespace and name of the operator's object.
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
