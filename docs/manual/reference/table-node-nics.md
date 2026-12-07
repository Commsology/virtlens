# Read the node interfaces table in VirtLens: every column

One row per network interface of a node, as the NMState operator reports it in the node's NodeNetworkState. This page describes all 15 columns.

![Read a VirtLens table page: rows, columns and sources: a diagram of Table page, One table per kind of object, Column: source and dash rule, API server, Same columns in CSV and workbook, drawn inside Your browser, VirtLens, OpenShift cluster.](images/reference-tables.drawio.svg)

[Download the diagram](images/reference-tables.drawio.svg) to open and edit it in draw.io.

Bold labels show what a table page describes. Grey frames show the surrounding context.

1. A table lists one kind of object.
2. Each column states where its value comes from.
3. The screen, the CSV file and the workbook use the same columns.

This page is made from VirtLens's own registries, so it always matches the version that you run.

## Terms used in this page

- **Row**: one line of the table. The first section of this page says what a row is.
- **Resource**: a kind of Kubernetes object, named by its plural name and API group, such as `nodenetworkstates.nmstate.io`. VirtLens lists it with your own token.
- **Key**: the short name of a column, such as `status`. A filter and a search token use it.
- **Dash**: how an empty cell looks (`–`). It means that the value is not known, or that there is nothing to show. It is never 0.
- **not known**: VirtLens could not find out the value, for example because your rights do not allow it to read the object. The cell or the table says why.
- **None**: there is nothing to show, for example a VM that has no backup.

One row per network interface of a node, as the NMState operator reports it in the node's NodeNetworkState. It shows the cards, bonds, bridges and VLANs of each node.

## Where the rows come from

- **Rows:** one per object listed from `nodenetworkstates.nmstate.io`, read with your own token. You need the right to list it.

## When the table is not known

A dash (`–`) is how an empty cell looks. It means one of two things: VirtLens could not find out the value (not known), or there is nothing to show (none). It is empty in a CSV file and a workbook, and it is never 0. Each column section says when its cell is a dash and which of the two it means. See [what a dash means](not-known.md). The whole table can also be not known, and then it shows one of these sentences:

- **The cluster does not serve it:** `nodenetworkstates.nmstate.io` is not installed on this cluster (the cluster does not serve it), so there is nothing to list here.
- **Your rights do not allow listing it:** Not readable: your rights do not allow listing `nodenetworkstates.nmstate.io`. The notice at the top of the page says which role would allow it.

With several clusters, a table read across them has a first column, **Cluster**: The cluster the row was read from: the name in the clusters file.

## Columns (part 1 of 3)

### Node

The node the interface is on. Opens it in the Nodes table.

- **Key:** `node`
- **Where the value comes from:** NodeNetworkState `metadata.name`, which is the node's name.
- **When the cell is a dash:** Never. Every NodeNetworkState has a name.
- **Type:** text that names an object of another table.
- **Opens:** the [Nodes](table-nodes.md) table, filtered to rows whose Node equals the cell.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Node`.

### Interface

The interface's name on the node. Empty for a node whose state lists no interfaces.

- **Key:** `name`
- **Where the value comes from:** NodeNetworkState `status.currentState.interfaces`\[\].name.
- **When the cell is a dash:** For the one row of a node whose state lists no interfaces (NMState could not read the node).
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Interface`.

### Type

As NMState names it: ethernet, bond, linux-bridge, ovs-bridge, ovs-interface, vlan, loopback and so on.

- **Key:** `type`
- **Where the value comes from:** NodeNetworkState `status.currentState.interfaces`\[\].type.
- **When the cell is a dash:** For the one row of a node whose state lists no interfaces, and when an interface gives no type.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Type`.

### State

up, down or ignore, as NMState reports it.

- **Key:** `state`
- **Where the value comes from:** NodeNetworkState `status.currentState.interfaces`\[\].state.
- **When the cell is a dash:** For the one row of a node whose state lists no interfaces, and when an interface gives no state.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `State`.

### MAC address

The address the interface has now. Empty for an interface with none, such as a VLAN or the loopback.

- **Key:** `mac`
- **Where the value comes from:** NodeNetworkState `status.currentState.interfaces`\[\].mac-address, in lower case.
- **When the cell is a dash:** When the interface has no MAC address (a VLAN or the loopback, for example), and for the one row of a node whose state lists no interfaces.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** searched as a MAC address, whatever separates the digits.
- **Export:** a CSV file and a workbook sheet hold it under the heading `MAC address`.


## Columns (part 2 of 3)

### MTU

The largest packet the interface sends, in bytes. Empty when NMState reports none.

- **Key:** `mtu`
- **Where the value comes from:** NodeNetworkState `status.currentState.interfaces`\[\].mtu.
- **When the cell is a dash:** When NMState reports no MTU for the interface, and for the one row of a node whose state lists no interfaces.
- **Type:** whole number.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `MTU (bytes)`.

### Speed

The link speed in megabits a second, for an interface with an ethernet block that reports one. Empty when NMState reports none, 0 or -1 (no link), and for interfaces with no ethernet block.

- **Key:** `speed`
- **Where the value comes from:** NodeNetworkState `status.currentState.interfaces`\[\].`ethernet.speed`.
- **When the cell is a dash:** When the interface has no ethernet block, when NMState reports 0 or -1 (no link), and for the one row of a node whose state lists no interfaces.
- **Type:** whole number.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Speed (Mbit/s)`.

### IPv4

The addresses the interface has, as address/prefix length. Link-local addresses are left out.

- **Key:** `ipv4`
- **Where the value comes from:** NodeNetworkState `status.currentState.interfaces`\[\].`ipv4.address`\[\], each as ip/prefix-length. Link-local addresses are left out.
- **When the cell is a dash:** When the interface has no address that is not link-local, and for the one row of a node whose state lists no interfaces.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** searched as an IP address, from the start of each address.
- **Export:** a CSV file and a workbook sheet hold it under the heading `IPv4`.

### IPv6

The addresses the interface has, as address/prefix length. Link-local (fe80::) addresses are left out.

- **Key:** `ipv6`
- **Where the value comes from:** NodeNetworkState `status.currentState.interfaces`\[\].`ipv6.address`\[\], each as ip/prefix-length. Link-local addresses are left out.
- **When the cell is a dash:** When the interface has no address that is not link-local, and for the one row of a node whose state lists no interfaces.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** searched as an IP address, from the start of each address.
- **Export:** a CSV file and a workbook sheet hold it under the heading `IPv6`.

### Member of

The bond or bridge that has this interface as a port.

- **Key:** `controller`
- **Where the value comes from:** NodeNetworkState `status.currentState.interfaces`\[\].controller.
- **When the cell is a dash:** When the interface is not a port of a bond or bridge, and for the one row of a node whose state lists no interfaces.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Member of`.


## Columns (part 3 of 3)

### Bond mode

For a bond: 802.3ad (LACP), active-backup, balance-xor and so on.

- **Key:** `bondMode`
- **Where the value comes from:** NodeNetworkState `status.currentState.interfaces`\[\].`link-aggregation.mode`.
- **When the cell is a dash:** When the interface is not a bond, and for the one row of a node whose state lists no interfaces.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Bond mode`.

### Ports

For a bond or a bridge: the interfaces that are its ports, in the order NMState lists them.

- **Key:** `ports`
- **Where the value comes from:** For a bond, `link-aggregation.port`; otherwise, for a bridge, the names in `bridge.port`\[\].name. Both are under `status.currentState.interfaces`\[\] of the NodeNetworkState, in the order NMState lists them.
- **When the cell is a dash:** When the interface is neither a bond nor a bridge with ports, and for the one row of a node whose state lists no interfaces.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Ports`.

### VLAN ID

For a VLAN interface: its VLAN number.

- **Key:** `vlanId`
- **Where the value comes from:** NodeNetworkState `status.currentState.interfaces`\[\].`vlan.id`.
- **When the cell is a dash:** When the interface is not a VLAN, and for the one row of a node whose state lists no interfaces.
- **Type:** whole number.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `VLAN ID`.

### VLAN on

For a VLAN interface: the interface it is made on.

- **Key:** `baseInterface`
- **Where the value comes from:** NodeNetworkState `status.currentState.interfaces`\[\].`vlan.base-iface`.
- **When the cell is a dash:** When the interface is not a VLAN, and for the one row of a node whose state lists no interfaces.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `VLAN on`.

### State read

When NMState last read this node's state. A time long ago means the interface list may be out of date.

- **Key:** `updated`
- **Where the value comes from:** NodeNetworkState `status.lastSuccessfulUpdateTime`. Every row of a node has the same value.
- **When the cell is a dash:** When NMState has recorded no successful update for the node.
- **Type:** date and time.
- **Filter:** none.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `State read`.


## Next steps

- [Find a VirtLens table and read its columns and sources](reference-tables.md)
- [Filter a VirtLens table with key:value search tokens](search-tokens.md)
- [Save, import and share a view of a VirtLens table](saved-views.md)
- [Find why VirtLens shows Not known or a dash in a cell](troubleshoot-not-known.md)
- [Export the VirtLens inventory to an Excel workbook](tutorial-export-workbook.md)
