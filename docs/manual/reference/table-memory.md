# Read the memory table in VirtLens: columns and sources

One row per virtual machine. It shows the memory the VM has, the memory it is set to have, the memory it asks for and how much of it the guest uses.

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
- **RVTools layout**: a workbook layout that tools built for RVTools can read. It is an export option, and the page names the RVTools sheet and heading of each value.

## Where the rows come from

- **Rows:** one per object listed from `virtualmachines.kubevirt.io`, read with your own token. You need the right to list it.
- **RVTools layout:** the rows are written to the RVTools sheet `vMemory`.

## When the table is not known

A dash (`–`) is how an empty cell looks. It means one of two things: VirtLens could not find out the value (not known), or there is nothing to show (none). It is empty in a CSV file and a workbook, and it is never 0. Each column section says when its cell is a dash and which of the two it means. See [what a dash means](not-known.md). The whole table can also be not known, and then it shows one of these sentences:

- **The cluster does not serve it:** `virtualmachines.kubevirt.io` is not installed on this cluster (the cluster does not serve it), so there is nothing to list here.
- **Your rights do not allow listing it:** Not readable: your rights do not allow listing `virtualmachines.kubevirt.io`. The notice at the top of the page says which role would allow it.

With several clusters, a table read across them has a first column, **Cluster**: The cluster the row was read from: the name in the clusters file.

## Columns (part 1 of 4)

### VM

Opens the VM's page.

- **Key:** `vm`
- **Where the value comes from:** VirtualMachine `metadata.name`.
- **When the cell is a dash:** Never. Every VM has a name.
- **Type:** text that names an object of another table.
- **Opens:** the [Virtual machines](table-vms.md) table, filtered to rows whose VM equals the cell.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `VM`. The RVTools layout writes it as `VM`.

### Namespace

The namespace the VM is in.

- **Key:** `namespace`
- **Where the value comes from:** VirtualMachine `metadata.namespace`.
- **When the cell is a dash:** Never. Every VM is in a namespace.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Namespace`.

### Memory

Memory the guest has now when the VM runs; configured memory otherwise.

- **Key:** `guest`
- **Where the value comes from:** VirtualMachineInstance `status.memory.guestCurrent` when it is greater than 0; otherwise the configured memory, see Memory configured. The running instance wins when both exist.
- **When the cell is a dash:** When the instance reports no current memory and no configured memory can be found.
- **Type:** size in bytes. The screen shows it in KiB, MiB or GiB; a CSV file and a workbook hold the number of bytes.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Memory (bytes)`. The RVTools layout writes it as `Size MiB`.

### Memory used

Memory in use inside the guest, from its own counters (the guest's total memory minus its MemAvailable, which counts reclaimable cache as free). Not known when the guest reports no such counters: the size of the VM's process on the host is not the guest's memory, and is in the Memory table's Host process size column. Empty when the VM is not running or Prometheus has no figure for it.

- **Key:** `used`
- **Where the value comes from:** Prometheus, template m3-mem-used: `kubevirt_vmi_memory_available_bytes` minus `kubevirt_vmi_memory_usable_bytes`, summed for the VM.
- **When the cell is a dash:** When the VM has no running instance, Prometheus was not read, or the guest reports no memory counters (no figure is shown then, never the host process size).
- **Type:** size in bytes. The screen shows it in KiB, MiB or GiB; a CSV file and a workbook hold the number of bytes.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Memory used (bytes)`.


## Columns (part 2 of 4)

### Memory used: why not known

Why Memory used is empty although the VM runs and Prometheus answered: the guest reports no memory statistics (balloon). Empty when Memory used has a figure.

- **Key:** `usedReason`
- **Where the value comes from:** A fixed sentence that VirtLens sets; it is not read from the cluster. It is set when the VM runs, Prometheus answered and Memory used has no figure.
- **When the cell is a dash:** When Memory used has a figure, the VM has no running instance, or Prometheus was not reached.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Memory used: why not known`.

### Host process size (includes hypervisor overhead)

The resident size of the VM's process on the host (the virt-launcher pod's QEMU). It includes the hypervisor's own overhead and the guest's caches, so it can be larger than the memory the guest has, and it is not the guest's memory in use. Empty when the VM is not running or Prometheus has no figure for it.

- **Key:** `hostResident`
- **Where the value comes from:** Prometheus, template m3-mem-resident: `kubevirt_vmi_memory_resident_bytes`, summed for the VM.
- **When the cell is a dash:** When the VM has no running instance, Prometheus was not read, or it has no series for the VM.
- **Type:** size in bytes. The screen shows it in KiB, MiB or GiB; a CSV file and a workbook hold the number of bytes.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Host process size (includes hypervisor overhead) (bytes)`.

### Memory configured

Memory the VM is set to have. Differs from Memory while a change waits for the guest.

- **Key:** `guestConfigured`
- **Where the value comes from:** The first of these that gives a size: VirtualMachine `spec.template.spec.domain.memory.guest`; the instance type `spec.memory.guest`; `spec.template.spec.domain.resources.requests.memory`; then the `memory.guest` and `requests.memory` of the running VirtualMachineInstance `spec.domain`. The instance type is read from the controller revision the VM names when it can be read, else from the live instance type.
- **When the cell is a dash:** When none of those places gives a size.
- **Type:** size in bytes. The screen shows it in KiB, MiB or GiB; a CSV file and a workbook hold the number of bytes.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Memory configured (bytes)`.

### Memory requested

The memory the running instance was asked to give the guest. Empty when the VM is not running.

- **Key:** `guestRequested`
- **Where the value comes from:** VirtualMachineInstance `status.memory.guestRequested`, when it is a positive size.
- **When the cell is a dash:** When the VM has no running instance, or the instance reports none.
- **Type:** size in bytes. The screen shows it in KiB, MiB or GiB; a CSV file and a workbook hold the number of bytes.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Memory requested (bytes)`.


## Columns (part 3 of 4)

### Max memory

The most memory hot-plug may give the guest. Empty when nothing sets it.

- **Key:** `maxGuest`
- **Where the value comes from:** `spec.domain.memory.maxGuest` of the running VirtualMachineInstance when the running instance has a domain spec, else of the VirtualMachine template; then the instance type `spec.memory.maxGuest`. The first positive size wins.
- **When the cell is a dash:** When none of them sets it.
- **Type:** size in bytes. The screen shows it in KiB, MiB or GiB; a CSV file and a workbook hold the number of bytes.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Max memory (bytes)`.

### Memory request

The memory the VM asks the scheduler for. Empty when the VM sets none.

- **Key:** `requests`
- **Where the value comes from:** `resources.requests.memory` in `spec.domain` of the running VirtualMachineInstance when the running instance has a domain spec, else of the VirtualMachine template.
- **When the cell is a dash:** When the VM sets no memory request, or the value is not a positive size.
- **Type:** size in bytes. The screen shows it in KiB, MiB or GiB; a CSV file and a workbook hold the number of bytes.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Memory request (bytes)`.

### Memory limit

The most memory the VM's pod may use. Empty when the VM sets none.

- **Key:** `limits`
- **Where the value comes from:** `resources.limits.memory` in `spec.domain` of the running VirtualMachineInstance when the running instance has a domain spec, else of the VirtualMachine template.
- **When the cell is a dash:** When the VM sets no memory limit, or the value is not a positive size.
- **Type:** size in bytes. The screen shows it in KiB, MiB or GiB; a CSV file and a workbook hold the number of bytes.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Memory limit (bytes)`.

### Huge pages

The huge page size the guest memory is backed with, or none. Empty when the VM's instance type cannot be read.

- **Key:** `hugepages`
- **Where the value comes from:** `spec.domain.memory.hugepages.pageSize` of the running VirtualMachineInstance when the running instance has a domain spec, else of the VirtualMachine template; then the instance type `spec.memory.hugepages.pageSize`. Shows none when nothing sets it and every place is known.
- **When the cell is a dash:** When nothing sets it and the VM names an instance type that cannot be read, with no running instance.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Huge pages`.


## Columns (part 4 of 4)

### Memory overcommit %

The cluster-wide setting from the HyperConverged object: how much of a VM's memory the scheduler counts, in percent. The same for every VM. Empty when the object cannot be read or does not set it.

- **Key:** `overcommitPercent`
- **Where the value comes from:** HyperConverged `spec.higherWorkloadDensity.memoryOvercommitPercentage`. The same figure is in every row.
- **When the cell is a dash:** When the HyperConverged object cannot be read or does not set a positive figure.
- **Type:** whole number.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Memory overcommit %`.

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
- [Filter a VirtLens table with key:value search tokens](search-tokens.md)
- [Save, import and share a view of a VirtLens table](saved-views.md)
- [Find why VirtLens shows Not known or a dash in a cell](troubleshoot-not-known.md)
- [Export the VirtLens inventory to an Excel workbook](tutorial-export-workbook.md)
