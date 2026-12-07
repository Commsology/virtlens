# Map VirtLens columns to RVTools sheets and columns

This page lists each RVTools sheet and column that the VirtLens workbook writes, where each value comes from, and the sheets it leaves out.

![See which VirtLens column fills each RVTools column: a diagram of RVTools-based tool, VirtLens table column, Mapped RVTools column, API server, RVTools-compatible workbook, drawn inside Your tool, VirtLens, OpenShift cluster.](diagrams/rvtools-mapping.drawio.svg)

[Download the diagram](diagrams/rvtools-mapping.drawio.svg) to open and edit it in draw.io.

Bold labels show what the mapping page lists. Grey frames show the surrounding context.

1. A VirtLens table holds each value.
2. The mapping names the RVTools sheet and column.
3. The workbook layout rvtools writes those sheets.

## Terms used in this page

- **RVTools**: a program for VMware that reads a vCenter and writes every VM, host, disk and network into one Excel workbook. Many tools read its files.
- **Sheet**: one tab of a workbook. RVTools names its sheets, for example vInfo for VMs and vHost for hosts.
- **RVTools layout**: the workbook layout of VirtLens that uses RVTools' sheet names, column names and column order, so a tool built for RVTools files can read it.
- **Heading**: the name in the first row of a column.

This page is made from the code that writes the workbook, so it always matches the version that you run. `GET /api/v1/export.xlsx?layout=rvtools` returns a workbook with RVTools' sheet names and column headings, so tools that read RVTools files can read it. The headings are the ones in the heading row of each sheet of a genuine RVTools export. Only the names were kept, with no customer data.

## Rules

- A column is written only when the cluster has a value that means the same thing. A column with no KubeVirt meaning is left out; there are no placeholder columns, and no sibling parser needed one.
- A cell whose value is not known is empty, never 0.
- Memory and disk sizes are whole MiB (bytes ÷ 1 048 576, rounded to the nearest). Times are Excel dates in UTC.
- **Powerstate** is `poweredOn`, `poweredOff` or `suspended`. Running and Migrating are poweredOn, Stopped is poweredOff, Paused is suspended. Any other status (starting, unschedulable, waiting for a volume) leaves it empty.
- **VM** is the VM's name. When the same name exists in more than one namespace it is written `name (namespace)` on every sheet, because tools join on the name. The namespace is also **Resource pool** on vInfo.
- **VI SDK Server** and **VI SDK UUID** hold the OpenShift cluster's name and unique ID on every row, as RVTools holds the vCenter's, so files from several clusters merge and stay separable. **Cluster** holds the cluster name too.
- The columns come in RVTools' order. The sheets come in RVTools' order, then a **README** sheet that lists the sheets not written and anything the user's rights did not let VirtLens read.
- RVTools 4.x also writes a vMetaData sheet (RVTools' version and the time of export). VirtLens does not write it, because it would state RVTools' version for a file RVTools did not make.
- `vTemplate` and `vMigration` (the registry's names for Templates and Migrations) are not RVTools sheets; they are in the native workbook only.

## Sheets written: vInfo to vMemory

### vInfo

Rows: one per row of the vms table.

| RVTools column | VirtLens source | Notes |
|---|---|---|
| VM | vms.name | the VM's name; name (namespace) when the name is not unique |
| Powerstate | vms.status | Running, Migrating: poweredOn; Stopped: poweredOff; Paused: suspended; else empty |
| DNS Name | vms.hostname |  |
| PowerOn | vms.started | when the VM last started running |
| Creation date | vms.created |  |
| CPUs | vms.vcpus |  |
| Memory | vms.memory | bytes as MiB |
| NICs | vms.nics |  |
| Disks | vms.disks |  |
| Total disk capacity MiB | vms.storage | bytes as MiB |
| Primary IP Address | vms.ip |  |
| Resource pool | vms.namespace | the VM's namespace |
| Provisioned MiB | vms.storage | bytes as MiB |
| Firmware | vms.firmware | bios or efi; the secure-boot part is dropped |
| HW version | vms.machineType | the machine type, for example pc-q35-rhel9.6.0 |
| Cluster | the cluster's name (Cluster sheet of the native workbook) | the same on every row |
| Host | vms.node |  |
| OS according to the configuration file | vms.osConfigured | the OS named by the VM's template or preference |
| OS according to the VMware Tools | vms.os | what the guest agent reports |
| VM UUID | vms.uid |  |
| VI SDK Server | the cluster's name (Cluster sheet of the native workbook) | the same on every row |
| VI SDK UUID | the cluster's unique ID (ClusterVersion `clusterID`) | the same on every row |

### vCPU

Rows: one per row of the cpu table.

| RVTools column | VirtLens source | Notes |
|---|---|---|
| VM | cpu.vm | the VM's name; name (namespace) when the name is not unique |
| Powerstate | vms.status (of the same VM) | Running, Migrating: poweredOn; Stopped: poweredOff; Paused: suspended; else empty |
| CPUs | cpu.vcpus |  |
| Sockets | cpu.sockets |  |
| Cores p/s | cpu.cores | cores per socket |
| Cluster | the cluster's name (Cluster sheet of the native workbook) | the same on every row |
| Host | cpu.node |  |
| VM UUID | vms.uid (of the same VM) |  |
| VI SDK Server | the cluster's name (Cluster sheet of the native workbook) | the same on every row |
| VI SDK UUID | the cluster's unique ID (ClusterVersion `clusterID`) | the same on every row |

### vMemory

Rows: one per row of the memory table.

| RVTools column | VirtLens source | Notes |
|---|---|---|
| VM | memory.vm | the VM's name; name (namespace) when the name is not unique |
| Powerstate | vms.status (of the same VM) | Running, Migrating: poweredOn; Stopped: poweredOff; Paused: suspended; else empty |
| Size MiB | memory.guest | bytes as MiB |
| Cluster | the cluster's name (Cluster sheet of the native workbook) | the same on every row |
| Host | vms.node (of the same VM) |  |
| VM UUID | vms.uid (of the same VM) |  |
| VI SDK Server | the cluster's name (Cluster sheet of the native workbook) | the same on every row |
| VI SDK UUID | the cluster's unique ID (ClusterVersion `clusterID`) | the same on every row |

## Sheets written: vDisk to vNetwork

### vDisk

Rows: one per row of the disks table. The volumes that are disks or LUNs. Configuration volumes (cloud-init, config map, secret, service account, sysprep) and CD-ROMs are not disks..

| RVTools column | VirtLens source | Notes |
|---|---|---|
| VM | disks.vm | the VM's name; name (namespace) when the name is not unique |
| Powerstate | vms.status (of the same VM) | Running, Migrating: poweredOn; Stopped: poweredOff; Paused: suspended; else empty |
| Disk | disks.disk |  |
| Capacity MiB | disks.capacity | bytes as MiB |
| Cluster | the cluster's name (Cluster sheet of the native workbook) | the same on every row |
| Host | disks.node |  |
| VM UUID | vms.uid (of the same VM) |  |
| VI SDK Server | the cluster's name (Cluster sheet of the native workbook) | the same on every row |
| VI SDK UUID | the cluster's unique ID (ClusterVersion `clusterID`) | the same on every row |

### vPartition

Rows: one per row of the partitions table. File systems only. A VM with none to show (not running, no connected agent, nothing read) has no row; the Guest file systems table says why..

| RVTools column | VirtLens source | Notes |
|---|---|---|
| VM | partitions.vm | the VM's name; name (namespace) when the name is not unique |
| Powerstate | vms.status (of the same VM) | Running, Migrating: poweredOn; Stopped: poweredOff; Paused: suspended; else empty |
| Disk | partitions.mountPoint | the file system's mount point (a path, or a drive letter on Windows), as RVTools writes it |
| Capacity MiB | partitions.capacity | bytes as MiB |
| Consumed MiB | partitions.used | bytes as MiB |
| Free MiB | partitions.free | bytes as MiB |
| Free % | partitions.freePct | a percentage, from the Free % column of the Guest file systems table |
| Cluster | the cluster's name (Cluster sheet of the native workbook) | the same on every row |
| Host | vms.node (of the same VM) |  |
| VM UUID | vms.uid (of the same VM) |  |
| VI SDK Server | the cluster's name (Cluster sheet of the native workbook) | the same on every row |
| VI SDK UUID | the cluster's unique ID (ClusterVersion `clusterID`) | the same on every row |

### vNetwork

Rows: one per row of the nics table.

| RVTools column | VirtLens source | Notes |
|---|---|---|
| VM | nics.vm | the VM's name; name (namespace) when the name is not unique |
| Powerstate | vms.status (of the same VM) | Running, Migrating: poweredOn; Stopped: poweredOff; Paused: suspended; else empty |
| NIC label | nics.name |  |
| Adapter | nics.model |  |
| Network | nics.network | Pod network, Primary UDN, Primary CUDN or Secondary network |
| Mac Address | nics.mac |  |
| IPv4 Address | nics.ipv4 |  |
| IPv6 Address | nics.ipv6 |  |
| Cluster | the cluster's name (Cluster sheet of the native workbook) | the same on every row |
| Host | nics.node |  |
| VM UUID | vms.uid (of the same VM) |  |
| VI SDK Server | the cluster's name (Cluster sheet of the native workbook) | the same on every row |
| VI SDK UUID | the cluster's unique ID (ClusterVersion `clusterID`) | the same on every row |

## Sheets written: vCD to vSource

### vCD

Rows: one per row of the cdroms table.

| RVTools column | VirtLens source | Notes |
|---|---|---|
| VM | cdroms.vm | the VM's name; name (namespace) when the name is not unique |
| Powerstate | vms.status (of the same VM) | Running, Migrating: poweredOn; Stopped: poweredOff; Paused: suspended; else empty |
| Device Node | cdroms.disk | the drive's name |
| Cluster | the cluster's name (Cluster sheet of the native workbook) | the same on every row |
| Host | cdroms.node |  |
| VM UUID | vms.uid (of the same VM) |  |
| VI SDK Server | the cluster's name (Cluster sheet of the native workbook) | the same on every row |
| VI SDK UUID | the cluster's unique ID (ClusterVersion `clusterID`) | the same on every row |

### vSnapshot

Rows: one per row of the snapshots table. VM snapshots only. A volume snapshot is a storage object, not a VM's snapshot, and the ones a VM snapshot manages are already part of it..

| RVTools column | VirtLens source | Notes |
|---|---|---|
| VM | snapshots.vm | the VM's name; name (namespace) when the name is not unique |
| Powerstate | vms.status (of the same VM) | Running, Migrating: poweredOn; Stopped: poweredOff; Paused: suspended; else empty |
| Name | snapshots.name |  |
| Date / time | snapshots.created |  |
| Cluster | the cluster's name (Cluster sheet of the native workbook) | the same on every row |
| Host | vms.node (of the same VM) |  |
| VM UUID | vms.uid (of the same VM) |  |
| VI SDK Server | the cluster's name (Cluster sheet of the native workbook) | the same on every row |
| VI SDK UUID | the cluster's unique ID (ClusterVersion `clusterID`) | the same on every row |

### vTools

Rows: one per row of the vms table.

| RVTools column | VirtLens source | Notes |
|---|---|---|
| VM | vms.name | the VM's name; name (namespace) when the name is not unique |
| Powerstate | vms.status | Running, Migrating: poweredOn; Stopped: poweredOff; Paused: suspended; else empty |
| VM Version | vms.machineType | the machine type |
| Tools | vms.agent | Connected: toolsOk; any other state is empty (not installed and not running cannot be told apart) |
| Cluster | the cluster's name (Cluster sheet of the native workbook) | the same on every row |
| Host | vms.node |  |
| VM UUID | vms.uid |  |
| VI SDK Server | the cluster's name (Cluster sheet of the native workbook) | the same on every row |
| VI SDK UUID | the cluster's unique ID (ClusterVersion `clusterID`) | the same on every row |

### vSource

Rows: one per row of the cluster table.

| RVTools column | VirtLens source | Notes |
|---|---|---|
| Name | the cluster's name (Cluster sheet of the native workbook) | the same on every row |
| Version | cluster.openshiftVersion | the OpenShift version |
| VI SDK Server | the cluster's name (Cluster sheet of the native workbook) | the same on every row |
| VI SDK UUID | the cluster's unique ID (ClusterVersion `clusterID`) | the same on every row |

## Sheets written: vCluster to vDatastore

### vCluster

Rows: one per row of the cluster table.

| RVTools column | VirtLens source | Notes |
|---|---|---|
| Name | the cluster's name (Cluster sheet of the native workbook) | the same on every row |
| NumHosts | cluster.nodes | nodes |
| VI SDK Server | the cluster's name (Cluster sheet of the native workbook) | the same on every row |
| VI SDK UUID | the cluster's unique ID (ClusterVersion `clusterID`) | the same on every row |

### vHost

Rows: one per row of the nodes table.

| RVTools column | VirtLens source | Notes |
|---|---|---|
| Host | nodes.name |  |
| Cluster | the cluster's name (Cluster sheet of the native workbook) | the same on every row |
| CPU Model | nodes.cpuModel |  |
| # Cores | nodes.cores | physical cores; empty on a node whose core count cannot be worked out |
| # Memory | nodes.memCapacity | bytes as MiB |
| # VMs | nodes.vmCount | instances placed on the node |
| # vCPUs | nodes.vcpuAllocated | vCPUs of the instances placed on the node |
| vRAM | nodes.memAllocated | bytes as MiB |
| VI SDK Server | the cluster's name (Cluster sheet of the native workbook) | the same on every row |
| VI SDK UUID | the cluster's unique ID (ClusterVersion `clusterID`) | the same on every row |

### vNIC

Rows: one per row of the nodeNics table. Physical network cards: interfaces of type ethernet that NMState reports..

| RVTools column | VirtLens source | Notes |
|---|---|---|
| Host | nodeNics.node |  |
| Cluster | the cluster's name (Cluster sheet of the native workbook) | the same on every row |
| Network Device | nodeNics.name |  |
| Speed | nodeNics.speed | Mbit/s |
| MAC | nodeNics.mac |  |
| VI SDK Server | the cluster's name (Cluster sheet of the native workbook) | the same on every row |
| VI SDK UUID | the cluster's unique ID (ClusterVersion `clusterID`) | the same on every row |

### vSwitch

Rows: one per row of the nodeNics table. Bridges on the node: interfaces of type ovs-bridge or linux-bridge that NMState reports..

| RVTools column | VirtLens source | Notes |
|---|---|---|
| Host | nodeNics.node |  |
| Cluster | the cluster's name (Cluster sheet of the native workbook) | the same on every row |
| Switch | nodeNics.name |  |
| MTU | nodeNics.mtu |  |
| VI SDK Server | the cluster's name (Cluster sheet of the native workbook) | the same on every row |
| VI SDK UUID | the cluster's unique ID (ClusterVersion `clusterID`) | the same on every row |

### vDatastore

Rows: one per row of the storageClasses table.

| RVTools column | VirtLens source | Notes |
|---|---|---|
| Name | storageClasses.name |  |
| Type | storageClasses.provisioner | the storage class's provisioner; a storage class is the nearest thing to a datastore |
| Capacity MiB | storageClasses.capacity | bytes as MiB |
| Provisioned MiB | storageClasses.requested | bytes as MiB |
| In Use MiB | storageClasses.used | bytes as MiB |
| Free MiB | storageClasses.free | bytes as MiB |
| VI SDK Server | the cluster's name (Cluster sheet of the native workbook) | the same on every row |
| VI SDK UUID | the cluster's unique ID (ClusterVersion `clusterID`) | the same on every row |

## Sheets written: vHealth to vHealth

### vHealth

Rows: one per row of the findings table. Every health finding. Name is the object it is about, empty for a finding about a set of VMs, which the message lists. Message type is the severity: error, warning or info..

| RVTools column | VirtLens source | Notes |
|---|---|---|
| Name | findings.object |  |
| Message | findings.message |  |
| Message type | findings.severity |  |
| VI SDK Server | the cluster's name (Cluster sheet of the native workbook) | the same on every row |
| VI SDK UUID | the cluster's unique ID (ClusterVersion `clusterID`) | the same on every row |

## Sheets not written

| RVTools sheet | Why |
|---|---|
| vUSB | VirtLens lists passed-through devices (USB client passthrough, GPUs, host devices). None of vUSB's columns (family, speed, bus, unit) has a KubeVirt value. |
| vRP | The nearest thing to a resource pool is a namespace, but its limits are ResourceQuota objects, not CPU and memory shares and reservations. The namespace is written as Resource pool on vInfo. |
| vHBA | Host bus adapters are not part of the Kubernetes API. |
| vPort | Networks are network attachments and user-defined networks. They have no port group, VLAN policy or uplink to list per host; the Networks table keeps them. |
| dvSwitch | OpenShift has no distributed switch. Networks are network attachments and user-defined networks; the Networks table keeps them. |
| dvPort | OpenShift has no distributed port group. Networks are network attachments and user-defined networks; the Networks table keeps them. |
| vSC_VMK | There are no VMkernel ports. Node addresses are in the Node interfaces table. Classic Analyser joins hosts to Classic servers on vmk0 of this sheet, so a VirtLens file never joins a host to a Classic server. |
| vMultiPath | Multipathing is set up on the node, outside the Kubernetes API. |
| vLicense | The cluster holds no licence object to read. |
| vFileInfo | RVTools fills it only on request and it lists datastore files. VirtLens lists claims and data volumes in its own tables. |

## Next steps

- [Export the VirtLens inventory to an Excel workbook](tutorial-export-workbook.md), which saves the workbook in either layout
- [Compare two VirtLens workbooks to see what changed](tutorial-compare-workbooks.md)
- [Find a VirtLens table and read its columns and sources](reference-tables.md), where each column's page names its RVTools heading
