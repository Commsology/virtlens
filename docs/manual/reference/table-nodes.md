# Read the nodes table in VirtLens: columns and sources

One row per node of the cluster. It shows each node's role, health and size, how many VMs run on it, and how heavily it is loaded. Each column names its source.

![Read a VirtLens table page: rows, columns and sources: a diagram of Table page, One table per kind of object, Column: source and dash rule, API server, Same columns in CSV and workbook, drawn inside Your browser, VirtLens, OpenShift cluster.](images/reference-tables.drawio.svg)

[Download the diagram](images/reference-tables.drawio.svg) to open and edit it in draw.io.

Bold labels show what a table page describes. Grey frames show the surrounding context.

1. A table lists one kind of object.
2. Each column states where its value comes from.
3. The screen, the CSV file and the workbook use the same columns.

This page is made from VirtLens's own registries, so it always matches the version that you run.

## Terms used in this page

- **Row**: one line of the table. The first section of this page says what a row is.
- **Resource**: a kind of Kubernetes object, named by its plural name and API group, such as `nodes`. VirtLens lists it with your own token.
- **Key**: the short name of a column, such as `status`. A filter and a search token use it.
- **Dash**: how an empty cell looks (`–`). It means that the value is not known, or that there is nothing to show. It is never 0.
- **not known**: VirtLens could not find out the value, for example because your rights do not allow it to read the object. The cell or the table says why.
- **None**: there is nothing to show, for example a VM that has no backup.
- **RVTools layout**: a workbook layout that tools built for RVTools can read. It is an export option, and the page names the RVTools sheet and heading of each value.

## Where the rows come from

- **Rows:** one per object listed from `nodes`, read with your own token. You need the right to list it.
- **RVTools layout:** the rows are written to the RVTools sheet `vHost`.

## When the table is not known

A dash (`–`) is how an empty cell looks. It means one of two things: VirtLens could not find out the value (not known), or there is nothing to show (none). It is empty in a CSV file and a workbook, and it is never 0. Each column section says when its cell is a dash and which of the two it means. See [what a dash means](not-known.md). The whole table can also be not known, and then it shows one of these sentences:

- **The cluster does not serve it:** nodes is not installed on this cluster (the cluster does not serve it), so there is nothing to list here.
- **Your rights do not allow listing it:** Not readable: your rights do not allow listing nodes. The notice at the top of the page says which role would allow it.

With several clusters, a table read across them has a first column, **Cluster**: The cluster the row was read from: the name in the clusters file.

## Columns (part 1 of 8)

### Node

The node's name.

- **Key:** `name`
- **Where the value comes from:** Node `metadata.name`.
- **When the cell is a dash:** Never. Every node has a name.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** searched as text, anywhere in the cell, ignoring case.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Node`. The RVTools layout writes it as `Host`.

### Roles

From the node-role labels. None when the node has no role label.

- **Key:** `roles`
- **Where the value comes from:** Node labels that start with node-role.kubernetes.io/. The text after the slash is the role. Several roles are sorted and joined with commas.
- **When the cell is a dash:** Never. A node with no role label shows the word none.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Roles`.

### Status

The node's Ready condition. Cordoned means no new VMs are placed here.

- **Key:** `status`
- **Where the value comes from:** Node `status.conditions`, the condition of type Ready: True is Ready, False is Not ready, any other value is Unknown. The words cordoned are added when Node `spec.unschedulable` is true.
- **When the cell is a dash:** When the node reports no Ready condition.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Status`.

### CPU capacity

Logical processors the node reports.

- **Key:** `cpuCapacity`
- **Where the value comes from:** Node `status.capacity.cpu`.
- **When the cell is a dash:** When the node reports no `capacity.cpu`, or reports it as zero.
- **Type:** number of cores, kept as whole millicores, so 95500 is 95.5 cores. A CSV file holds the decimal.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `CPU capacity (cores)`.

### CPU allocatable

What is left for workloads after the node's own reservations. Overcommit is measured against this.

- **Key:** `cpuAllocatable`
- **Where the value comes from:** Node `status.allocatable.cpu`.
- **When the cell is a dash:** A dash when the node reports no `status.allocatable.cpu`, a value that cannot be read, or zero. Zero is not shown, so a missing figure and a zero figure look alike here.
- **Type:** number of cores, kept as whole millicores, so 95500 is 95.5 cores. A CSV file holds the decimal.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `CPU allocatable (cores)`.


## Columns (part 2 of 8)

### Sockets

Physical CPU sockets. No source VirtLens may use gives this number, so it is not known.

- **Key:** `sockets`
- **Where the value comes from:** No source. No object that VirtLens may read gives the number of physical CPU sockets, so the code never fills this column.
- **When the cell is a dash:** Always. The cell is never filled, so it always shows a dash.
- **Type:** whole number.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Sockets`.

### Cores

Physical cores on the whole node. Worked out only for a bare metal profile whose name gives its logical processors, when the node says whether hyper-threading is on. Otherwise not known.

- **Key:** `cores`
- **Where the value comes from:** Worked out from three facts the node states. First, the label `node.kubernetes.io/instance-type`: a bare metal name such as `bx2d-metal-96x384` ends in the number of logical processors (96) and the memory in GiB (384). Second, the label `feature.node.kubernetes.io/cpu-hardware_multithreading`: true means 2 threads per core and false means 1. Third, `status.capacity.cpu` of the Node, which must equal the number of logical processors in the name. Cores are the logical processors divided by the threads per core.
- **When the cell is a dash:** A dash when the instance type is not a bare metal name of that form, when the hyper-threading label is missing or is not true or false, when the logical processors do not divide evenly by the threads, or when `status.capacity.cpu` differs from the number in the name. VirtLens then does not guess.
- **Type:** whole number.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Cores`.

### Memory capacity

The memory the node reports.

- **Key:** `memCapacity`
- **Where the value comes from:** Node `status.capacity.memory`.
- **When the cell is a dash:** When the node reports no `capacity.memory`, or reports it as zero.
- **Type:** size in bytes. The screen shows it in KiB, MiB or GiB; a CSV file and a workbook hold the number of bytes.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Memory capacity (bytes)`. The RVTools layout writes it as `# Memory`.

### Memory allocatable

What is left for workloads after the node's own reservations.

- **Key:** `memAllocatable`
- **Where the value comes from:** Node `status.allocatable.memory`.
- **When the cell is a dash:** A dash when the node reports no `status.allocatable.memory`, or a value that cannot be read as a size. A reported value of zero is shown as 0.
- **Type:** size in bytes. The screen shows it in KiB, MiB or GiB; a CSV file and a workbook hold the number of bytes.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Memory allocatable (bytes)`.


## Columns (part 3 of 8)

### VMs

Running instances on the node, counting any that are starting. A VM that is migrating counts on both nodes until the migration ends. Not known unless you may read the VMs of every namespace.

- **Key:** `vmCount`
- **Where the value comes from:** Worked out from the VirtualMachineInstances (running VMs) whose `status.nodeName` is this node, not from VirtualMachines. Instances in phase Succeeded or Failed are left out. A count of those instances. An instance that is migrating (VirtualMachineInstance `status.migrationState` has a targetNode and is neither completed nor failed) counts on both nodes.
- **When the cell is a dash:** When you may not read the VirtualMachineInstances of every namespace (a limited user, or the list was refused), because a partial total would be wrong. When KubeVirt is not installed there are no instances and the count is 0.
- **Type:** whole number.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `VMs`. The RVTools layout writes it as `# VMs`.

### vCPUs allocated

The vCPUs the instances on this node run with now, not the configured ones. A VM that is migrating counts on both nodes until the migration ends. Not known unless you may read the VMs of every namespace.

- **Key:** `vcpuAllocated`
- **Where the value comes from:** Worked out from the VirtualMachineInstances (running VMs) whose `status.nodeName` is this node, not from VirtualMachines. Instances in phase Succeeded or Failed are left out. The total of each instance's vCPUs. For one instance the vCPUs are sockets times cores times threads from `status.currentCPUTopology`; if that is missing, the same product from `spec.domain.cpu`; if that is missing, `spec.domain.resources.requests.cpu`. The instance is used, not the VirtualMachine.
- **When the cell is a dash:** When you may not read the VirtualMachineInstances of every namespace (a limited user, or the list was refused), because a partial total would be wrong. Also when any instance on the node gives a vCPU figure in none of those three places.
- **Type:** whole number.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `vCPUs allocated`.

### CPU overcommit

vCPUs allocated divided by allocatable cores. A value greater than 1 means more vCPUs than cores. A VM that is migrating counts on both nodes until the migration ends. Not known unless you may read the VMs of every namespace.

- **Key:** `cpuOvercommit`
- **Where the value comes from:** Rule: vCPUs allocated divided by CPU allocatable (in cores), as a ratio in hundredths.
- **When the cell is a dash:** When vCPUs allocated is not known, or the node reports no allocatable CPU.
- **Type:** decimal number, kept as whole hundredths, so 320 is 3.2. A CSV file holds the decimal.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `CPU overcommit (ratio)`.


## Columns (part 4 of 8)

### Memory allocated

The memory the guests on this node have now. A VM that is migrating counts on both nodes until the migration ends. Not known unless you may read the VMs of every namespace.

- **Key:** `memAllocated`
- **Where the value comes from:** Worked out from the VirtualMachineInstances (running VMs) whose `status.nodeName` is this node, not from VirtualMachines. Instances in phase Succeeded or Failed are left out. The total of each instance's memory. For one instance it is the first of these that is a positive size: `status.memory.guestCurrent`, `spec.domain.memory.guest`, `spec.domain.resources.requests.memory`. The instance is used, not the VirtualMachine.
- **When the cell is a dash:** When you may not read the VirtualMachineInstances of every namespace (a limited user, or the list was refused), because a partial total would be wrong. Also when any instance on the node gives a memory size in none of those three places.
- **Type:** size in bytes. The screen shows it in KiB, MiB or GiB; a CSV file and a workbook hold the number of bytes.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Memory allocated (bytes)`.

### Memory overcommit

Memory allocated divided by allocatable memory. A VM that is migrating counts on both nodes until the migration ends. Not known unless you may read the VMs of every namespace.

- **Key:** `memOvercommit`
- **Where the value comes from:** Rule: Memory allocated divided by Memory allocatable, as a ratio in hundredths.
- **When the cell is a dash:** When Memory allocated is not known, or the node reports no allocatable memory.
- **Type:** decimal number, kept as whole hundredths, so 320 is 3.2. A CSV file holds the decimal.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Memory overcommit (ratio)`.

### CPU used %

The share of the node's CPU time that was not idle over the last five minutes, from the node's own exporter. Empty unless you may read cluster-wide metrics, and when Prometheus has no figure for the node.

- **Key:** `cpuUsage`
- **Where the value comes from:** Prometheus, query template m11-node-cpu: one minus the average idle rate of `node_cpu_seconds_total` (mode idle) over five minutes, taken from the node's own exporter. The series is matched to the node by its name or its internal address.
- **When the cell is a dash:** When metrics were not read (you may not read cluster-wide metrics, or Prometheus could not be reached), or when Prometheus has no series for the node.
- **Type:** decimal number, kept as whole hundredths, so 320 is 3.2. A CSV file holds the decimal.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `CPU used %`.


## Columns (part 5 of 8)

### Memory used %

One minus the node's MemAvailable divided by its MemTotal, from the node's own exporter. MemAvailable is the kernel's estimate of the memory that can be given to new applications without swapping; it counts reclaimable page cache and reclaimable kernel memory as available, so a node with a large file cache shows a low figure. Empty unless you may read cluster-wide metrics, and when Prometheus has no figure for the node.

- **Key:** `memUsage`
- **Where the value comes from:** Prometheus, query template m12-node-mem: one minus `node_memory_MemAvailable_bytes` divided by `node_memory_MemTotal_bytes`, taken from the node's own exporter. The series is matched to the node by its name or its internal address.
- **When the cell is a dash:** When metrics were not read (you may not read cluster-wide metrics, or Prometheus could not be reached), or when Prometheus has no series for the node.
- **Type:** decimal number, kept as whole hundredths, so 320 is 3.2. A CSV file holds the decimal.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Memory used %`.

### Schedulable for VMs

The `kubevirt.io/schedulable` label: whether virt-handler says VMs may start here.

- **Key:** `schedulableForVMs`
- **Where the value comes from:** Node label `kubevirt.io/schedulable`: true shows Yes and false shows No.
- **When the cell is a dash:** When the node has no such label, or the label has another value.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Schedulable for VMs`.

### Taints

The taints on the node, as key=value:Effect (key:Effect when the taint has no value).

- **Key:** `taints`
- **Where the value comes from:** Node `spec.taints`, sorted.
- **When the cell is a dash:** Never. A node with no taints shows the word none.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Taints`.

### Kubelet version

The kubelet version the node reports.

- **Key:** `kubeletVersion`
- **Where the value comes from:** Node `status.nodeInfo.kubeletVersion`.
- **When the cell is a dash:** When the node reports none.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Kubelet version`.

### OS image

The operating system image the node reports.

- **Key:** `osImage`
- **Where the value comes from:** Node `status.nodeInfo.osImage`.
- **When the cell is a dash:** When the node reports none.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `OS image`.


## Columns (part 6 of 8)

### Kernel

The kernel version the node reports.

- **Key:** `kernel`
- **Where the value comes from:** Node `status.nodeInfo.kernelVersion`.
- **When the cell is a dash:** When the node reports none.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Kernel`.

### Zone

The `topology.kubernetes.io/zone` label.

- **Key:** `zone`
- **Where the value comes from:** Node label topology.kubernetes.io/zone.
- **When the cell is a dash:** When the node has no such label.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Zone`.

### Instance type

The `node.kubernetes.io/instance-type` label; on ROVS the bare metal profile.

- **Key:** `instanceType`
- **Where the value comes from:** Node label node.kubernetes.io/instance-type.
- **When the cell is a dash:** When the node has no such label.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Instance type`.

### CPU model

The host CPU model KubeVirt found, from the host-model-cpu label.

- **Key:** `cpuModel`
- **Where the value comes from:** Node labels that start with `host-model-cpu.node.kubevirt.io`/ and have the value true. The text after the slash is the model; if there are several, the first in alphabetical order.
- **When the cell is a dash:** When the node has no such label with the value true (KubeVirt has not labelled it).
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `CPU model`.

### virt-handler

Whether virt-handler, the pod that starts and migrates VMs on a node, is running and ready here. Not known if you may not read pods in openshift-cnv.

- **Key:** `virtHandler`
- **Where the value comes from:** Pods in the namespace openshift-cnv with the label `kubevirt.io`=virt-handler, matched to the node by Pod `spec.nodeName`. Ready when such a pod is in phase Running with a Ready condition of True. Not ready when such a pod exists but none is ready. Missing when none exists.
- **When the cell is a dash:** When the pods were not read: the pod list is missing, refused, or you may not read the pods of every namespace.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `virt-handler`.


## Columns (part 7 of 8)

### Findings

How many health findings are about this node. 0 only when every check that concerns nodes could run. With some that could not, a count is shown as N+ (there may be more) and a node with none found is not known: nothing found is not the same as nothing wrong. The Health view says which checks could not run.

- **Key:** `findings`
- **Where the value comes from:** Rule: the number of health findings whose object is this Node, taken from the same results as the Health view. When some check that concerns nodes could not run, a count of 1 or more means at least that many: there may be more.
- **When the cell is a dash:** A dash when some check that concerns nodes could not run and none of the checks that did run found anything about this node. Zero would then read as healthy, and VirtLens cannot say that.
- **Type:** whole number.
- **Lower bound:** when the Findings may be more column has a value, this value is only a lower bound. It is shown as N+, and the help text of that column is the reason.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Findings`.

### Findings may be more

Yes when some check that concerns nodes could not run, so the node's Findings count is a lower bound.

- **Key:** `findingsPartial`
- **Where the value comes from:** Rule: Yes when the node has at least one finding and some check that concerns nodes could not run. The Findings column then shows the count with a plus sign.
- **When the cell is a dash:** A dash when the Findings count is exact, or the node has no finding. A dash here is none, not unknown.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Findings may be more`.

### Conditions

Memory, disk or PID pressure, or network unavailable, when the node reports it.

- **Key:** `conditions`
- **Where the value comes from:** Node `status.conditions` of type MemoryPressure, DiskPressure, PIDPressure and NetworkUnavailable. Those whose status is True are listed. One whose status is neither True nor False is listed with the words (unknown).
- **When the cell is a dash:** When the node reports none of those four conditions. A node that reports them and has no problem shows the word none.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Conditions`.


## Columns (part 8 of 8)

### Console

Link to the node in the OpenShift web console. Empty when the console address could not be read.

- **Key:** `console`
- **Where the value comes from:** The web console address (Console `status.consoleURL`, an http or https address only) joined to the kind, namespace and name of the node.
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
