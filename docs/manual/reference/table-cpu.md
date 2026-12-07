# Read the CPU table in VirtLens: columns and sources

One row per virtual machine. This page describes all 18 columns. Each column names its source. Each column says where its value comes from.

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

One row per virtual machine. It shows how the VM's vCPUs are arranged and set up (sockets, cores, threads, pinning, requests and limits) next to the CPU the VM uses.

## Where the rows come from

- **Rows:** one per object listed from `virtualmachines.kubevirt.io`, read with your own token. You need the right to list it.
- **RVTools layout:** the rows are written to the RVTools sheet `vCPU`.

## When the table is not known

A dash (`–`) is how an empty cell looks. It means one of two things: VirtLens could not find out the value (not known), or there is nothing to show (none). It is empty in a CSV file and a workbook, and it is never 0. Each column section says when its cell is a dash and which of the two it means. See [what a dash means](not-known.md). The whole table can also be not known, and then it shows one of these sentences:

- **The cluster does not serve it:** `virtualmachines.kubevirt.io` is not installed on this cluster (the cluster does not serve it), so there is nothing to list here.
- **Your rights do not allow listing it:** Not readable: your rights do not allow listing `virtualmachines.kubevirt.io`. The notice at the top of the page says which role would allow it.

With several clusters, a table read across them has a first column, **Cluster**: The cluster the row was read from: the name in the clusters file.

## Columns (part 1 of 5)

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

### Sockets

Virtual sockets the guest runs with, or the VM's setting when it is not running. A part the cluster leaves out counts as 1. Empty when only a vCPU count is set, because that does not say how they are arranged.

- **Key:** `sockets`
- **Where the value comes from:** The first of these that sets sockets, cores or threads: VirtualMachineInstance `status.currentCPUTopology`; VirtualMachine `spec.template.spec.domain.cpu`; VirtualMachineInstance `spec.domain.cpu`. A part that it leaves out counts as 1.
- **When the cell is a dash:** When none of them sets a topology, for example when only a vCPU count comes from an instance type or a CPU request.
- **Type:** whole number.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Sockets`. The RVTools layout writes it as `Sockets`.

### Cores

Cores in each virtual socket. Empty when only a vCPU count is set.

- **Key:** `cores`
- **Where the value comes from:** The first of these that sets sockets, cores or threads: VirtualMachineInstance `status.currentCPUTopology`; VirtualMachine `spec.template.spec.domain.cpu`; VirtualMachineInstance `spec.domain.cpu`. A part that it leaves out counts as 1.
- **When the cell is a dash:** When none of them sets a topology, for example when only a vCPU count comes from an instance type or a CPU request.
- **Type:** whole number.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Cores`. The RVTools layout writes it as `Cores p/s`.

### Threads

Threads in each core. Empty when only a vCPU count is set.

- **Key:** `threads`
- **Where the value comes from:** The first of these that sets sockets, cores or threads: VirtualMachineInstance `status.currentCPUTopology`; VirtualMachine `spec.template.spec.domain.cpu`; VirtualMachineInstance `spec.domain.cpu`. A part that it leaves out counts as 1.
- **When the cell is a dash:** When none of them sets a topology, for example when only a vCPU count comes from an instance type or a CPU request.
- **Type:** whole number.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Threads`.


## Columns (part 2 of 5)

### vCPUs

Running vCPUs when the VM runs; configured vCPUs otherwise. Sockets times cores times threads when those are known.

- **Key:** `vcpus`
- **Where the value comes from:** VirtualMachineInstance `status.currentCPUTopology` (sockets times cores times threads) when the VM runs; otherwise the configured vCPUs, see vCPUs configured. The running instance wins when both exist.
- **When the cell is a dash:** When the instance reports no current topology and no configured vCPU count can be found.
- **Type:** whole number.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `vCPUs`. The RVTools layout writes it as `CPUs`.

### vCPUs configured

vCPUs the VM is set to have. Differs from vCPUs while a change waits for the guest or cannot be applied.

- **Key:** `vcpusConfigured`
- **Where the value comes from:** The first of these that gives a number: VirtualMachine `spec.template.spec.domain.cpu` (sockets times cores times threads); the instance type `spec.cpu.guest`; `spec.template.spec.domain.resources.requests.cpu` rounded up; then the same cpu and request fields of the running VirtualMachineInstance `spec.domain`. The instance type is read from the controller revision the VM names when it can be read, else from the live instance type.
- **When the cell is a dash:** When none of those places gives a vCPU count.
- **Type:** whole number.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `vCPUs configured`.

### Max sockets

The most sockets CPU hot-plug may add. Empty when nothing sets it.

- **Key:** `maxSockets`
- **Where the value comes from:** `spec.domain.cpu.maxSockets` of the running VirtualMachineInstance when the running instance has a domain spec, else of the VirtualMachine template; then the instance type `spec.cpu.maxSockets`. The first one greater than 0 wins.
- **When the cell is a dash:** When none of them sets it.
- **Type:** whole number.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Max sockets`.

### CPU model

The CPU model of the VM or its running instance. For a VM that is not running and sets none, the cluster default (the KubeVirt object's cpuModel, else host-model), marked as such. Empty when that object cannot be read.

- **Key:** `model`
- **Where the value comes from:** `spec.domain.cpu.model` of the running VirtualMachineInstance when the running instance has a domain spec, else of the VirtualMachine template, then the instance type `spec.cpu.model`. For a VM that is not running and sets none, the cluster default: KubeVirt `spec.configuration.cpuModel`, else host-model, shown with (cluster default) after it.
- **When the cell is a dash:** When a running instance reports no model; or the VM is not running, sets none and the KubeVirt object cannot be read; or the VM names an instance type that cannot be read.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `CPU model`.


## Columns (part 3 of 5)

### Dedicated CPUs

Whether each vCPU is pinned to a host CPU for this VM alone. Empty when the VM's instance type cannot be read.

- **Key:** `dedicatedCPUs`
- **Where the value comes from:** dedicatedCpuPlacement in `spec.domain.cpu` of the running VirtualMachineInstance when the running instance has a domain spec, else of the VirtualMachine template; or dedicatedCPUPlacement in the instance type `spec.cpu`. Yes when either is true; No when every place is known and none is true.
- **When the cell is a dash:** When the VM names an instance type that cannot be read and has no running instance, because the type may turn it on.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Dedicated CPUs`.

### Isolated emulator thread

Whether QEMU's own thread gets a host CPU of its own. Empty when the VM's instance type cannot be read.

- **Key:** `isolateEmulatorThread`
- **Where the value comes from:** isolateEmulatorThread in `spec.domain.cpu` of the running VirtualMachineInstance when the running instance has a domain spec, else of the VirtualMachine template; or in the instance type `spec.cpu`. Yes when either is true; No when every place is known and none is true.
- **When the cell is a dash:** When the VM names an instance type that cannot be read and has no running instance, because the type may turn it on.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Isolated emulator thread`.

### NUMA

Whether the guest's NUMA layout follows the host's. Empty when the VM's instance type cannot be read.

- **Key:** `numa`
- **Where the value comes from:** `numa.guestMappingPassthrough` in `spec.domain.cpu` of the running VirtualMachineInstance when the running instance has a domain spec, else of the VirtualMachine template; or in the instance type `spec.cpu`. When present it shows Guest mapping passthrough; otherwise No when every place is known.
- **When the cell is a dash:** When the VM names an instance type that cannot be read and has no running instance, because the type may set it.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `NUMA`.

### CPU request

The CPU the VM asks the scheduler for. Empty when the VM sets none.

- **Key:** `requests`
- **Where the value comes from:** `resources.requests.cpu` in `spec.domain` of the running VirtualMachineInstance when the running instance has a domain spec, else of the VirtualMachine template.
- **When the cell is a dash:** When the VM sets no CPU request, or the value is not a positive quantity.
- **Type:** number of cores, kept as whole millicores, so 95500 is 95.5 cores. A CSV file holds the decimal.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `CPU request (cores)`.


## Columns (part 4 of 5)

### CPU limit

The most CPU the VM may use. Empty when the VM sets none.

- **Key:** `limits`
- **Where the value comes from:** `resources.limits.cpu` in `spec.domain` of the running VirtualMachineInstance when the running instance has a domain spec, else of the VirtualMachine template.
- **When the cell is a dash:** When the VM sets no CPU limit, or the value is not a positive quantity.
- **Type:** number of cores, kept as whole millicores, so 95500 is 95.5 cores. A CSV file holds the decimal.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `CPU limit (cores)`.

### CPU used

CPU the VM used over the last five minutes, in cores, from Prometheus. Empty when the VM is not running or Prometheus has no figure for it.

- **Key:** `usage`
- **Where the value comes from:** Prometheus, template m1-cpu-used: the rate over five minutes of `kubevirt_vmi_cpu_usage_seconds_total`, summed for the VM.
- **When the cell is a dash:** When the VM has no running instance, Prometheus was not read, or Prometheus has no series for it.
- **Type:** number of cores, kept as whole millicores, so 95500 is 95.5 cores. A CSV file holds the decimal.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `CPU used (cores)`.

### CPU ready %

How long the VM's vCPUs waited in the host's run queue for a CPU, as a percent of one vCPU's time, over the last five minutes. Linux guests show the same wait as steal time; VMware calls it ready time. Empty when the VM is not running or Prometheus has no figure for it.

- **Key:** `ready`
- **Where the value comes from:** Prometheus, template m2-cpu-ready: 100 times the rate over five minutes of `kubevirt_vmi_vcpu_delay_seconds_total`, summed for the VM, divided by the number of vCPUs.
- **When the cell is a dash:** When the VM has no running instance, Prometheus was not read, or Prometheus has no series for it.
- **Type:** decimal number, kept as whole hundredths, so 320 is 3.2. A CSV file holds the decimal.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `CPU ready %`.

### Node

The node the VM runs on. Empty when the VM is not running. Opens the node in the Nodes table.

- **Key:** `node`
- **Where the value comes from:** VirtualMachineInstance `status.nodeName`.
- **When the cell is a dash:** When the VM has no running instance, or the instance has no node name yet. A stopped VM has no node.
- **Type:** text that names an object of another table.
- **Opens:** the [Nodes](table-nodes.md) table, filtered to rows whose Node equals the cell.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Node`. The RVTools layout writes it as `Host`.


## Columns (part 5 of 5)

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
