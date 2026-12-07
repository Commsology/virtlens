# Read the DR and backup status table in VirtLens

One row is one VM. It also says that IBM Cloud Backup and Recovery cannot be read from the cluster. This page describes all 20 columns.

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

One row is one VM. The table gathers what VirtLens can read that covers the VM: Regional DR replication groups, Kasten policies and restore points, KubeVirt snapshots and OADP backups. It also says that IBM Cloud Backup and Recovery cannot be read from the cluster.

This is the table of the [DR and backup status report](report-dr-status.md). The report summarises this table in numbers.

## Where the rows come from

- **Rows:** one per object listed from `virtualmachines.kubevirt.io`, read with your own token. You need the right to list it.
- **Better with:** `volumereplicationgroups.ramendr.openshift.io`. Without the right to list it, the table is partly shown: Regional DR is not known.
- **Better with:** `volumereplications.replication.storage.openshift.io`. Without the right to list it, the table is partly shown: the replication class of a disk is not known.
- **Better with:** `volumereplicationclasses.replication.storage.openshift.io`. Without the right to list it, the table is partly shown: flattenMode is not known.
- **Better with:** `volumegroupreplications.replication.storage.openshift.io`. Without the right to list it, the table is partly shown: the group replication of a disk is not known.
- **Better with:** `volumegroupreplicationclasses.replication.storage.openshift.io`. Without the right to list it, the table is partly shown: flattenMode of a group class is not known.
- **Better with:** `policies.config.kio.kasten.io`. Without the right to list it, the table is partly shown: Kasten is not known.
- **Better with:** `restorepoints.apps.kio.kasten.io`. Without the right to list it, the table is partly shown: the newest Kasten restore point is not known.
- **Better with:** `pods`. Without the right to list it, the table is partly shown: IBM Cloud Backup and Recovery's components are not known.
- **Better with:** `virtualmachinesnapshots.snapshot.kubevirt.io`. Without the right to list it, the table is partly shown: snapshot coverage is not known.
- **Better with:** `backups.velero.io`. Without the right to list it, the table is partly shown: OADP's backups are not known.

## When the table is not known (part 1 of 6)

A dash (`–`) is how an empty cell looks. It means one of two things: VirtLens could not find out the value (not known), or there is nothing to show (none). It is empty in a CSV file and a workbook, and it is never 0. Each column section says when its cell is a dash and which of the two it means. See [what a dash means](not-known.md). The whole table can also be not known, and then it shows one of these sentences:

- **The cluster does not serve it:** `virtualmachines.kubevirt.io` is not installed on this cluster (the cluster does not serve it), so there is nothing to list here.
- **Your rights do not allow listing it:** Not readable: your rights do not allow listing `virtualmachines.kubevirt.io`. The notice at the top of the page says which role would allow it.

With several clusters, a table read across them has a first column, **Cluster**: The cluster the row was read from: the name in the clusters file.

### When your rights do not allow listing `volumereplicationgroups.ramendr.openshift.io`

Partly shown: your rights do not allow listing `volumereplicationgroups.ramendr.openshift.io`, so Regional DR is not known. The notice at the top of the page says which role would allow it. VirtLens reads Regional DR's volume replication groups and volume replications on this cluster, Kasten's policies and restore points, KubeVirt snapshots and OADP/Velero backups and schedules. It does not read the DRPlacementControl and DRPolicy objects (they are on the hub cluster), IBM Cloud Backup and Recovery's protection groups and recovery points (they are kept in IBM's service), or anything of Veeam, Cohesity, Trilio or RackWare, so a VM shown as having nothing may still be protected by one of them. A replication group that lists a VM's disk is not proof that the VM can be recovered, and VirtLens never states a recovery point objective: it shows the schedule interval and the time of the last sync. VirtLens reads a VM's disks from its definition (its volumes and data volume templates), not the volumes hot-plugged into it while it runs (`status.volumeStatus`), so a hot-plugged disk is not judged. Your rights do not allow listing volume replication groups, so Regional DR is not known. No IBM Cloud Backup and Recovery component was found: no pod runs in ibm-brs-data-source-connector or in a namespace starting brs-backup-agent-, where IBM's install puts its connector and agent. A connector installed in another namespace would not be found.


## When the table is not known (part 2 of 6)

### When your rights do not allow listing `volumereplications.replication.storage.openshift.io`

Partly shown: your rights do not allow listing `volumereplications.replication.storage.openshift.io`, so the replication class of a disk is not known. The notice at the top of the page says which role would allow it. VirtLens reads Regional DR's volume replication groups and volume replications on this cluster, Kasten's policies and restore points, KubeVirt snapshots and OADP/Velero backups and schedules. It does not read the DRPlacementControl and DRPolicy objects (they are on the hub cluster), IBM Cloud Backup and Recovery's protection groups and recovery points (they are kept in IBM's service), or anything of Veeam, Cohesity, Trilio or RackWare, so a VM shown as having nothing may still be protected by one of them. A replication group that lists a VM's disk is not proof that the VM can be recovered, and VirtLens never states a recovery point objective: it shows the schedule interval and the time of the last sync. VirtLens reads a VM's disks from its definition (its volumes and data volume templates), not the volumes hot-plugged into it while it runs (`status.volumeStatus`), so a hot-plugged disk is not judged. No IBM Cloud Backup and Recovery component was found: no pod runs in ibm-brs-data-source-connector or in a namespace starting brs-backup-agent-, where IBM's install puts its connector and agent. A connector installed in another namespace would not be found.

### When your rights do not allow listing `volumereplicationclasses.replication.storage.openshift.io`

Partly shown: your rights do not allow listing `volumereplicationclasses.replication.storage.openshift.io`, so flattenMode is not known. The notice at the top of the page says which role would allow it. VirtLens reads Regional DR's volume replication groups and volume replications on this cluster, Kasten's policies and restore points, KubeVirt snapshots and OADP/Velero backups and schedules. It does not read the DRPlacementControl and DRPolicy objects (they are on the hub cluster), IBM Cloud Backup and Recovery's protection groups and recovery points (they are kept in IBM's service), or anything of Veeam, Cohesity, Trilio or RackWare, so a VM shown as having nothing may still be protected by one of them. A replication group that lists a VM's disk is not proof that the VM can be recovered, and VirtLens never states a recovery point objective: it shows the schedule interval and the time of the last sync. VirtLens reads a VM's disks from its definition (its volumes and data volume templates), not the volumes hot-plugged into it while it runs (`status.volumeStatus`), so a hot-plugged disk is not judged. No IBM Cloud Backup and Recovery component was found: no pod runs in ibm-brs-data-source-connector or in a namespace starting brs-backup-agent-, where IBM's install puts its connector and agent. A connector installed in another namespace would not be found.


## When the table is not known (part 3 of 6)

### When your rights do not allow listing `volumegroupreplications.replication.storage.openshift.io`

Partly shown: your rights do not allow listing `volumegroupreplications.replication.storage.openshift.io`, so the group replication of a disk is not known. The notice at the top of the page says which role would allow it. VirtLens reads Regional DR's volume replication groups and volume replications on this cluster, Kasten's policies and restore points, KubeVirt snapshots and OADP/Velero backups and schedules. It does not read the DRPlacementControl and DRPolicy objects (they are on the hub cluster), IBM Cloud Backup and Recovery's protection groups and recovery points (they are kept in IBM's service), or anything of Veeam, Cohesity, Trilio or RackWare, so a VM shown as having nothing may still be protected by one of them. A replication group that lists a VM's disk is not proof that the VM can be recovered, and VirtLens never states a recovery point objective: it shows the schedule interval and the time of the last sync. VirtLens reads a VM's disks from its definition (its volumes and data volume templates), not the volumes hot-plugged into it while it runs (`status.volumeStatus`), so a hot-plugged disk is not judged. No IBM Cloud Backup and Recovery component was found: no pod runs in ibm-brs-data-source-connector or in a namespace starting brs-backup-agent-, where IBM's install puts its connector and agent. A connector installed in another namespace would not be found.

### When your rights do not allow listing `volumegroupreplicationclasses.replication.storage.openshift.io`

Partly shown: your rights do not allow listing `volumegroupreplicationclasses.replication.storage.openshift.io`, so flattenMode of a group class is not known. The notice at the top of the page says which role would allow it. VirtLens reads Regional DR's volume replication groups and volume replications on this cluster, Kasten's policies and restore points, KubeVirt snapshots and OADP/Velero backups and schedules. It does not read the DRPlacementControl and DRPolicy objects (they are on the hub cluster), IBM Cloud Backup and Recovery's protection groups and recovery points (they are kept in IBM's service), or anything of Veeam, Cohesity, Trilio or RackWare, so a VM shown as having nothing may still be protected by one of them. A replication group that lists a VM's disk is not proof that the VM can be recovered, and VirtLens never states a recovery point objective: it shows the schedule interval and the time of the last sync. VirtLens reads a VM's disks from its definition (its volumes and data volume templates), not the volumes hot-plugged into it while it runs (`status.volumeStatus`), so a hot-plugged disk is not judged. No IBM Cloud Backup and Recovery component was found: no pod runs in ibm-brs-data-source-connector or in a namespace starting brs-backup-agent-, where IBM's install puts its connector and agent. A connector installed in another namespace would not be found.


## When the table is not known (part 4 of 6)

### When your rights do not allow listing `policies.config.kio.kasten.io`

Partly shown: your rights do not allow listing `policies.config.kio.kasten.io`, so Kasten is not known. The notice at the top of the page says which role would allow it. VirtLens reads Regional DR's volume replication groups and volume replications on this cluster, Kasten's policies and restore points, KubeVirt snapshots and OADP/Velero backups and schedules. It does not read the DRPlacementControl and DRPolicy objects (they are on the hub cluster), IBM Cloud Backup and Recovery's protection groups and recovery points (they are kept in IBM's service), or anything of Veeam, Cohesity, Trilio or RackWare, so a VM shown as having nothing may still be protected by one of them. A replication group that lists a VM's disk is not proof that the VM can be recovered, and VirtLens never states a recovery point objective: it shows the schedule interval and the time of the last sync. VirtLens reads a VM's disks from its definition (its volumes and data volume templates), not the volumes hot-plugged into it while it runs (`status.volumeStatus`), so a hot-plugged disk is not judged. Your rights do not allow listing Kasten's policies, so Kasten is not known. No IBM Cloud Backup and Recovery component was found: no pod runs in ibm-brs-data-source-connector or in a namespace starting brs-backup-agent-, where IBM's install puts its connector and agent. A connector installed in another namespace would not be found.

### When your rights do not allow listing `restorepoints.apps.kio.kasten.io`

Partly shown: your rights do not allow listing `restorepoints.apps.kio.kasten.io`, so the newest Kasten restore point is not known. The notice at the top of the page says which role would allow it. VirtLens reads Regional DR's volume replication groups and volume replications on this cluster, Kasten's policies and restore points, KubeVirt snapshots and OADP/Velero backups and schedules. It does not read the DRPlacementControl and DRPolicy objects (they are on the hub cluster), IBM Cloud Backup and Recovery's protection groups and recovery points (they are kept in IBM's service), or anything of Veeam, Cohesity, Trilio or RackWare, so a VM shown as having nothing may still be protected by one of them. A replication group that lists a VM's disk is not proof that the VM can be recovered, and VirtLens never states a recovery point objective: it shows the schedule interval and the time of the last sync. VirtLens reads a VM's disks from its definition (its volumes and data volume templates), not the volumes hot-plugged into it while it runs (`status.volumeStatus`), so a hot-plugged disk is not judged. No IBM Cloud Backup and Recovery component was found: no pod runs in ibm-brs-data-source-connector or in a namespace starting brs-backup-agent-, where IBM's install puts its connector and agent. A connector installed in another namespace would not be found.


## When the table is not known (part 5 of 6)

### When your rights do not allow listing `pods`

Partly shown: your rights do not allow listing pods, so IBM Cloud Backup and Recovery's components are not known. The notice at the top of the page says which role would allow it. VirtLens reads Regional DR's volume replication groups and volume replications on this cluster, Kasten's policies and restore points, KubeVirt snapshots and OADP/Velero backups and schedules. It does not read the DRPlacementControl and DRPolicy objects (they are on the hub cluster), IBM Cloud Backup and Recovery's protection groups and recovery points (they are kept in IBM's service), or anything of Veeam, Cohesity, Trilio or RackWare, so a VM shown as having nothing may still be protected by one of them. A replication group that lists a VM's disk is not proof that the VM can be recovered, and VirtLens never states a recovery point objective: it shows the schedule interval and the time of the last sync. VirtLens reads a VM's disks from its definition (its volumes and data volume templates), not the volumes hot-plugged into it while it runs (`status.volumeStatus`), so a hot-plugged disk is not judged. IBM Cloud Backup and Recovery is not known: your rights do not allow listing pods, so its components are not known.

### When your rights do not allow listing `virtualmachinesnapshots.snapshot.kubevirt.io`

Partly shown: your rights do not allow listing `virtualmachinesnapshots.snapshot.kubevirt.io`, so snapshot coverage is not known. The notice at the top of the page says which role would allow it. VirtLens reads Regional DR's volume replication groups and volume replications on this cluster, Kasten's policies and restore points, KubeVirt snapshots and OADP/Velero backups and schedules. It does not read the DRPlacementControl and DRPolicy objects (they are on the hub cluster), IBM Cloud Backup and Recovery's protection groups and recovery points (they are kept in IBM's service), or anything of Veeam, Cohesity, Trilio or RackWare, so a VM shown as having nothing may still be protected by one of them. A replication group that lists a VM's disk is not proof that the VM can be recovered, and VirtLens never states a recovery point objective: it shows the schedule interval and the time of the last sync. VirtLens reads a VM's disks from its definition (its volumes and data volume templates), not the volumes hot-plugged into it while it runs (`status.volumeStatus`), so a hot-plugged disk is not judged. No IBM Cloud Backup and Recovery component was found: no pod runs in ibm-brs-data-source-connector or in a namespace starting brs-backup-agent-, where IBM's install puts its connector and agent. A connector installed in another namespace would not be found.


## When the table is not known (part 6 of 6)

### When your rights do not allow listing `backups.velero.io`

Partly shown: your rights do not allow listing `backups.velero.io`, so OADP's backups are not known. The notice at the top of the page says which role would allow it. VirtLens reads Regional DR's volume replication groups and volume replications on this cluster, Kasten's policies and restore points, KubeVirt snapshots and OADP/Velero backups and schedules. It does not read the DRPlacementControl and DRPolicy objects (they are on the hub cluster), IBM Cloud Backup and Recovery's protection groups and recovery points (they are kept in IBM's service), or anything of Veeam, Cohesity, Trilio or RackWare, so a VM shown as having nothing may still be protected by one of them. A replication group that lists a VM's disk is not proof that the VM can be recovered, and VirtLens never states a recovery point objective: it shows the schedule interval and the time of the last sync. VirtLens reads a VM's disks from its definition (its volumes and data volume templates), not the volumes hot-plugged into it while it runs (`status.volumeStatus`), so a hot-plugged disk is not judged. No IBM Cloud Backup and Recovery component was found: no pod runs in ibm-brs-data-source-connector or in a namespace starting brs-backup-agent-, where IBM's install puts its connector and agent. A connector installed in another namespace would not be found.


## Columns (part 1 of 6)

### VM

Opens the VM in the VMs table.

- **Key:** `vm`
- **Where the value comes from:** `metadata.name` of the VirtualMachine.
- **When the cell is a dash:** Never. Every VM has a name.
- **Type:** text that names an object of another table.
- **Opens:** the [Virtual machines](table-vms.md) table, filtered to rows whose VM equals the cell.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** searched as text, anywhere in the cell, ignoring case.
- **Export:** a CSV file and a workbook sheet hold it under the heading `VM`.

### Namespace

The namespace the VM is in.

- **Key:** `namespace`
- **Where the value comes from:** `metadata.namespace` of the VirtualMachine.
- **When the cell is a dash:** Never. Every VM has a namespace.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Namespace`.

### Status

The VM's status. A stopped VM is listed: its disks can still be lost.

- **Key:** `status`
- **Where the value comes from:** `status.printableStatus` of the VirtualMachine.
- **When the cell is a dash:** A dash when the VirtualMachine has no printable status.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Status`.

### What VirtLens sees

What VirtLens read that covers the VM: Regional DR (a replication group lists its disks), a Kasten policy or restore point, a recent KubeVirt snapshot, a recent OADP backup. No DR or backup VirtLens can see: nothing it reads covers the VM. That does not mean the VM is unprotected. VirtLens reads Regional DR's volume replication groups and volume replications on this cluster, Kasten's policies and restore points, KubeVirt snapshots and OADP/Velero backups and schedules. It does not read the DRPlacementControl and DRPolicy objects (they are on the hub cluster), IBM Cloud Backup and Recovery's protection groups and recovery points (they are kept in IBM's service), or anything of Veeam, Cohesity, Trilio or RackWare, so a VM shown as having nothing may still be protected by one of them. Not known: the answer needs something VirtLens could not read, and the reason column says what.

- **Key:** `seen`
- **Where the value comes from:** Rule: the words Regional DR, Kasten policy, Kasten restore point, Snapshot and Backup for each kind that covers the VM, from the columns of this row; else Not known when any of the three could not be read; else No DR or backup VirtLens can see.
- **When the cell is a dash:** Never. When nothing can be said the cell holds the words Not known or No DR or backup VirtLens can see.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `What VirtLens sees`.


## Columns (part 2 of 6)

### Regional DR

Whether a Regional DR volume replication group on this cluster lists the VM's disks. A replication group that lists a VM's disk is not proof that the VM can be recovered, and VirtLens never states a recovery point objective: it shows the schedule interval and the time of the last sync. Not installed: the cluster does not serve the kind. Not known: it could not be read.

- **Key:** `regional`
- **Where the value comes from:** Whether a VolumeReplicationGroup on the cluster lists the VM's disks: the claims named in the VM's `spec.template.spec.volumes` and `spec.dataVolumeTemplates` are matched with the claims the group lists.
- **When the cell is a dash:** Never. The cell holds a state: Not installed, Not known, No persistent disk, No replication group lists its disks, and the others.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Regional DR`.

### Role

Primary: this cluster runs the VM and replicates it to its peer. Secondary: this cluster holds the copy. Empty when the group does not say.

- **Key:** `role`
- **Where the value comes from:** `status.state` of the VolumeReplicationGroup that lists the VM's disks.
- **When the cell is a dash:** A dash when no replication group lists the VM's disks, when Regional DR is not installed or could not be read, or when the group does not say. It is also empty when the groups that list the disks give different roles.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Role`.

### Replication group

The volume replication group that lists the VM's disks, or the one in its namespace.

- **Key:** `group`
- **Where the value comes from:** `metadata.name` of each VolumeReplicationGroup that lists the VM's disks, or the one that covers the VM's namespace.
- **When the cell is a dash:** A dash when no group lists the disks or covers the namespace, or when Regional DR could not be read.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Replication group`.

### Schedule

How often the group replicates, as the group writes it (5m, 1h, 1d). Empty when it does not say.

- **Key:** `interval`
- **Where the value comes from:** `spec.async.schedulingInterval` of the VolumeReplicationGroup.
- **When the cell is a dash:** A dash when no replication group lists the VM's disks, when Regional DR is not installed or could not be read, or when the group does not say. It is also empty when the groups give different intervals.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Schedule`.


## Columns (part 3 of 6)

### Last sync

When the oldest of the VM's listed disks last finished a sync to the peer, as the group reports it. Empty when it does not say. A sync that finished does not show the peer can start the VM.

- **Key:** `lastSync`
- **Where the value comes from:** The oldest last-sync time of the VM's listed disks, as the VolumeReplicationGroup reports it; the group's own time when no disk has one.
- **When the cell is a dash:** A dash when no replication group lists the VM's disks, when Regional DR is not installed or could not be read, or when the group does not say.
- **Type:** date and time.
- **Filter:** none.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Last sync`.

### Group reports data protected

The group's DataProtected condition for the VM's disks: True means the group says the data is in complete sync with its peer; False means it does not. Empty when the group does not say.

- **Key:** `protected`
- **Where the value comes from:** The DataProtected condition of the VolumeReplicationGroup for the VM's disks: False if any says False, True when every one says True.
- **When the cell is a dash:** A dash when no replication group lists the VM's disks, when Regional DR is not installed or could not be read, or when the group does not say. It is also empty when the group sets no DataProtected condition.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Group reports data protected`.

### Disks made from a snapshot

A disk made from a snapshot of another has an RBD parent, and replication cannot be enabled on it until it is flattened. VirtLens cannot read the parent; it reads what makes one, and whether the replication class sets flattenMode to force.

- **Key:** `cloneDisks`
- **Where the value comes from:** The VM's claims that were made from a snapshot of another (an RBD parent), with the replication class's flattenMode (`spec.parameters`), when replication cannot be enabled on them until flattened.
- **When the cell is a dash:** A dash when no disk is in that state, or when no group lists the disks.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Disks made from a snapshot`.


## Columns (part 4 of 6)

### Kasten

A policy selects it: a Kasten policy with a backup action, which Kasten has validated, selects the VM. Kasten's own selectors are read by its documented rules; one VirtLens cannot decide leaves the VM not known.

- **Key:** `kasten`
- **Where the value comes from:** Whether a Kasten Policy selects the VM: the policy's selectors are read by Kasten's documented rules, and the policy must have a backup action and be valid.
- **When the cell is a dash:** Never. The cell holds a state: Not installed, Not known, No policy selects it, and the others.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Kasten`.

### Kasten policies

The policies that select the VM. A paused one says so: it takes no backups.

- **Key:** `kastenPolicies`
- **Where the value comes from:** `metadata.name` of each Kasten Policy that selects the VM, with (paused) or on-demand when it takes no scheduled backups.
- **When the cell is a dash:** A dash when no policy selects the VM, or when Kasten could not be read.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Kasten policies`.

### Newest Kasten restore point

The action time of the newest restore point that holds the VM or its whole namespace. A restore point may not hold every disk of the VM.

- **Key:** `kastenRestorePoint`
- **Where the value comes from:** The action time of the newest Kasten RestorePoint that holds the VM or its whole namespace.
- **When the cell is a dash:** A dash when no restore point holds the VM, or when restore points could not be read.
- **Type:** date and time.
- **Filter:** none.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Newest Kasten restore point`.

### Kasten export profile

The profile a selecting policy exports to. Empty when none does.

- **Key:** `kastenExport`
- **Where the value comes from:** The export profile named by the export action of a Kasten Policy that selects the VM.
- **When the cell is a dash:** A dash when no selecting policy has an export action.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Kasten export profile`.


## Columns (part 5 of 6)

### IBM Cloud Backup and Recovery

Not visible from the cluster: IBM's components run here, but the protection groups, schedules and recovery points are kept in IBM's service, so which VMs it covers cannot be read. No component found: no pod runs where IBM's install puts its connector and agent.

- **Key:** `brs`
- **Where the value comes from:** Whether pods run where IBM's install puts its connector and its agent (the connector's namespace, and namespaces named brs-backup-agent followed by an id). IBM's protection groups are kept in IBM's service and are not read.
- **When the cell is a dash:** Never. The cell holds a state: Not visible from the cluster, No component found or Not known.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `IBM Cloud Backup and Recovery`.

### KubeVirt snapshot and OADP

The Backup coverage report's answer for the VM (the same code).

- **Key:** `oadp`
- **Where the value comes from:** The coverage column of the Backup coverage report for the VM (the same code).
- **When the cell is a dash:** Never. The cell holds the same coverage words as the Backup coverage report, including Not known.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `KubeVirt snapshot and OADP`.

### Last completed OADP backup

From the Backup coverage report.

- **Key:** `oadpLast`
- **Where the value comes from:** The last completed backup column of the Backup coverage report for the VM.
- **When the cell is a dash:** A dash when no completed Velero backup selects the VM, or when Velero's backups could not be read.
- **Type:** date and time.
- **Filter:** none.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Last completed OADP backup`.

### Reason

Why something is not known, or a caution about a known answer. Empty otherwise.

- **Key:** `reason`
- **Where the value comes from:** A sentence the report writes: why Regional DR, Kasten or OADP coverage is not known, or a caution that a snapshot or backup is dated after the inventory was taken.
- **When the cell is a dash:** A dash when nothing is unknown for the VM and there is nothing to caution about.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Reason`.


## Columns (part 6 of 6)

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
- [Read the DR and backup status report in VirtLens](report-dr-status.md)
- [Filter a VirtLens table with key:value search tokens](search-tokens.md)
- [Save, import and share a view of a VirtLens table](saved-views.md)
- [Find why VirtLens shows Not known or a dash in a cell](troubleshoot-not-known.md)
- [Export the VirtLens inventory to an Excel workbook](tutorial-export-workbook.md)
