# Find a VirtLens table and read its columns and sources

Each VirtLens table has a page that says what one row is, where the rows come from, and where every column gets its value.

![Read a VirtLens table page: rows, columns and sources: a diagram of Table page, One table per kind of object, Column: source and dash rule, API server, Same columns in CSV and workbook, drawn inside Your browser, VirtLens, OpenShift cluster.](images/reference-tables.drawio.svg)

[Download the diagram](images/reference-tables.drawio.svg) to open and edit it in draw.io.

Bold labels show what a table page describes. Grey frames show the surrounding context.

1. A table lists one kind of object.
2. Each column states where its value comes from.
3. The screen, the CSV file and the workbook use the same columns.

This page is made from VirtLens's own registries, so it always matches the version that you run.

## Terms used in this page

- **Table**: a list of one kind of object, such as virtual machines or nodes. Each table has a page in this reference.
- **Column**: one value shown for every row of a table. The page of the table says where each column gets its value.
- **Dash**: how an empty cell looks (`–`). It means that the value is not known, or that there is nothing to show. It is never 0.
- **not known**: VirtLens could not find out the value, for example because your rights do not allow it to read the object. The cell or the table says why.
- **None**: there is nothing to show, for example a VM that has no backup.

Every table in VirtLens has one page here. A page says what one row is, where the rows come from, what you need to be allowed to read, and then describes each column.

For each column the page gives five facts. **Where the value comes from** names the object and the field, the metric or the rule. A running fact comes from the `VirtualMachineInstance` (the running instance), and a configured fact comes from the `VirtualMachine`; the column says which, and which one wins when both exist. **When the cell is a dash** says in which cases the cell is empty and what that means. A column that says "Never." always has a value. Some cells hold words instead, such as Not known or Not covered; the column says so. The type, filter, sort, search and export lines say what you can do with the column on the screen, in a CSV file and in a workbook.

These pages use three terms. A **dash** is how an empty cell looks. **not known** means VirtLens could not find out the value. **None** means there is nothing to show, for example a VM that has no backup. A dash can mean either of the last two, and the column text says which. A dash is never zero and never "healthy". [What a dash means](not-known.md) lists the cases.

VirtLens reads everything with your own token, so a table holds only what your own rights let you list. The right VirtLens needs for a table is the right to list its resource, named on the page. VirtLens never writes to the cluster; see [how VirtLens stays read-only](read-only.md).

## Tables: Virtual machines to PVCs

| Table | What it lists | Columns |
| --- | --- | --- |
| [Virtual machines](table-vms.md) | One row per virtual machine (VirtualMachine object). It is the main inventory: each row sums up one VM's size, state, network address, storage and set-up. | 43 |
| [Nodes](table-nodes.md) | One row per node of the cluster. It shows each node's role, health and size, how many VMs run on it, and how heavily it is loaded. | 29 |
| [Disks](table-disks.md) | One row per volume of a VM, including a volume that only the running instance has. It shows how each disk is attached, where it is stored, how big it is and how busy it is. | 23 |
| [Network interfaces](table-nics.md) | One row per network interface of a VM. It shows how each interface is set up, the addresses the running VM reports on it, and its traffic. | 18 |
| [Networks](table-networks.md) | One row is a network a VM can attach to: a NetworkAttachmentDefinition (NAD), a UserDefinedNetwork (UDN) or a ClusterUserDefinedNetwork (CUDN). Use it to see each network's type, address pool, VLAN and how many VMs use it. A NAD that a UDN or CUDN made also has a row. | 18 |
| [Network policy coverage](table-net-policies.md) | One row per network interface of a VM, with the network policies VirtLens can see that select it. It shows which interfaces a policy covers. It does not say what a policy's rules allow. | 12 |
| [Node network policies](table-node-network.md) | One row per enactment of a NodeNetworkConfigurationPolicy on a node. A policy that has no enactment is one row of its own. The table shows what each node network policy did on each node. | 11 |
| [CPU](table-cpu.md) | One row per virtual machine. It shows how the VM's vCPUs are arranged and set up (sockets, cores, threads, pinning, requests and limits) next to the CPU the VM uses. | 18 |
| [Memory](table-memory.md) | One row per virtual machine. It shows the memory the VM has, the memory it is set to have, the memory it asks for and how much of it the guest uses. | 14 |
| [Node interfaces](table-node-nics.md) | One row per network interface of a node, as the NMState operator reports it in the node's NodeNetworkState. It shows the cards, bonds, bridges and VLANs of each node. | 15 |
| [CD-ROMs](table-cdroms.md) | One row per drive of a VM that is a CD-ROM. It shows the volume behind the drive and, where known, where the disc image came from. | 10 |
| [Passed-through devices](table-devices.md) | One row per GPU, host device, USB client passthrough and SR-IOV interface that a VM is given from the hardware of its node. It shows whether KubeVirt permits each device. | 8 |
| [Guest file systems](table-partitions.md) | One row per file system that the guest agent lists for a running VM. A VM with no file system to show gets one row whose note says why. | 11 |
| [Storage classes](table-storage-classes.md) | One row is a StorageClass, the same idea as a datastore in RVTools. Use the table to compare classes, see how many claims and how much requested space each holds, and, for Ceph, how full the pool is. | 19 |
| [PVCs](table-pvcs.md) | One row is a PersistentVolumeClaim (PVC), a request for storage. Use the table to see what each claim is for, which VM uses it, how full it is and whether it is left over and could be reviewed for deletion. | 19 |

## Tables: DataVolumes to Node failure handling

| Table | What it lists | Columns |
| --- | --- | --- |
| [DataVolumes](table-data-volumes.md) | One row is a CDI DataVolume, an import, clone or upload that fills a claim with data. Use the table to follow the progress of a copy and find the VM it belongs to. | 12 |
| [Golden images](table-images.md) | One row is a golden image: a DataSource, joined with the DataImportCron that keeps it up to date. A cron whose DataSource does not exist has a row of its own. Use the table to see which images are ready, where they come from and which VMs use them. | 14 |
| [Snapshots](table-snapshots.md) | One row is a KubeVirt VirtualMachineSnapshot or a CSI VolumeSnapshot. The volume snapshots that a VM snapshot made have rows too. Use the table to see which snapshots exist, whether they are ready, how big they are and which VM they belong to. | 17 |
| [Orphaned snapshot contents](table-snapshot-contents.md) | One row is a VolumeSnapshotContent that no VolumeSnapshot, VM snapshot or group snapshot uses, so it is left behind on the storage. Use the table to find stored snapshots that can be deleted and how much space that could free. | 16 |
| [Templates and instance types](table-templates.md) | One row per OpenShift Template, instance type, cluster instance type, preference or cluster preference that the cluster holds. It shows what a VM can be built from and how many VMs use each. | 12 |
| [Quotas](table-quotas.md) | One row per resource that a ResourceQuota limits, so a quota that limits cpu and memory gives two rows. It shows how much of each limit a namespace has used. | 8 |
| [Limit ranges](table-limits.md) | One row per type and resource of each LimitRange: the default, minimum and maximum a namespace gives to containers, pods or volume claims. | 10 |
| [Live migrations](table-migrations.md) | One row per VirtualMachineInstanceMigration, the object KubeVirt makes to move a running VM to another node. It shows how each migration went and how often the migrations of its VM fail. | 17 |
| [MTV plans](table-mtv.md) | One row per Migration Toolkit for Virtualization plan, migration run or provider. It shows what is set to move, how each run went and which platforms it moves between. | 18 |
| [Events](table-events.md) | One row per event the cluster holds about a VM, an instance, a live migration, a DataVolume, a PVC or a virt-launcher pod, from the last 24 hours. It shows what the cluster reported about those objects. | 10 |
| [Platform operators](table-operators.md) | One row for each platform operator component VirtLens knows (the OpenShift Virtualization objects, the Migration Toolkit for Virtualization, OADP, NMState, the descheduler and the node failure operators), and one row for each ClusterServiceVersion that OLM installed. It shows whether each is installed and healthy. | 12 |
| [Certificates](table-certificates.md) | One row per certificate VirtLens can say something about: cert-manager Certificates, the kubelet certificates of each node, the client certificates shown to the API server, and platform certificates whose expiry VirtLens cannot read. It shows when each one expires and whether that is a problem. | 11 |
| [Node failure handling](table-node-remediation.md) | One row per node health check (NodeHealthCheck or MachineHealthCheck), and one row per worker node that no check that acts is known to cover. It shows whether VMs would be recovered when a node fails. It judges configuration, not whether recovery would work. | 16 |

## Tables: Checkups to DR and backup status

| Table | What it lists | Columns |
| --- | --- | --- |
| [Checkups](table-checkups.md) | One row per KubeVirt checkup result that VirtLens can see: a ConfigMap that carries the label kiagnose/checkup-type, with its Job. It shows whether each checkup passed and, if not, why. | 14 |
| [Health findings](table-findings.md) | One row per health finding that VirtLens's checks raise about the cluster, worst first. It says what is wrong or at risk, what it costs and what to do about it. | 12 |
| [Activity](table-activity.md) | One row per thing that happened to a VM: its creation, a start, a stop or crash, a live migration, a snapshot, a restore, or a cluster event. It is newest first, and it answers what happened to a VM and, where the cluster shows it, what caused it. | 12 |
| [Right-sizing](table-rightsize.md) | One row is one VM. The table compares what each VM has with what it used over the window, and lists VMs that could have fewer vCPUs or less memory, or that have been stopped for a long time. | 16 |
| [Licence counts](table-licence.md) | One row is one node. The table counts the physical cores of the node and the VMs placed on it, with the Windows and Red Hat Enterprise Linux guests, as the numbers a licence count starts from. It is a count only and makes no statement about licences needed. | 12 |
| [Showback](table-showback.md) | One row is one namespace. The table adds up the VMs, vCPUs, memory and provisioned storage of the namespace so that its allocation can be shared out to the team that owns it. It shows what is allocated, not what was used. | 9 |
| [Capacity headroom](table-capacity.md) | One row is one node. The table counts the cores and memory the node still has for new VMs, and how many VMs of four sizes would fit, so that growth and the loss of the largest node can be planned. | 14 |
| [Node drain readiness](table-drain.md) | One row is one node. For each node the table works out what a drain would do to the VMs that run on it, whether the other nodes have room for the VMs that would move, and gives a verdict. It is a check made before maintenance, not a drain. | 11 |
| [What a drain does to each VM](table-drain-vms.md) | One row is one running VM instance (a VirtualMachineInstance on a node that has not finished). The table says what a drain of its node would do to it and why, and it lists the facts the answer rests on. | 10 |
| [Backup coverage](table-backups.md) | One row is one VM. The table says whether a recent KubeVirt snapshot or a recent OADP/Velero backup that VirtLens can see covers the VM. It does not read other backup tools. | 13 |
| [Who can do what](table-access.md) | One row is one subject (a user, a group or a service account) named by one role binding, with the rights over VMs that the binding's role gives. It answers who may view, change, start, stop or open a console on VMs, from the role bindings the cluster holds. | 25 |
| [DR and backup status](table-dr-status.md) | One row is one VM. The table gathers what VirtLens can read that covers the VM: Regional DR replication groups, Kasten policies and restore points, KubeVirt snapshots and OADP backups. It also says that IBM Cloud Backup and Recovery cannot be read from the cluster. | 20 |

## Next steps

- [Understand a dash or "Not known" in a VirtLens table](not-known.md)
- [Filter a VirtLens table with key:value search tokens](search-tokens.md)
- [Save, import and share a view of a VirtLens table](saved-views.md)
- [Reports](reference-reports.md)
- [Command line](reference-command-line.md)
