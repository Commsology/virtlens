# Read the right-sizing report in VirtLens: cards and lists

Shows which VMs have more vCPUs or memory than they used over a window of days, and which VMs have been stopped for a long time or never started.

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
- **Threshold**: a line that the report draws. A flag of `virtlens serve` sets it, or the cluster does.
- **not known**: VirtLens could not find out the value, for example because your rights do not allow it to read the object. The cell or the table says why.

Shows which VMs have more vCPUs or memory than they used over a window of days, and which VMs have been stopped for a long time or never started. The usage figures come from Prometheus; the thresholds are VirtLens's own and are set by flags. A user who may read only some namespaces sees only the VMs of those namespaces, and the page says so.

The rows of the report are in the table [Right-sizing](table-rightsize.md), which has its own columns, filters and exports.

A number that rests on things that could not be checked never leads as a count: when none could be checked it is not known and says why, and when some could not, the card says how many are left out. See [what a dash means](not-known.md).

## Thresholds

The lines the report draws. The value here is the default of a flag; the page shows the value in force. A line set by the cluster has no default here.

| Line | Default | Set by |
| --- | --- | --- |
| Suggest fewer vCPUs when the 95th-percentile CPU use is less than | 20 % of the VM's vCPUs | `--rightsize-cpu-percent` |
| Suggest less memory when the average guest memory in use is less than | 40 % of the guest's memory | `--rightsize-memory-percent` |
| Flag a VM stopped for more than | 30 days | `--rightsize-stopped-days` |
| Read usage over the last | 7 days | `--rightsize-window-days` |
| Make a usage suggestion only for a VM with at least | 7 days of data | `--rightsize-min-days` |

## Cards

Each card is one number of the report's summary. Where a label names a size or a threshold, it is the label the default settings give.

### VMs that could have fewer vCPUs

- **Id:** `fewer-vcpus`
- **What it counts:** Running or migrating VMs with more than one vCPU whose 95th-percentile CPU use over the window is less than the CPU line. The count is made over the running and migrating VMs only.
- **When it is not known:** Not known when the VMs could not be read, or when usage as a whole could not be used (Prometheus unreachable, no data, or less history than the report needs). The card then shows the reason and no number. When some running VMs have no figure, the count stands and a note says how many were left out; when none has a figure, it is not known.

### VMs that could have less memory

- **Id:** `less-memory`
- **What it counts:** Running or migrating VMs whose average guest memory in use over the window is less than the memory line. The count is made over the running and migrating VMs only.
- **When it is not known:** Not known when the VMs could not be read, or when usage as a whole could not be used. When some running VMs have no memory figure, the count stands and a note says how many were left out; when none has one, it is not known.

### VMs stopped past the threshold

- **Id:** `stopped-long`
- **What it counts:** Stopped VMs whose Ready condition went to False more than the stopped-days threshold before the inventory was taken.
- **When it is not known:** Not known when the VMs could not be read, or when no stopped VM has a usable time for when it stopped. When only some have no time, the count stands and a note says how many are left out.

### VMs never started

- **Id:** `never-started`
- **What it counts:** Stopped VMs whose Ready condition last changed within a minute of the VM being made, so that they have not run.
- **When it is not known:** Not known when the VMs could not be read. A stopped VM with no usable time is not counted here, and the stopped-long card says so.

### Running VMs with no CPU figure

- **Id:** `not-assessed`
- **What it counts:** Running or migrating VMs for which no CPU suggestion could be made, because a figure needed was not known.
- **When it is not known:** Not known when the VMs could not be read, or when usage as a whole could not be used; the card then shows the reason and no number.

## Next steps

- [Find a VirtLens report and read its cards and lists](reference-reports.md)
- [Read the right-sizing table in VirtLens](table-rightsize.md)
- [Run the VirtLens reports and read their cards](tutorial-reports.md)
- [Export the VirtLens inventory to an Excel workbook](tutorial-export-workbook.md)
