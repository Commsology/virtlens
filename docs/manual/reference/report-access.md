# Read the who can do what report in VirtLens: cards and lists

Says who may do what to VMs, from the role bindings and roles the cluster holds: view, change, delete, start, stop, migrate, open a console and more.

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

Says who may do what to VMs, from the role bindings and roles the cluster holds: view, change, delete, start, stop, migrate, open a console and more. It reads RBAC only. It does not look at admission, impersonation, other authorizers, SecurityContextConstraints, or the members of a group, so a subject with no row is not known to have no access. A user who may read only some namespaces sees the bindings of those namespaces, and the cards say the count could be higher.

The rows of the report are in the table [Who can do what](table-access.md), which has its own columns, filters and exports.

A number that rests on things that could not be checked never leads as a count: when none could be checked it is not known and says why, and when some could not, the card says how many are left out. See [what a dash means](not-known.md).

## Cards

Each card is one number of the report's summary. Where a label names a size or a threshold, it is the label the default settings give.

### Subjects with rights over VMs

- **Id:** `subjects`
- **What it counts:** Distinct subjects (users, groups and service accounts) with at least one right over VMs, through any binding that was read.
- **When it is not known:** Not known when no binding could be read. When some bindings have roles that could not be read, or the bindings of some namespaces could not be read, the card shows the reason and no number, because the count could be higher.

### Subjects who can delete VMs

- **Id:** `delete`
- **What it counts:** Distinct subjects whose role gives the right to delete VMs (yes: for every VM, not only for named VMs).
- **When it is not known:** Not known under the same rules as the subjects card.

### Subjects who can open a console

- **Id:** `console`
- **What it counts:** Distinct subjects who can open a console or a VNC session on VMs.
- **When it is not known:** Not known under the same rules as the subjects card.

### Subjects with rights in every namespace

- **Id:** `clusterwide`
- **What it counts:** Distinct subjects with rights over VMs through a cluster-wide binding, so in every namespace.
- **When it is not known:** Not known when the cluster-wide bindings could not be read, or when some of them have roles that could not be read.

### Bindings whose rights are not known

- **Id:** `notknown`
- **What it counts:** Bindings whose role could not be read, so their rights are not known.
- **When it is not known:** Not known when no binding could be read. Otherwise it is a count, and 0 means every role was read.

## Lists

Each list is a short list of counts in the report's summary.

### Subjects who hold each right

- **Id:** `rights`
- **What it counts:** For each right over VMs, how many distinct subjects hold it for every VM (yes) in the bindings read.
- **When it is not known:** Not shown when anything the counts rest on could not be read: the list is left out, because a count that left out what could not be read would be taken for the whole.

## Next steps

- [Find a VirtLens report and read its cards and lists](reference-reports.md)
- [Read the who can do what table in VirtLens](table-access.md)
- [Run the VirtLens reports and read their cards](tutorial-reports.md)
- [Export the VirtLens inventory to an Excel workbook](tutorial-export-workbook.md)
