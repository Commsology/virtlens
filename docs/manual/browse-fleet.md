# Browse every VM by namespace or node in VirtLens Fleet

The Fleet page lists every VM you may read as a tree, grouped by namespace or by node, and shows the page of the VM you choose beside the tree.

![Browse every VM by namespace or node in Fleet: a diagram of Fleet, Namespace groups, Node groups, VMs, drawn inside VirtLens, OpenShift cluster.](images/browse-fleet.drawio.svg)

[Download the diagram](images/browse-fleet.drawio.svg) to open and edit it in draw.io.

Bold labels show the two trees. Grey frames show the surrounding context.

1. Fleet is the page, with a switch for how to group the tree.
2. Group by namespace: each VM sits under its namespace.
3. Group by node: each VM sits under the node that runs it, or under Not running.
4. Each group opens to its VMs.

## Terms used in this page

- **Group**: one namespace or one node in the tree. A group holds the VMs that belong to it.
- **Not running**: the group for VMs that have no node, because no instance of them is running. It appears only when the tree is grouped by node.

## What the page shows

Fleet is under "Overview" in the side navigation. The tree is on the left. The page of the chosen VM is on the right. That page is the same one that opens from the VMs table, with the VM's configuration, disks, network interfaces, findings and activity. Until you choose a VM, the right side says "Choose a VM in the tree."

VirtLens reads the VMs table with your own token, 500 rows at a time, until it has them all. A namespace you may not read has no group, and no VM of it appears.

## Group the tree

A switch at the top of the tree has two choices:

- **Namespace** puts each VM under its namespace.
- **Node** puts each VM under the node that runs it. A VM with no running instance goes under "Not running", which is always the last group.

Groups and the VMs in them are in alphabetical order. A group closed at first opens when you choose its name or its arrow. VirtLens remembers your choice of grouping in this browser.

## Find a VM

Type in "Search VMs". The tree then keeps only the VMs whose name or namespace contains the text, without regard to capital letters, and opens every group that still has a VM. The search does not read key:value tokens. To filter by status, label or another column, use a table. [Filter a VirtLens table with key:value search tokens](search-tokens.md) explains how.

A group draws 100 VMs at a time. When a group holds more, its last row says "Show 100 more" and the number left. Choosing that row draws the next 100. The VM you chose is always drawn, even when it is past the first 100.

## Resize the tree

The divider between the tree and the VM page can be moved by dragging it. With the divider focused, the left and right arrow keys move it 16 pixels at a time. The tree is between 200 and 640 pixels wide. VirtLens remembers the width and the last VM you chose in this browser. Nothing is stored on the server.

## Next steps

- [Find a VM in VirtLens by name, address or status](tutorial-find-a-vm.md)
- [Understand a dash or "Not known" in a VirtLens table](not-known.md)
