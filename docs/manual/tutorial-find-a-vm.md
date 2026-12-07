# Find a virtual machine in VirtLens and read its details

Search the VMs table for a name, open a quick view of one VM, and open its full page. Allow about 10 minutes. The example uses the demo cluster.

![Find a VM in VirtLens: a diagram of You, VMs table, Quick view, API server, VM page, drawn inside Your browser, VirtLens, OpenShift cluster.](images/tutorial-find-a-vm.drawio.svg)

[Download the diagram](images/tutorial-find-a-vm.drawio.svg) to open and edit it in draw.io.

Bold labels show the VirtLens views you use in this tutorial. Grey frames show the surrounding context.

1. The VMs table lists the VMs your token may list.
2. The quick view shows one VM beside the table.
3. The VM page shows every block of one VM.

## Terms used in this page

- **VMs table**: the table of every VM that your account may list. It is the first item under Inventory.
- **Quick view**: a panel that opens at the right of the table and shows one VM's specs, disks and network interfaces.
- **A dash or the text "Not known"**: what VirtLens shows in a cell when it could not read a value. A dash is not zero.

## Goal

At the end, you have found one VM by name and read its status, size and disks.

## Before you start

- A signed-in VirtLens. [Sign in to VirtLens for the first time and look around](tutorial-first-sign-in.md) shows how. To follow this page on made-up data, run `./virtlens serve --demo` and open `http://localhost:8080`. [Start VirtLens and sign in to a cluster or the demo](getting-started.md#before-you-begin) shows how to get the program.
- Any account that may list VMs. The table shows only the VMs in the projects you may read.

## Step 1: Open the VMs table

In the side navigation, under Inventory, choose "VMs". The table lists the VMs, 25 to a page, with the filters Namespace, Status, Node and Guest agent over the search box:

![The VMs table of the demo cluster with its filters, a search box and the first VMs](images/find-vm-table.png)

## Step 2: Search by name

Click the search box over the table and type part of the name, for example `etl`. The `etl` VMs belong to the demo data. On a real cluster, type part of the name of one of your own VMs. The table keeps the rows whose name, namespace or other text holds those letters. The footer counts them: "1–3 of 3 items" for the demo:

![The VMs table after searching for etl, with three rows: etl-01, etl-02 and etl-03](images/find-vm-search.png)

The address in the browser now holds the search, for example `?q=etl`, so you can copy it to a colleague. On a real cluster the rows, the numbers and the status differ from the demo's `etl-03` in the next steps, which shows an unschedulable VM.

## Step 3: Open the quick view

Click the eye icon beside a name, or click the namespace in its row. The quick view opens at the right. For `etl-03` it shows the status `ErrorUnschedulable`, 32 vCPUs and 512 GiB of memory. A dash means the value is not known: VirtLens could not read it, or the object that holds it does not exist. A dash is not zero. `etl-03` is not running, so no node and no IP address exist for it, and those cells show a dash.

![The quick view of the VM etl-03 with its specs: namespace data, status ErrorUnschedulable, 32 vCPUs and 512 GiB](images/find-vm-quick-view.png)

Press Escape to close it.

## Step 4: Open the full page

Choose the name `etl-03` in the table, or "Open the full page of etl-03" in the quick view. The page has a block for each part of the VM. The Hardware block lists the vCPUs, the memory, the provisioned storage, the disks and the network interfaces:

![The Hardware block of the VM etl-03: 32 vCPUs, 512 GiB of memory, 30 GiB of provisioned storage, 1 disk and 1 network interface](images/find-vm-hardware.png)

The Findings block, which comes before the Hardware block, lists what the health checks say about this VM. [Read the health findings of your cluster in VirtLens](tutorial-health-findings.md) explains them.

## Check that it worked

The heading of the page is the VM's name, and the Hardware block shows its vCPUs and memory. The same VM appears in the VMs table, when you search for its name.

## If something else appears

- The table is empty or shorter than you expect: see [Why is a VirtLens table empty?](troubleshooting.md#why-is-a-virtlens-table-empty)
- Cells show a dash: see [Why do I see Not known or a dash?](troubleshooting.md#why-do-i-see-not-known-or-a-dash)
- The metric columns are empty: see [Why are the metric columns empty?](troubleshooting.md#why-are-the-metric-columns-empty)

## Next steps

Clean up first. VirtLens changed nothing in the cluster, so there is nothing to remove there. If the header has a "Sign out" button, choose it when you finish. If you started VirtLens on your computer with `virtlens serve`, press Ctrl+C in its terminal to stop it.

Then continue:

- [Read the health findings of your cluster in VirtLens](tutorial-health-findings.md)
- [Every column of the VMs table](table-vms.md)
