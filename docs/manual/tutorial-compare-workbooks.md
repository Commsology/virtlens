# Compare two VirtLens workbooks to see what changed

Choose two workbooks that VirtLens exported and read which VMs were added, removed or changed between them. Allow about 10 minutes. The example uses demo data.

![Compare two VirtLens workbooks to see what changed: a diagram of Workbook A, Workbook B, Compare page, Summary and lists, drawn inside Your computer, VirtLens.](images/tutorial-compare-workbooks.drawio.svg)

[Download the diagram](images/tutorial-compare-workbooks.drawio.svg) to open and edit it in draw.io.

Bold labels show what you use. Grey frames show the surrounding context.

1. Workbook A is the older export.
2. Workbook B is the newer export.
3. Compare page reads both.
4. Summary counts Added, Removed and Changed.

## Terms used in this page

- **Workbook**: one `.xlsx` file that VirtLens exported, with a sheet for each table.
- **UID**: the identifier that Kubernetes gives a VM when it is created. A rename keeps the UID, so VirtLens matches VMs by UID, not by name.
- **Changed VM**: a VM with the same UID in both workbooks and a different value in at least one column.

## Goal

At the end, you have the list of VMs that were added, removed and changed between an older and a newer workbook, and you know which columns VirtLens did not compare.

## Before you start

- Two workbooks from the same cluster, taken at different times. [Export the VirtLens inventory to an Excel workbook](tutorial-export-workbook.md) and [Schedule a VirtLens export to IBM Cloud Object Storage](tutorial-schedule-export.md) make them.
- A signed-in VirtLens.

The files are read in memory and are not saved.

## Step 1: Open Compare workbooks

In the side navigation, choose "Compare workbooks". The page has two pickers, "Older workbook" and "Newer workbook", each for one `.xlsx` file of 50 MB at most:

![The Compare workbooks page with two empty pickers and the button Compare](images/compare-workbooks-empty.png)

## Step 2: Choose the two files

In "Older workbook" choose "Choose file" and pick the earlier file. Do the same in "Newer workbook" with the later file. Each file's name appears under its picker. The older file goes first:

![The Compare workbooks page with last-week.xlsx chosen as the older workbook and this-week.xlsx as the newer one](images/compare-workbooks-chosen.png)

Choose "Compare".

## Step 3: Read the summary

The page shows four counts, then which file is which, with its cluster name and VM count. The example's newer file is a small hand-built workbook with no cluster name, so its line says "cluster not named"; a workbook that VirtLens exported carries the cluster's name. In the example, one VM was added, none removed, one changed and 49 left unchanged:

![The summary of a comparison: 1 added, 0 removed, 1 changed and 49 unchanged, with the file names, the cluster name of the older file and "cluster not named" for the newer one](images/compare-workbooks-summary.png)

The example has changes. When nothing changed between the two files, the summary shows Added 0, Removed 0 and Changed 0, and Unchanged equals the number of VMs. The lists "Added", "Removed" and "Changed" then have no rows.

Under the summary, a note can say that a workbook "may be incomplete". It comes from the Issues sheet of that workbook, which lists what VirtLens could not read when it exported. A VM or a table that the export could not read is missing from that file, so the comparison cannot tell a missing VM from a removed one.

## Step 4: Read what changed

After the summary, the lists "Added" and "Removed" name the VMs. The list "Changed" has a row for each VM. Choose the arrow at the left of a row to see each column that changed, with its older and newer value. A VM that was renamed keeps its UID, so it is a changed VM and not one removed and one added:

![The Changed list with one VM opened: the VM column changed from archive-01 to archive-01-renamed](images/compare-workbooks-changed.png)

At the end of the page, "What was not compared" lists the columns that only one workbook has, and the columns that change on every reading, such as CPU used. A difference in those says nothing about the VM.

## Step 5: Read a comparison where the data changed

This example compares a workbook of 50 VMs with a copy of it in which two VMs were removed, two were added, one was renamed and two were changed in several columns. One more VM differs only in two live readings, which VirtLens does not report as a difference. The summary reads Added 2, removed 2, changed 3 and unchanged 45:

| List | VM (namespace/name) | What the list shows |
|---|---|---|
| Added | `dev/new-vm-2`, `prod/new-vm-1` | VMs whose UID is only in the newer file |
| Removed | `data/etl-01`, `data/etl-02` | VMs whose UID is only in the older file |
| Changed | `data/import-01-renamed` | VM: `import-01` to `import-01-renamed` (same UID, so one change and not one removed and one added) |
| Changed | `data/warehouse-01` | Status: `Running` to `Stopped-by-test`; vCPUs: 104 to 9; Node: `node-5` to `node-moved-1` |
| Changed | `moved-ns/build-01` | Namespace: `dev` to `moved-ns`; vCPUs: 8 to 7; Memory (bytes): 34,359,738,368 to 17,179,869,184; Guest OS: `Red Hat Enterprise Linux 9.6` to `Test OS 1`; Hostname: `build-01` to `changed-host` |

A Changed row lists each column in the order of the workbook, and only the columns that differ. A VM is shown under its name and namespace in the newer file. The VM whose CPU used and Memory used readings differ is counted as unchanged, and those two columns are named under "What was not compared".

## Check that it worked

Added plus removed plus changed plus unchanged equals the number of VMs in the newer file plus the number removed. In the example, 1 + 0 + 1 + 49 is 51, which is the 51 VMs of the newer file plus 0 removed.

## If something else appears

- The page says a workbook may be incomplete: that file's Issues sheet lists what VirtLens could not read, so a VM may be missing from it. See [Why is a VirtLens table empty?](troubleshooting.md#why-is-a-virtlens-table-empty)
- The page refuses a file: it must be an `.xlsx` that VirtLens exported, at most 50 MB.
- Every VM is listed as added and removed: the two files are from different clusters, so the UIDs differ.

## Next steps

Clean up first. VirtLens changed nothing in the cluster, so there is nothing to remove there. If the header has a "Sign out" button, choose it when you finish. If you started VirtLens on your computer with `virtlens serve`, press Ctrl+C in its terminal to stop it. The two workbooks you picked are not saved by VirtLens; delete the files from your computer when you no longer need them.

Then continue:

- [Every column of the VMs table](table-vms.md), to see which columns the comparison reads
- [The diff command](command-diff.md), which compares two workbooks from the command line
