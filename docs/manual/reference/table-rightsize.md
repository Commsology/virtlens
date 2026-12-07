# Read the right-sizing table in VirtLens: columns and sources

One row is one VM. This page describes all 16 columns. Each column names its source. Each column says where its value comes from.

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

One row is one VM. The table compares what each VM has with what it used over the window, and lists VMs that could have fewer vCPUs or less memory, or that have been stopped for a long time.

This is the table of the [Right-sizing report](report-rightsize.md). The report summarises this table in numbers.

## Where the rows come from

- **Rows:** one per object listed from `virtualmachines.kubevirt.io`, read with your own token. You need the right to list it.

## When the table is not known

A dash (`–`) is how an empty cell looks. It means one of two things: VirtLens could not find out the value (not known), or there is nothing to show (none). It is empty in a CSV file and a workbook, and it is never 0. Each column section says when its cell is a dash and which of the two it means. See [what a dash means](not-known.md). The whole table can also be not known, and then it shows one of these sentences:

- **The cluster does not serve it:** `virtualmachines.kubevirt.io` is not installed on this cluster (the cluster does not serve it), so there is nothing to list here.
- **Your rights do not allow listing it:** Not readable: your rights do not allow listing `virtualmachines.kubevirt.io`. The notice at the top of the page says which role would allow it.

With several clusters, a table read across them has a first column, **Cluster**: The cluster the row was read from: the name in the clusters file.

## Columns (part 1 of 4)

### VM

Opens the VM in the VMs table.

- **Key:** `vm`
- **Where the value comes from:** The name column of the VMs table (`metadata.name` of the VirtualMachine).
- **When the cell is a dash:** Never. Every VM has a name.
- **Type:** text that names an object of another table.
- **Opens:** the [Virtual machines](table-vms.md) table, filtered to rows whose VM equals the cell.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `VM`.

### Namespace

The namespace the VM is in.

- **Key:** `namespace`
- **Where the value comes from:** The namespace column of the VMs table (`metadata.namespace` of the VirtualMachine).
- **When the cell is a dash:** Never. Every VM has a namespace.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Namespace`.

### Status

The VM's printable status as OpenShift reports it.

- **Key:** `status`
- **Where the value comes from:** The status column of the VMs table: `status.printableStatus` of the VirtualMachine.
- **When the cell is a dash:** A dash when the VirtualMachine has no printable status.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Status`.

### vCPUs

The vCPUs the VM has now when it runs, or its configured vCPUs.

- **Key:** `vcpus`
- **Where the value comes from:** The vCPUs column of the VMs table: the running instance's `status.currentCPUTopology` when there is one, else the VM's configured vCPUs.
- **When the cell is a dash:** A dash when the VM has no running instance and its configured vCPUs cannot be worked out.
- **Type:** whole number.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `vCPUs`.

### CPU 95th percentile

The CPU the VM used, in cores, that it stayed under for 95 % of the window, read in five-minute steps. Empty when the figures needed are not known; the Basis column says why.

- **Key:** `cpuP95`
- **Where the value comes from:** The 95th percentile of the VM's CPU use in cores, from Prometheus over the report's window, read in five-minute steps. Only for a VM that is Running or Migrating.
- **When the cell is a dash:** Empty (shown as a dash) for a VM that is not running, when usage could not be read, when Prometheus has no series or too little data for the VM, or when the CPU query failed. The Basis column says why.
- **Type:** number of cores, kept as whole millicores, so 95500 is 95.5 cores. A CSV file holds the decimal.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `CPU 95th percentile (cores)`.


## Columns (part 2 of 4)

### CPU 95th percentile %

The 95th percentile as a percent of the VM's vCPUs. Empty when the figures needed are not known; the Basis column says why.

- **Key:** `cpuP95Percent`
- **Where the value comes from:** The CPU 95th percentile divided by the VM's vCPUs from the VMs table, as a percent.
- **When the cell is a dash:** A dash when the CPU 95th percentile is not known or the VM's vCPUs are not known.
- **Type:** decimal number, kept as whole hundredths, so 320 is 3.2. A CSV file holds the decimal.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `CPU 95th percentile %`.

### Memory

The guest's memory.

- **Key:** `memory`
- **Where the value comes from:** The memory column of the VMs table: the running guest's `status.memory.guestCurrent` when there is one, else the VM's configured memory.
- **When the cell is a dash:** A dash when the VM has no running instance and its configured memory cannot be worked out.
- **Type:** size in bytes. The screen shows it in KiB, MiB or GiB; a CSV file and a workbook hold the number of bytes.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Memory (bytes)`.

### Memory used (average)

The memory in use inside the guest, averaged over the window: the guest's total minus its MemAvailable, from its own counters. Never the size of the VM's process on the host. Empty when the figures needed are not known; the Basis column says why.

- **Key:** `memUsed`
- **Where the value comes from:** The guest's own counters from Prometheus: its total memory minus its MemAvailable, averaged over the report's window. Only for a VM that is Running or Migrating.
- **When the cell is a dash:** Empty (shown as a dash) for a VM that is not running, when usage could not be read, when Prometheus has too little data for the VM, or when the guest reports no memory counters. The Basis column says why.
- **Type:** size in bytes. The screen shows it in KiB, MiB or GiB; a CSV file and a workbook hold the number of bytes.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Memory used (average) (bytes)`.

### Memory used %

The average memory used as a percent of the guest's memory. Empty when the figures needed are not known; the Basis column says why.

- **Key:** `memUsedPercent`
- **Where the value comes from:** The average memory used divided by the VM's memory from the VMs table, as a percent.
- **When the cell is a dash:** A dash when the average memory used is not known or the VM's memory is not known.
- **Type:** decimal number, kept as whole hundredths, so 320 is 3.2. A CSV file holds the decimal.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Memory used %`.


## Columns (part 3 of 4)

### vCPU suggestion

Fewer vCPUs when the 95th percentile is less than the CPU line, which is VirtLens's own threshold. Empty when the figures needed are not known; the Basis column says why.

- **Key:** `vcpuSuggestion`
- **Where the value comes from:** Rule: Fewer vCPUs when the CPU 95th percentile is less than the CPU line (a share of the VM's vCPUs) and the VM has more than one vCPU; otherwise Within threshold.
- **When the cell is a dash:** A dash when the VM is not running, or when its CPU 95th percentile or its vCPUs are not known.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `vCPU suggestion`.

### Memory suggestion

Less memory when the average memory used is less than the memory line, which is VirtLens's own threshold. Empty when the figures needed are not known; the Basis column says why.

- **Key:** `memorySuggestion`
- **Where the value comes from:** Rule: Less memory when the average memory used is less than the memory line (a share of the VM's memory); otherwise Within threshold.
- **When the cell is a dash:** A dash when the VM is not running, or when its average memory used or its memory are not known.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Memory suggestion`.

### Stopped state

Whether a stopped VM has been stopped for longer than the threshold, worked out from when its Ready condition last changed, or never started: its Ready condition has not changed since it was made. Stopped, since not known when the cluster gives no such time.

- **Key:** `lifecycle`
- **Where the value comes from:** Worked out for a VM whose status is Stopped from the time the VirtualMachine's Ready condition (`status.conditions`) last changed to False, and from the VM's creation time. Any other VM is Not stopped.
- **When the cell is a dash:** Never. The column always holds a word; Stopped, since not known is the word for a stopped VM with no usable time.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Stopped state`.


## Columns (part 4 of 4)

### Stopped for

Time since a stopped VM's Ready condition last changed. Empty for a VM that is not stopped, one never started, and one with no such time.

- **Key:** `stoppedFor`
- **Where the value comes from:** The time the cluster snapshot was taken minus the lastTransitionTime of the VirtualMachine's Ready condition, for a stopped VM.
- **When the cell is a dash:** Empty (shown as a dash) for a VM that is not stopped, one never started, and a stopped VM with no usable Ready condition time.
- **Type:** length of time in seconds.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Stopped for (seconds)`.

### Suggestions

Every suggestion for the VM, or None. Empty when a figure needed to judge a running VM is not known.

- **Key:** `suggestions`
- **Where the value comes from:** Every suggestion for the VM joined: Stopped past the threshold, Never started, Fewer vCPUs, Less memory. None when there is none.
- **When the cell is a dash:** A dash when the VM is running and a figure needed to judge it is not known and no suggestion was found.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Suggestions`.

### Basis

How much data the suggestions rest on, or why they cannot be made.

- **Key:** `basis`
- **Where the value comes from:** A sentence the report writes: how much usage data the suggestions rest on, or why they cannot be made.
- **When the cell is a dash:** Never. Every row has a sentence.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Basis`.

### Console

Link to the VM in the OpenShift web console. Empty when the console address could not be read.

- **Key:** `console`
- **Where the value comes from:** The web console address (Console `status.consoleURL`, an http or https address only) joined to the kind, namespace and name of the VM.
- **When the cell is a dash:** When the console address cannot be read or is not an http or https address, or when the row stands for something that has no page in the console.
- **Type:** web address.
- **Filter:** none.
- **Sort:** no.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Console`.


## Next steps

- [Find a VirtLens table and read its columns and sources](reference-tables.md)
- [Read the right-sizing report in VirtLens](report-rightsize.md)
- [Filter a VirtLens table with key:value search tokens](search-tokens.md)
- [Save, import and share a view of a VirtLens table](saved-views.md)
- [Find why VirtLens shows Not known or a dash in a cell](troubleshoot-not-known.md)
- [Export the VirtLens inventory to an Excel workbook](tutorial-export-workbook.md)
