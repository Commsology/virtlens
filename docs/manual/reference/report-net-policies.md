# Read the network policy coverage report in VirtLens

Says, for each network interface of each VM, whether a NetworkPolicy or a MultiNetworkPolicy that VirtLens can read selects it. Each one names what it counts.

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

Says, for each network interface of each VM, whether a NetworkPolicy or a MultiNetworkPolicy that VirtLens can read selects it. A NetworkPolicy does not police a secondary network; only a MultiNetworkPolicy can, and only where it is switched on. VirtLens does not read admin network policies, EgressFirewall, or firewalls outside the cluster, so an interface with no policy VirtLens can see may still be restricted.

The rows of the report are in the table [Network policy coverage](table-net-policies.md), which has its own columns, filters and exports.

A number that rests on things that could not be checked never leads as a count: when none could be checked it is not known and says why, and when some could not, the card says how many are left out. See [what a dash means](not-known.md).

## Cards

Each card is one number of the report's summary. Where a label names a size or a threshold, it is the label the default settings give.

### VMs

- **Id:** `vms`
- **What it counts:** VMs that have at least one interface in the table.
- **When it is not known:** Never. It is a count of the VMs with a row.

### VM interfaces

- **Id:** `interfaces`
- **What it counts:** Every VM interface in the table: one row for each interface of each VM.
- **When it is not known:** Never. It is a count of the rows.

### Interfaces a policy selects

- **Id:** `selected`
- **What it counts:** Interfaces that a NetworkPolicy or MultiNetworkPolicy selects.
- **When it is not known:** Not known when no interface could be checked. When only some could not, the count stands and a note says how many interfaces are left out.

### Interfaces with no policy VirtLens can see

- **Id:** `none`
- **What it counts:** Interfaces that no policy VirtLens can read selects, and on which a policy could be enforced.
- **When it is not known:** Not known when no interface could be checked. When only some could not, the count stands and a note says how many interfaces are left out.

### Interfaces where a policy cannot be enforced here

- **Id:** `notenforceable`
- **What it counts:** Interfaces on a secondary network where MultiNetworkPolicy is switched off in the cluster network configuration, so no policy can be enforced there.
- **When it is not known:** Not known when no interface could be checked. When only some could not, the count stands and a note says how many interfaces are left out.

### Interfaces whose coverage is not known

- **Id:** `notknown`
- **What it counts:** Interfaces whose coverage could not be told, because something needed to judge them could not be read.
- **When it is not known:** Never. It is a count, and 0 means every interface could be judged.

## Next steps

- [Find a VirtLens report and read its cards and lists](reference-reports.md)
- [Read the network policy coverage table in VirtLens](table-net-policies.md)
- [Run the VirtLens reports and read their cards](tutorial-reports.md)
- [Export the VirtLens inventory to an Excel workbook](tutorial-export-workbook.md)
