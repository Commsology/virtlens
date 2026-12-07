# Read the backup coverage report in VirtLens: cards and lists

Says, for each VM, whether a recent KubeVirt snapshot or a recent OADP/Velero backup that VirtLens can see covers it. This page lists its cards and lists.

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

Says, for each VM, whether a recent KubeVirt snapshot or a recent OADP/Velero backup that VirtLens can see covers it. Recent means at most 48 hours old when the inventory was taken. VirtLens does not read Veeam, Cohesity, Kasten, IBM Cloud Backup and Recovery or Regional DR here, so a VM with no recent backup VirtLens can see may still be protected by one of them. A user who may read only some namespaces cannot read Velero's backups, which are kept in the namespace OADP runs in, so the backup counts are not known.

The rows of the report are in the table [Backup coverage](table-backups.md), which has its own columns, filters and exports.

A number that rests on things that could not be checked never leads as a count: when none could be checked it is not known and says why, and when some could not, the card says how many are left out. See [what a dash means](not-known.md).

## Cards

Each card is one number of the report's summary. Where a label names a size or a threshold, it is the label the default settings give.

### VMs

- **Id:** `vms`
- **What it counts:** Every VM listed.
- **When it is not known:** Never. It is a count of the VMs listed.

### VMs with a snapshot and a backup

- **Id:** `both`
- **What it counts:** VMs with a recent ready snapshot and a recent completed backup.
- **When it is not known:** Not known when either the snapshots or Velero's backups could not be read; the card then shows the reason and no number. A note warns that a backup that selects a VM may not hold its disks.

### VMs with a snapshot only

- **Id:** `snapshot`
- **What it counts:** VMs with a recent ready snapshot and no recent completed backup that VirtLens can see.
- **When it is not known:** Not known when the snapshots could not be read. When Velero's backups could not be read, the count stands and a note says a VM counted here may also have a backup.

### VMs with a backup only

- **Id:** `backup`
- **What it counts:** VMs with a recent completed backup and no recent snapshot.
- **When it is not known:** Not known when either the snapshots or Velero's backups could not be read; the card then shows the reason and no number.

### VMs with no recent backup VirtLens can see

- **Id:** `none`
- **What it counts:** VMs with neither a recent snapshot nor a recent completed backup that VirtLens can see, and with nothing unread that could cover them.
- **When it is not known:** Not known when no VM could be checked. When only some could not, the count stands and a note says how many VMs are left out.

### VMs whose coverage is not known

- **Id:** `notknown`
- **What it counts:** VMs whose coverage could not be told: something needed to judge them could not be read, or the inventory has no time.
- **When it is not known:** Never. It is a count, and 0 means every VM could be judged.

## Next steps

- [Find a VirtLens report and read its cards and lists](reference-reports.md)
- [Read the backup coverage table in VirtLens](table-backups.md)
- [Run the VirtLens reports and read their cards](tutorial-reports.md)
- [Export the VirtLens inventory to an Excel workbook](tutorial-export-workbook.md)
