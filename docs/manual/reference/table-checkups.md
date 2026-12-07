# Read the checkups table in VirtLens: columns and sources

One row per KubeVirt checkup result that VirtLens can see: a ConfigMap that carries the label kiagnose/checkup-type, with its Job. Each column names its source.

![Read a VirtLens table page: rows, columns and sources: a diagram of Table page, One table per kind of object, Column: source and dash rule, API server, Same columns in CSV and workbook, drawn inside Your browser, VirtLens, OpenShift cluster.](images/reference-tables.drawio.svg)

[Download the diagram](images/reference-tables.drawio.svg) to open and edit it in draw.io.

Bold labels show what a table page describes. Grey frames show the surrounding context.

1. A table lists one kind of object.
2. Each column states where its value comes from.
3. The screen, the CSV file and the workbook use the same columns.

This page is made from VirtLens's own registries, so it always matches the version that you run.

## Terms used in this page

- **Row**: one line of the table. The first section of this page says what a row is.
- **Resource**: a kind of Kubernetes object, named by its plural name and API group, such as `configmaps`. VirtLens lists it with your own token.
- **Key**: the short name of a column, such as `status`. A filter and a search token use it.
- **Dash**: how an empty cell looks (`–`). It means that the value is not known, or that there is nothing to show. It is never 0.
- **not known**: VirtLens could not find out the value, for example because your rights do not allow it to read the object. The cell or the table says why.
- **None**: there is nothing to show, for example a VM that has no backup.

One row per KubeVirt checkup result that VirtLens can see: a ConfigMap that carries the label kiagnose/checkup-type, with its Job. It shows whether each checkup passed and, if not, why.

## Where the rows come from

- **Rows:** one per object listed from `configmaps`, read with your own token. You need the right to list it.
- **Better with:** `jobs.batch`. Without the right to list it, the table is partly shown: a run that has not written a result is Not known, because its Job cannot be seen.

## When the table is not known

A dash (`–`) is how an empty cell looks. It means one of two things: VirtLens could not find out the value (not known), or there is nothing to show (none). It is empty in a CSV file and a workbook, and it is never 0. Each column section says when its cell is a dash and which of the two it means. See [what a dash means](not-known.md). The whole table can also be not known, and then it shows one of these sentences:

- **The cluster does not serve it:** configmaps is not installed on this cluster (the cluster does not serve it), so there is nothing to list here.
- **Your rights do not allow listing it:** Not readable: your rights do not allow listing configmaps. The notice at the top of the page says which role would allow it.

With several clusters, a table read across them has a first column, **Cluster**: The cluster the row was read from: the name in the clusters file.

### When your rights do not allow listing `jobs.batch`

Partly shown: your rights do not allow listing `jobs.batch`, so a run that has not written a result is Not known, because its Job cannot be seen. The notice at the top of the page says which role would allow it.

## Columns (part 1 of 3)

### Namespace

The namespace the checkup ran in, which is where its input and result ConfigMap is.

- **Key:** `namespace`
- **Where the value comes from:** `metadata.namespace` of the checkup's ConfigMap.
- **When the cell is a dash:** Never. A ConfigMap is always in a namespace.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** searched as text, anywhere in the cell, ignoring case.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Namespace`.

### Name

The name of the checkup's ConfigMap: its input, and where the checkup writes its result.

- **Key:** `name`
- **Where the value comes from:** `metadata.name` of the checkup's ConfigMap.
- **When the cell is a dash:** Never. Every object has a name.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** searched as text, anywhere in the cell, ignoring case.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Name`.

### Checkup

Which checkup: Network latency, Storage, or, for another checkup that carries the same label, the label's own value. Only ConfigMaps and Jobs that carry the label kiagnose/checkup-type are read: the OpenShift console and VirtLens both set it, and a checkup made by hand without it is not listed.

- **Key:** `checkup`
- **Where the value comes from:** The label kiagnose/checkup-type of the ConfigMap, shown as Network latency or Storage for the two known values, otherwise as written.
- **When the cell is a dash:** Not known when the ConfigMap's label has no value.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Checkup`.

### State

Succeeded or Failed only when the checkup itself wrote a completion time and a succeeded value of true or false. Running: it reported that it started and its Job is still going. Starting: the Job is under three minutes old. Not started: the Job is older and the checkup never reported a start, which is an image that cannot be pulled, a pod that cannot run, a quota or a missing service account. Timed out: the Job passed its deadline. Failed to run: the Job failed without a result. Ended without a result: the Job finished and wrote none. Not known: VirtLens cannot tell, and the reason says why. Never Succeeded without the checkup's own word.

- **Key:** `state`
- **Where the value comes from:** Worked out by VirtLens from the ConfigMap's data and the checkup's Job, with the rules in the Help text.
- **When the cell is a dash:** Never. Every result gets a state; Not known is itself a state.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `State`.


## Columns (part 2 of 3)

### Succeeded as written

`status.succeeded` exactly as the checkup wrote it. Empty when it wrote none.

- **Key:** `succeeded`
- **Where the value comes from:** The key `status.succeeded` in data of the ConfigMap, as written.
- **When the cell is a dash:** Not known when the checkup wrote none.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Succeeded as written`.

### Failure reason

`status.failureReason` exactly as the checkup wrote it. Empty when it wrote none, which is also what a success writes.

- **Key:** `failureReason`
- **Where the value comes from:** The key `status.failureReason` in data of the ConfigMap, as written.
- **When the cell is a dash:** Not known when the checkup wrote none, which is also what a success writes.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Failure reason`.

### Started

`status.startTimestamp`, in UTC. Empty when the checkup wrote none or it is not a time.

- **Key:** `started`
- **Where the value comes from:** The key `status.startTimestamp` in data of the ConfigMap, in UTC.
- **When the cell is a dash:** Not known when the checkup wrote none or the value is not a time.
- **Type:** date and time.
- **Filter:** none.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Started`.

### Completed

`status.completionTimestamp`, in UTC. Empty when the checkup wrote none or it is not a time.

- **Key:** `completed`
- **Where the value comes from:** The key `status.completionTimestamp` in data of the ConfigMap, in UTC.
- **When the cell is a dash:** Not known when the checkup wrote none or the value is not a time.
- **Type:** date and time.
- **Filter:** none.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Completed`.

### Checkup image

The image the checkup ran, with its version tag or digest: the one VirtLens recorded when it started the run, else the Job's. Empty when neither is there (a Job that was cleaned up).

- **Key:** `image`
- **Where the value comes from:** The annotation VirtLens set on the ConfigMap when it started the run; else the image of the first container of the checkup's Job.
- **When the cell is a dash:** Not known when neither is there, for example when the Job was cleaned up.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Checkup image`.


## Columns (part 3 of 3)

### Result

What the checkup wrote under `status.result`: for the network latency checkup the least, average and greatest latency and the two nodes, otherwise each key and value. Empty when it wrote none.

- **Key:** `summary`
- **Where the value comes from:** Worked out by VirtLens from the keys that start with `status.result`. in data of the ConfigMap. The network latency checkup gives least, average and greatest latency in milliseconds, the duration and the two nodes; any other result lists each key and value.
- **When the cell is a dash:** Not known when the checkup wrote no result.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Result`.

### Reason

Why the state is what it is, when the checkup's own result does not say.

- **Key:** `reason`
- **Where the value comes from:** Worked out by VirtLens together with State, from the ConfigMap and the Job.
- **When the cell is a dash:** Not known when the state is Succeeded, Failed, Running or Starting, because the result or the Job already says it.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Reason`.

### Run id

VirtLens's id for a run it started, the value of the label virtlens.io/checkup-run. Empty for a checkup it did not start.

- **Key:** `runId`
- **Where the value comes from:** The label `virtlens.io/checkup-run` of the ConfigMap, read only when the ConfigMap also carries VirtLens's managed-by label.
- **When the cell is a dash:** Not known for a checkup that VirtLens did not start.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Run id`.

### Started by

VirtLens when the ConfigMap carries VirtLens's managed-by label and a run id; otherwise Not VirtLens (the console, a person, another tool). Only a VirtLens run can be deleted from VirtLens.

- **Key:** `madeBy`
- **Where the value comes from:** VirtLens when the ConfigMap carries VirtLens's managed-by label and a run id, otherwise Not VirtLens.
- **When the cell is a dash:** Never. Every row is one or the other.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Started by`.

### Console

Link to the ConfigMap that holds the result in the OpenShift web console. Empty when the console address could not be read.

- **Key:** `console`
- **Where the value comes from:** The web console address (Console `status.consoleURL`, an http or https address only) joined to the kind, namespace and name of the ConfigMap that holds the result.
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
