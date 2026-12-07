# Read the DR and backup status report in VirtLens

This page describes the DR and backup status report of VirtLens: its cards and lists, its thresholds, and when each number is not known.

![Read a VirtLens report page: cards, lists and thresholds: a diagram of Report page, Card, List, Table, drawn inside Your browser, VirtLens.](images/reference-reports.drawio.svg)

[Download the diagram](images/reference-reports.drawio.svg) to open and edit it in draw.io.

Bold labels show what a report page describes. Grey frames show the surrounding context.

1. A card is one number.
2. A list is a short list of counts.
3. The rows are in a table with its own page.

This page is made from VirtLens's own registries, so it always matches the version that you run.

## Terms used in this page

- **Report**: a table with a short summary of its rows.
- **Card**: one number of the report's summary.
- **List**: a short list of counts in the report's summary.
- **not known**: VirtLens could not find out the value, for example because your rights do not allow it to read the object. The cell or the table says why.

Gathers, for each VM, what VirtLens can read that covers it: Regional DR volume replication groups, Kasten policies and restore points, recent KubeVirt snapshots and recent OADP backups. A replication group that lists a VM's disk is not proof that the VM can be recovered, and the report never states a recovery point objective. IBM Cloud Backup and Recovery cannot be read from the cluster, so the report says only whether its components are present. A user who may read only some namespaces cannot read some of these objects, so the answer for those products is not known.

The rows of the report are in the table [DR and backup status](table-dr-status.md), which has its own columns, filters and exports.

A number that rests on things that could not be checked never leads as a count: when none could be checked it is not known and says why, and when some could not, the card says how many are left out. See [what a dash means](not-known.md).

## Cards

Each card is one number of the report's summary. Where a label names a size or a threshold, it is the label the default settings give.

### VMs

- **Id:** `vms`
- **What it counts:** Every VM listed.
- **When it is not known:** Never. It is a count of the VMs listed.

### VMs whose disks a replication group lists

- **Id:** `regional`
- **What it counts:** VMs whose disks a Regional DR volume replication group lists, wholly or in part.
- **When it is not known:** Not known when Regional DR's replication groups could not be read, or when no VM could be checked. When only some VMs could not, the count stands and a note says how many are left out. A note says a listed disk is not proof the VM can be recovered.

### VMs a Kasten policy selects

- **Id:** `kasten`
- **What it counts:** VMs that a Kasten policy with a backup action selects.
- **When it is not known:** Not known when Kasten's policies could not be read, or when no VM could be checked. When only some VMs could not, the count stands and a note says how many are left out.

### VMs with no DR or backup VirtLens can see

- **Id:** `none`
- **What it counts:** VMs for which no Regional DR group, Kasten policy or restore point, recent snapshot or recent backup was found, and with nothing unread that could cover them.
- **When it is not known:** Not known when no VM could be checked. When only some could not, the count stands and a note says how many VMs are left out.

### VMs whose answer is not known

- **Id:** `notknown`
- **What it counts:** VMs whose answer could not be told, because something needed to judge them could not be read.
- **When it is not known:** Never. It is a count, and 0 means every VM could be judged.

## Next steps

- [Find a VirtLens report and read its cards and lists](reference-reports.md)
- [Read the DR and backup status table in VirtLens](table-dr-status.md)
- [Run the VirtLens reports and read their cards](tutorial-reports.md)
- [Export the VirtLens inventory to an Excel workbook](tutorial-export-workbook.md)
