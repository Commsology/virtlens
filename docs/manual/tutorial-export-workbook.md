# Export the VirtLens inventory to an Excel workbook

Save every table of your cluster as one .xlsx workbook from the Export menu. Allow about 5 minutes. The workbook holds only what your account may read.

![Export the VirtLens inventory to an Excel workbook: a diagram of Export menu, API server, Workbook builder, Workbook file, drawn inside Your computer, VirtLens, OpenShift cluster.](images/tutorial-export-workbook.drawio.svg)

[Download the diagram](images/tutorial-export-workbook.drawio.svg) to open and edit it in draw.io.

Bold labels show what you use. Grey frames show the surrounding context.

1. Export menu in the header.
2. Workbook builder writes one sheet for each table.
3. Workbook file saved by the browser.

## Terms used in this page

- **Workbook**: one `.xlsx` file with a sheet for each table. The `native` layout uses VirtLens's own sheets.
- **Issues sheet**: a sheet that lists what VirtLens could not read, so a missing row is not mistaken for a missing VM.

## Goal

At the end, you have a workbook of the inventory on your computer, and you know what its file name tells you.

## Before you start

- A signed-in VirtLens. [Sign in to VirtLens for the first time and look around](tutorial-first-sign-in.md) shows how. To try it on made-up data, run `./virtlens serve --demo`. [Start VirtLens and sign in to a cluster or the demo](getting-started.md#before-you-begin) shows how to get the program.
- A program that opens `.xlsx` files, for example Excel or LibreOffice.

## Step 1: Open the Export menu

Choose the download icon in the header, at the right of "Data from". The menu has four items: "Workbook (all tables)", "Workbook (RVTools layout)", "This table as CSV" and "Report…" (HTML, JSON, Ansible or PDF):

![The Export menu open over the VMs table, with the items Workbook (all tables), This table as CSV and Report](images/export-menu.png)

## Step 2: Save the workbook

Choose "Workbook (all tables)". The browser saves one file. Its name holds the cluster's name, or its id when the cluster has no name set, and the date and minute of the export in UTC. The file name has the form `virtlens-<cluster>-<yyyymmdd>-<hhmm>.xlsx`. When the cluster has no name set, the file holds the cluster's id in place of a name. The date and minute mean a later export never replaces an earlier one that you saved.

Choose "Workbook (RVTools layout)" instead when a tool built for RVTools files is to read the workbook. It uses the sheet and column names of RVTools. In the console plugin, the same file is "Workbook (RVTools layout)" in the Export menu.

## Step 3: Open the workbook

Open the file. The sheets, in order, are Summary, Cluster, one for each table of the inventory, and Issues. A value that VirtLens could not read is an empty cell, never 0.

### Another way: from a computer, with no browser

`virtlens export` writes the same workbook from a kubeconfig, which suits a script:

```
virtlens export --kubeconfig <kubeconfig> -o report.xlsx
```

Add `--layout rvtools` for the layout that tools built for RVTools read. It is the same file as the "Workbook (RVTools layout)" menu item.

## Check that it worked

The file opens, and the sheet "Virtual machines" lists the same number of VMs as the footer of the VMs table says.

## If something else appears

- The Issues sheet lists tables that could not be read: see [Why is a VirtLens table empty?](troubleshooting.md#why-is-a-virtlens-table-empty)
- Cells are empty where you expect a value: see [Why do I see Not known or a dash?](troubleshooting.md#why-do-i-see-not-known-or-a-dash)

## Next steps

Clean up first. VirtLens changed nothing in the cluster, so there is nothing to remove there. If the header has a "Sign out" button, choose it when you finish. If you started VirtLens on your computer with `virtlens serve`, press Ctrl+C in its terminal to stop it. Delete the downloaded workbook when you no longer need it.

Then continue:

- [Schedule a VirtLens export to IBM Cloud Object Storage](tutorial-schedule-export.md)
- [Compare two VirtLens workbooks to see what changed](tutorial-compare-workbooks.md)
- [The export command](command-export.md), with every flag
