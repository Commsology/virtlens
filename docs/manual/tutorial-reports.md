# Run the VirtLens reports and read their cards

Open the Capacity headroom, Right-sizing and Showback reports and read what each card counts, including a card that is not known. Allow about 15 minutes.

![Run the VirtLens reports and read their cards: a diagram of You, Capacity headroom, Right-sizing, Showback, Prometheus, drawn inside Your browser, VirtLens, OpenShift cluster.](images/tutorial-reports.drawio.svg)

[Download the diagram](images/tutorial-reports.drawio.svg) to open and edit it in draw.io.

Bold labels show the reports you run. Grey frames show the surrounding context.

1. Capacity headroom.
2. Right-sizing needs 7 days of usage.
3. Showback counts what each namespace uses.

## Terms used in this page

- **Report**: a table that starts with a summary of cards. The cards are made from the rows of the table, so a number and the rows behind it agree.
- **Card**: one number of a report's summary, with a label.
- **A dash with "Not known"**: what VirtLens shows on a card it cannot fill. It names the reason. A dash is not zero.
- **Threshold**: a limit a report uses, for example the number of days a VM may stay stopped. The thresholds are VirtLens's own, not a standard, and flags of `virtlens serve` set them.

## Goal

At the end, you have read three reports and can tell a card with a number from a card that is not known.

## Before you start

- A signed-in VirtLens. [Sign in to VirtLens for the first time and look around](tutorial-first-sign-in.md) shows how.
- Any account that may list VMs and nodes. A report counts only what your account may read, and says so on the page.

## Step 1: Open the Reports section

In the side navigation, find the group Reports. It lists Right-sizing, Licence counts, Showback, Capacity headroom, Node drain readiness, Backup coverage and more. Each item is a report. Choose "Capacity headroom".

## Step 2: Read Capacity headroom

The page opens with a paragraph that says how the room is counted, then a card for each size of VM: how many more VMs of that size fit on the nodes, and how many fit if the largest node failed:

![The Capacity headroom report with eight cards: room for 70 small VMs, or 39 if the largest node failed; 34 medium VMs, or 19; 16 large VMs, or 9; and 70 custom VMs, or 39](images/reports-capacity.png)

After the cards, a heading "VirtLens's own thresholds" lists the sizes and the CPU ratio. They are VirtLens's own choices. The room is arithmetic on cores and memory only. It counts the allocatable cores and memory of each node, less the VMs already there. It does not check node selectors, affinity, passed-through devices or storage, so a VM may not land where the count says.

## Step 3: Read Right-sizing, and a card that is not known

Choose "Right-sizing". It compares what each VM has with what it used over the last 7 days. In the example, VirtLens did not read the usage, so a box says so. The header tag "Metrics: connected" says only that VirtLens reached Prometheus. Right-sizing needs 7 days of history, and the Dashboard of the same data says Prometheus held 3.2 days, so there was not enough to use. The note differs with the state of the cluster:

- **Under 7 days of history:** the note says how many days Prometheus holds and that Right-sizing needs 7.
- **Usage still being read:** the note says "Usage over the last 7 days is being read in the background; reload in a minute", and the usage cells show dashes. The report shows this note for a short time after VirtLens starts. Reload the page after a minute.

The usage cards show a dash with "Not known" and the reason. The two cards that need no usage show a number:

![The Right-sizing report with a note that usage was not read, three cards that are not known and two cards that show 0](images/reports-rightsize.png)

A card that shows 0 counted and found none. A card that shows a dash could not count. The table after the cards lists the thresholds and the flag that sets each one.

## Step 4: Read Showback

Choose "Showback". It counts the namespaces, VMs, vCPUs, memory and storage. The "Unit rates" fields are optional. You type a currency label and a rate per vCPU, per GiB of memory and per GiB of storage, and choose "Apply rates". VirtLens then adds an estimated monthly amount for each namespace. It is an estimate, not a bill. Your browser keeps the rates; VirtLens does not store them:

![The Showback report with cards for namespaces, VMs, vCPUs, memory and storage, and empty unit rate fields](images/reports-showback.png)

## Check that it worked

On each report, every card shows a number or a dash with a reason. No card shows an empty space. The report's table lists the rows behind the cards.

## If something else appears

- A card shows a dash: see [Why do I see Not known or a dash?](troubleshooting.md#why-do-i-see-not-known-or-a-dash)
- A usage card is not known: see [Why are the metric columns empty?](troubleshooting.md#why-are-the-metric-columns-empty)
- The Backup coverage report says no VM could be checked: see [Why does the Backups report say no VM could be checked?](troubleshooting.md#why-does-the-backups-report-say-no-vm-could-be-checked)

## Next steps

Clean up first. VirtLens changed nothing in the cluster, so there is nothing to remove there. If the header has a "Sign out" button, choose it when you finish. If you started VirtLens on your computer with `virtlens serve`, press Ctrl+C in its terminal to stop it.

Then continue:

- [Export the VirtLens inventory to an Excel workbook](tutorial-export-workbook.md)
- [Every report](reference-reports.md), with what each card counts and when it is not known
