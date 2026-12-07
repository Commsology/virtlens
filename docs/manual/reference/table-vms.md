# Read the virtual machines table in VirtLens: every column

One row per virtual machine (VirtualMachine object). It is the main inventory: each row sums up one VM's size, state, network address, storage and set-up.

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
- **RVTools layout:** the rows are written to the RVTools sheet `vInfo`.

## When the table is not known

A dash (`–`) is how an empty cell looks. It means one of two things: VirtLens could not find out the value (not known), or there is nothing to show (none). It is empty in a CSV file and a workbook, and it is never 0. Each column section says when its cell is a dash and which of the two it means. See [what a dash means](not-known.md). The whole table can also be not known, and then it shows one of these sentences:

- **The cluster does not serve it:** `virtualmachines.kubevirt.io` is not installed on this cluster (the cluster does not serve it), so there is nothing to list here.
- **Your rights do not allow listing it:** Not readable: your rights do not allow listing `virtualmachines.kubevirt.io`. The notice at the top of the page says which role would allow it.

With several clusters, a table read across them has a first column, **Cluster**: The cluster the row was read from: the name in the clusters file.

## Columns (part 1 of 11)

### VM

The name of the VM.

- **Key:** `name`
- **Where the value comes from:** VirtualMachine `metadata.name`.
- **When the cell is a dash:** Never. Every VM has a name.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** searched as text, anywhere in the cell, ignoring case.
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
- **Global search:** searched as text, anywhere in the cell, ignoring case.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Namespace`. The RVTools layout writes it as `Resource pool`.

### Status

The VM's printable status as OpenShift reports it.

- **Key:** `status`
- **Where the value comes from:** VirtualMachine `status.printableStatus`.
- **When the cell is a dash:** When the VM object has no printable status.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Status`. The RVTools layout writes it as `Powerstate`.

### vCPUs

Running vCPUs when the VM runs; configured vCPUs otherwise.

- **Key:** `vcpus`
- **Where the value comes from:** VirtualMachineInstance `status.currentCPUTopology` (sockets times cores times threads) when the VM runs; otherwise the configured vCPUs, see vCPUs configured. The running instance wins when both exist.
- **When the cell is a dash:** When the instance reports no current topology and no configured vCPU count can be found.
- **Type:** whole number.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `vCPUs`. The RVTools layout writes it as `CPUs`.

### Memory

Memory the guest has now when the VM runs; configured memory otherwise.

- **Key:** `memory`
- **Where the value comes from:** VirtualMachineInstance `status.memory.guestCurrent` when it is greater than 0; otherwise the configured memory, see Memory configured. The running instance wins when both exist.
- **When the cell is a dash:** When the instance reports no current memory and no configured memory can be found.
- **Type:** size in bytes. The screen shows it in KiB, MiB or GiB; a CSV file and a workbook hold the number of bytes.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Memory (bytes)`. The RVTools layout writes it as `Memory`.


## Columns (part 2 of 11)

### Node

The node the VM runs on. Empty when the VM is not running. Opens the node in the Nodes table.

- **Key:** `node`
- **Where the value comes from:** VirtualMachineInstance `status.nodeName`.
- **When the cell is a dash:** When the VM has no running instance, or the instance has no node name yet. A stopped VM has no node.
- **Type:** text that names an object of another table.
- **Opens:** the [Nodes](table-nodes.md) table, filtered to rows whose Node equals the cell.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** searched as text, anywhere in the cell, ignoring case.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Node`. The RVTools layout writes it as `Host`.

### Primary IP

The first address that is not link-local, on the primary network when there is one. Needs a running VM.

- **Key:** `ip`
- **Where the value comes from:** VirtualMachineInstance `status.interfaces`: the ipAddress, then the ipAddresses, of the primary interface. The primary interface is the one on the multus default network, else the pod network, else the first interface; if it has no usable address, the first interface that has one. Link-local and loopback addresses are skipped, and so are loopback interfaces.
- **When the cell is a dash:** When the VM has no running instance, or the instance reports no usable address on any interface.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** searched as an IP address, from the start of each address.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Primary IP`. The RVTools layout writes it as `Primary IP Address`.

### Guest OS

From the guest agent when it is connected; otherwise from the VM's template or preference.

- **Key:** `os`
- **Where the value comes from:** VirtualMachineInstance `status.guestOSInfo.prettyName`; else the VirtualMachine annotation `vm.kubevirt.io/os` in `spec.template.metadata.annotations`; else VirtualMachine `spec.preference.name`. The first one found wins, so the guest's own report wins.
- **When the cell is a dash:** When none of the three is set.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Guest OS`. The RVTools layout writes it as `OS according to the VMware Tools`.

### Guest agent

Whether the QEMU guest agent is connected. Empty when the VM is not running.

- **Key:** `agent`
- **Where the value comes from:** VirtualMachineInstance `status.conditions`, the condition of type AgentConnected: Connected when its status is True, else Not connected.
- **When the cell is a dash:** When the VM has no running instance.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Guest agent`.


## Columns (part 3 of 11)

### CPU used

CPU the VM used over the last five minutes, in cores, from Prometheus. Empty when the VM is not running or Prometheus has no figure for it. Empty when the VM is not running or Prometheus has no figure for it.

- **Key:** `cpuUsage`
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

- **Key:** `cpuReady`
- **Where the value comes from:** Prometheus, template m2-cpu-ready: 100 times the rate over five minutes of `kubevirt_vmi_vcpu_delay_seconds_total`, summed for the VM, divided by the number of vCPUs.
- **When the cell is a dash:** When the VM has no running instance, Prometheus was not read, or Prometheus has no series for it.
- **Type:** decimal number, kept as whole hundredths, so 320 is 3.2. A CSV file holds the decimal.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `CPU ready %`.

### Memory used

Memory in use inside the guest, from its own counters (the guest's total memory minus its MemAvailable, which counts reclaimable cache as free). Not known when the guest reports no such counters: the size of the VM's process on the host is not the guest's memory, and is in the Memory table's Host process size column. Empty when the VM is not running or Prometheus has no figure for it.

- **Key:** `memUsage`
- **Where the value comes from:** Prometheus, template m3-mem-used: `kubevirt_vmi_memory_available_bytes` minus `kubevirt_vmi_memory_usable_bytes`, summed for the VM.
- **When the cell is a dash:** When the VM has no running instance, Prometheus was not read, or the guest reports no memory counters (no figure is shown then, never the host process size).
- **Type:** size in bytes. The screen shows it in KiB, MiB or GiB; a CSV file and a workbook hold the number of bytes.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Memory used (bytes)`.


## Columns (part 4 of 11)

### Network in (per second)

Bytes the VM's network interfaces received each second, over the last five minutes, added up. Empty when the VM is not running or Prometheus has no figure for it.

- **Key:** `netRx`
- **Where the value comes from:** Prometheus, template m4-net-rx: the rate over five minutes of `kubevirt_vmi_network_receive_bytes_total` for each interface of the VM, added up. The interfaces are the instance's list, else the VM's, else the default pod network.
- **When the cell is a dash:** When the VM has no running instance, Prometheus was not read, or any one interface has no series (a partial total is never shown).
- **Type:** size in bytes. The screen shows it in KiB, MiB or GiB; a CSV file and a workbook hold the number of bytes.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Network in (per second) (bytes)`.

### Network out (per second)

Bytes the VM's network interfaces sent each second, over the last five minutes, added up. Empty when the VM is not running or Prometheus has no figure for it.

- **Key:** `netTx`
- **Where the value comes from:** Prometheus, template m5-net-tx: the rate over five minutes of `kubevirt_vmi_network_transmit_bytes_total` for each interface of the VM, added up. The interfaces are the instance's list, else the VM's, else the default pod network.
- **When the cell is a dash:** When the VM has no running instance, Prometheus was not read, or any one interface has no series (a partial total is never shown).
- **Type:** size in bytes. The screen shows it in KiB, MiB or GiB; a CSV file and a workbook hold the number of bytes.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Network out (per second) (bytes)`.

### Read IOPS

Read operations each second over the last five minutes, added up over the VM's drives. Empty when the VM is not running or Prometheus has no figure for it.

- **Key:** `iopsRead`
- **Where the value comes from:** Prometheus, template m6-iops-read: the rate over five minutes of `kubevirt_vmi_storage_iops_read_total` for each drive of the VM, added up. The drives are the instance's disk list, else the VM's.
- **When the cell is a dash:** When the VM has no running instance, Prometheus was not read, any one drive has no series, or the VM lists no disk.
- **Type:** decimal number, kept as whole hundredths, so 320 is 3.2. A CSV file holds the decimal.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Read IOPS`.


## Columns (part 5 of 11)

### Write IOPS

Write operations each second over the last five minutes, added up over the VM's drives. Empty when the VM is not running or Prometheus has no figure for it.

- **Key:** `iopsWrite`
- **Where the value comes from:** Prometheus, template m6-iops-write: the rate over five minutes of `kubevirt_vmi_storage_iops_write_total` for each drive of the VM, added up. The drives are the instance's disk list, else the VM's.
- **When the cell is a dash:** When the VM has no running instance, Prometheus was not read, any one drive has no series, or the VM lists no disk.
- **Type:** decimal number, kept as whole hundredths, so 320 is 3.2. A CSV file holds the decimal.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Write IOPS`.

### vCPUs configured

vCPUs the VM is set to have: its own setting, else its instance type's, taken from the revision the VM names when it can be read, else from the live instance type, which may have changed since. Differs from vCPUs while a change waits for the guest or cannot be applied.

- **Key:** `vcpusConfigured`
- **Where the value comes from:** The first of these that gives a number: VirtualMachine `spec.template.spec.domain.cpu` (sockets times cores times threads); the instance type `spec.cpu.guest`; `spec.template.spec.domain.resources.requests.cpu` rounded up; then the same cpu and request fields of the running VirtualMachineInstance `spec.domain`. The instance type is read from the controller revision the VM names when it can be read, else from the live instance type.
- **When the cell is a dash:** When none of those places gives a vCPU count.
- **Type:** whole number.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `vCPUs configured`.

### Memory configured

Memory the VM is set to have, from its own setting or its instance type (the revision the VM names when it can be read, else the live instance type). Differs from Memory while a change waits for the guest.

- **Key:** `memoryConfigured`
- **Where the value comes from:** The first of these that gives a size: VirtualMachine `spec.template.spec.domain.memory.guest`; the instance type `spec.memory.guest`; `spec.template.spec.domain.resources.requests.memory`; then the `memory.guest` and `requests.memory` of the running VirtualMachineInstance `spec.domain`. The instance type is read from the controller revision the VM names when it can be read, else from the live instance type.
- **When the cell is a dash:** When none of those places gives a size.
- **Type:** size in bytes. The screen shows it in KiB, MiB or GiB; a CSV file and a workbook hold the number of bytes.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Memory configured (bytes)`.


## Columns (part 6 of 11)

### Provisioned storage

Size of the VM's disks that hold data: data volumes, claims and empty disks. From the running instance when there is one, else from the requested size. Cloud-init, config map, secret and similar volumes are not storage and add nothing, so a VM with only those has 0, as has a VM with no volumes. Not known when one of those disks has no readable size, and when the only storage the VM has is of a kind with no readable size (container disk, host disk). When a VM has such a disk beside sized ones the total is shown as N+ (at least that much): that disk is not counted.

- **Key:** `storage`
- **Where the value comes from:** The sum of the sizes of the VM's volumes in VirtualMachine `spec.template.spec.volumes` that are a dataVolume, a persistentVolumeClaim or an emptyDisk. A claim size is the capacity the running instance reports in `status.volumeStatus`; else the size requested in the VM's dataVolumeTemplates. An emptyDisk size is its capacity. Volumes that are cloud-init, config map, secret, service account, downward API, sysprep or downward metrics are not storage and add nothing. A volume hot-plugged to the running instance only, not in the VM's spec, is not counted.
- **When the cell is a dash:** A dash when the size of any dataVolume, persistentVolumeClaim or emptyDisk volume is not known, or when the only storage the VM has is a containerDisk, hostDisk, ephemeral, memoryDump or a kind this version does not know. Shown as N+ (at least that much) when the VM also has one of those beside sized volumes. 0 for a VM with no volumes, or only volumes that are not storage.
- **Type:** size in bytes. The screen shows it in KiB, MiB or GiB; a CSV file and a workbook hold the number of bytes.
- **Lower bound:** when the Storage may be more column has a value, this value is only a lower bound. It is shown as N+, and the help text of that column is the reason.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Provisioned storage (bytes)`. The RVTools layout writes it as `Provisioned MiB`.

### Storage may be more

Yes when the VM has a disk of a kind with no readable size (container disk, host disk), so its Provisioned storage leaves that disk out. A VM whose only storage is of that kind has no Provisioned storage figure at all and is Yes too, so filtering on Yes also returns VMs whose storage is not known.

- **Key:** `storageUncounted`
- **Where the value comes from:** VirtualMachine `spec.template.spec.volumes`: Yes when a volume is a containerDisk, hostDisk, ephemeral, memoryDump or a kind this version does not know.
- **When the cell is a dash:** Never: the cell is empty when no such volume is listed, and a VM whose spec cannot be read has none.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Storage may be more`.


## Columns (part 7 of 11)

### Disks

Number of disks in the VM's spec.

- **Key:** `disks`
- **Where the value comes from:** The number of entries in VirtualMachine `spec.template.spec.domain.devices.disks`; if the VM lists none, the number in the running instance's `spec.domain.devices.disks`.
- **When the cell is a dash:** When neither the VM nor the instance lists a disk.
- **Type:** whole number.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Disks`. The RVTools layout writes it as `Disks`.

### NICs

Number of network interfaces. A VM that lists none gets the default pod network unless it turns that off.

- **Key:** `nics`
- **Where the value comes from:** The number of entries in VirtualMachine `spec.template.spec.domain.devices.interfaces`; if the VM lists none, the number in the running instance's spec. If neither lists any, 1 for the default pod network, or 0 when autoattachPodInterface is false.
- **When the cell is a dash:** When the VM has no template spec and no instance lists an interface.
- **Type:** whole number.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `NICs`. The RVTools layout writes it as `NICs`.

### All IPs

Every address the guest reports, link-local ones left out. Needs a running VM with the guest agent.

- **Key:** `ips`
- **Where the value comes from:** VirtualMachineInstance `status.interfaces`: every ipAddress and ipAddresses value, each shown once. Link-local and loopback addresses are skipped, and so are loopback interfaces.
- **When the cell is a dash:** When the VM has no running instance, or the instance reports no usable address.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** searched as an IP address, from the start of each address.
- **Export:** a CSV file and a workbook sheet hold it under the heading `All IPs`.

### OS from template

The OS the VM's template, preference or instance says it is for, whatever the guest reports.

- **Key:** `osConfigured`
- **Where the value comes from:** The first of these that is set: the VirtualMachine annotation `vm.kubevirt.io/os` in `spec.template.metadata.annotations`; VirtualMachine `spec.preference.name`; the same annotation on the VirtualMachineInstance.
- **When the cell is a dash:** When none of the three is set.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `OS from template`.

### Hostname

The hostname in the VM's spec, else the VM's name. The name the guest itself reports needs the guest agent read, which is not done yet.

- **Key:** `hostname`
- **Where the value comes from:** VirtualMachine `spec.template.spec.hostname`; else the VM's name (`metadata.name`). The name the guest reports about itself is not read.
- **When the cell is a dash:** Never. The VM's name is the fallback.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** searched as text, anywhere in the cell, ignoring case.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Hostname`. The RVTools layout writes it as `DNS Name`.


## Columns (part 8 of 11)

### Run strategy

The run strategy that says when the VM runs: Always, RerunOnFailure, Manual, Halted or Once. Older VMs say running true or false, shown as Always or Halted.

- **Key:** `runStrategy`
- **Where the value comes from:** VirtualMachine `spec.runStrategy`; else `spec.running`, where true shows Always and false shows Halted.
- **When the cell is a dash:** When the VM sets neither `spec.runStrategy` nor `spec.running`.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Run strategy`.

### Eviction strategy

What happens to the VM when its node is drained. When the VM does not set it, the running instance's value is shown, marked as the cluster default.

- **Key:** `evictionStrategy`
- **Where the value comes from:** VirtualMachine `spec.template.spec.evictionStrategy`; else the running VirtualMachineInstance `spec.evictionStrategy`, shown with (cluster default) after it. The VM's own value wins.
- **When the cell is a dash:** When the VM does not set it and the VM has no running instance, or the instance has none.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Eviction strategy`.

### Live-migratable

Whether the running VM can move to another node while it runs. The reason when not is in the VM's drawer.

- **Key:** `liveMigratable`
- **Where the value comes from:** VirtualMachineInstance `status.conditions`, the condition of type LiveMigratable: Yes when its status is True, No when it is False.
- **When the cell is a dash:** When the VM has no running instance, or the instance has no such condition, or the condition is neither True nor False.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Live-migratable`.

### Storage migratable

Whether the running VM's storage can move to another storage class while it runs.

- **Key:** `storageLiveMigratable`
- **Where the value comes from:** VirtualMachineInstance `status.conditions`, the condition of type StorageLiveMigratable: Yes when its status is True, No when it is False.
- **When the cell is a dash:** When the VM has no running instance, or the instance has no such condition, or the condition is neither True nor False.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Storage migratable`.

### Instance type

The instance type the VM is sized by, if any.

- **Key:** `instancetype`
- **Where the value comes from:** VirtualMachine `spec.instancetype.name`.
- **When the cell is a dash:** When the VM names no instance type. The VM is then sized by its own settings.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Instance type`.


## Columns (part 9 of 11)

### Preference

The preference the VM takes its defaults from, if any.

- **Key:** `preference`
- **Where the value comes from:** VirtualMachine `spec.preference.name`.
- **When the cell is a dash:** When the VM names no preference.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Preference`.

### Machine type

The virtual machine type. The running instance's, else the one in the VM's spec.

- **Key:** `machineType`
- **Where the value comes from:** VirtualMachineInstance `status.machine.type` when the VM runs; else VirtualMachine `spec.template.spec.domain.machine.type`. The running instance wins when both exist.
- **When the cell is a dash:** When the VM sets none and the running instance, if any, reports none.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Machine type`. The RVTools layout writes it as `HW version`.

### Firmware

bios, efi or efi with secure boot. Empty when a preference may decide it and the VM is not running.

- **Key:** `firmware`
- **Where the value comes from:** The bootloader in VirtualMachine `spec.template.spec.domain.firmware.bootloader`; if the VM has none, the one in the VirtualMachineInstance `spec.domain.firmware.bootloader`. An efi bootloader shows efi, or efi (secure boot) when secureBoot is true; a bios bootloader shows bios. With no bootloader anywhere the value is bios.
- **When the cell is a dash:** When no bootloader is set, the VM is not running and it names a preference, because the preference may decide this. A VM with no preference and no setting shows the default.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Firmware`. The RVTools layout writes it as `Firmware`.

### vTPM

Whether the VM has a virtual TPM, and whether its state persists.

- **Key:** `tpm`
- **Where the value comes from:** The tpm entry in VirtualMachine `spec.template.spec.domain.devices`; if the VM has none, the one in the VirtualMachineInstance `spec.domain.devices`. enabled false shows No; persistent true shows Yes (persistent); any other entry shows Yes. With no entry anywhere the value is No.
- **When the cell is a dash:** A dash when the VM has no tpm entry in its template, no running instance exists and the VM names a preference, because the preference may add a vTPM. A VM with no tpm entry and no preference, or with a running instance that has none, shows No.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `vTPM`.


## Columns (part 10 of 11)

### Source

Where the VM came from: a template, an MTV migration, a clone of a disk or snapshot, or created directly.

- **Key:** `source`
- **Where the value comes from:** A rule that VirtLens applies to the VirtualMachine. The first of these that matches wins. One: the labels `plan` and `vmID` are both present, which means an MTV migration. Two: the label `vm.kubevirt.io/template` is present, which shows Template. Three: a `spec.dataVolumeTemplates` entry whose source is a pvc or a snapshot, which shows Cloned from. Four: a data volume template whose `sourceRef` is of kind DataSource, which shows Created: from. Five: the root disk's data volume has a pvc source, or its claim carries the annotation `k8s.io/CloneRequest`, which shows Cloned from. If none matches, the value is Created. For example, a VM made from the template `rhel9-server-small` shows `Template: rhel9-server-small`.
- **When the cell is a dash:** Never. A VM that matches no rule shows Created.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Source`.

### Created

When the VM object was created.

- **Key:** `created`
- **Where the value comes from:** VirtualMachine `metadata.creationTimestamp`.
- **When the cell is a dash:** When the object has no creation timestamp.
- **Type:** date and time.
- **Filter:** none.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Created`. The RVTools layout writes it as `Creation date`.

### Started

When the running instance reached Running. Empty when the VM is not running.

- **Key:** `started`
- **Where the value comes from:** VirtualMachineInstance `status.phaseTransitionTimestamps`: the time of the last entry whose phase is Running.
- **When the cell is a dash:** When the VM has no running instance, or the instance has no Running entry.
- **Type:** date and time.
- **Filter:** none.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Started`.

### Uptime

Time from Started to when the cluster was read. Empty when the VM is not running.

- **Key:** `uptime`
- **Where the value comes from:** Worked out: the time the cluster was read, minus Started, in seconds.
- **When the cell is a dash:** When Started is not known, or the read time is not known or is earlier than Started.
- **Type:** length of time in seconds.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Uptime (seconds)`.

### Labels

The VM's own labels. Labels the platform sets (`kubevirt.io`/, `vm.kubevirt.io`/, `kubemacpool.io`/, `app.kubernetes.io/managed-by`) are left out.

- **Key:** `labels`
- **Where the value comes from:** VirtualMachine `metadata.labels`, written as key=value in key order. Labels the platform sets are left out.
- **When the cell is a dash:** When the VM has no labels, or only platform labels.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** searched as labels: each key=value pair is matched on its own.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Labels`.


## Columns (part 11 of 11)

### Annotations

The VM's annotations.

- **Key:** `annotations`
- **Where the value comes from:** VirtualMachine `metadata.annotations`, written as key=value in key order.
- **When the cell is a dash:** When the VM has no annotations.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Annotations`.

### Restart needed

Whether a change to the VM waits for a restart.

- **Key:** `restartRequired`
- **Where the value comes from:** VirtualMachine `status.conditions`, the condition of type RestartRequired: Yes when its status is True, otherwise No.
- **When the cell is a dash:** When the VM object has no status.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Restart needed`.

### UID

The firmware UUID when the VM sets one, else the object's UID.

- **Key:** `uid`
- **Where the value comes from:** VirtualMachine `spec.template.spec.domain.firmware.uuid`; else `metadata.uid`. The firmware UUID wins when both exist.
- **When the cell is a dash:** When the VM sets no firmware UUID and the object has no UID.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `UID`. The RVTools layout writes it as `VM UUID`.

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
