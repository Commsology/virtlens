# Read the network interfaces table in VirtLens: every column

One row per network interface of a VM. It shows how each interface is set up, the addresses the running VM reports on it, and its traffic.

![Read a VirtLens table page: rows, columns and sources: a diagram of Table page, One table per kind of object, Column: source and dash rule, API server, Same columns in CSV and workbook, drawn inside Your browser, VirtLens, OpenShift cluster.](images/reference-tables.drawio.svg)

[Download the diagram](images/reference-tables.drawio.svg) to open and edit it in draw.io.

Bold labels show what a table page describes. Grey frames show the surrounding context.

1. A table lists one kind of object.
2. Each column states where its value comes from.
3. The screen, the CSV file and the workbook use the same columns.

This page is made from VirtLens's own registries, so it always matches the version that you run.

## Terms used in this page

- **Row**: one line of the table. The first section of this page says what a row is.
- **Resource**: a kind of Kubernetes object, named by its plural name and API group, such as `virtualmachines.kubevirt.io`. VirtLens lists it with your own token.
- **Key**: the short name of a column, such as `status`. A filter and a search token use it.
- **Dash**: how an empty cell looks (`–`). It means that the value is not known, or that there is nothing to show. It is never 0.
- **not known**: VirtLens could not find out the value, for example because your rights do not allow it to read the object. The cell or the table says why.
- **None**: there is nothing to show, for example a VM that has no backup.
- **RVTools layout**: a workbook layout that tools built for RVTools can read. It is an export option, and the page names the RVTools sheet and heading of each value.

## Where the rows come from

- **Rows:** one per object listed from `virtualmachines.kubevirt.io`, read with your own token. You need the right to list it.
- **RVTools layout:** the rows are written to the RVTools sheet `vNetwork`.

## When the table is not known

A dash (`–`) is how an empty cell looks. It means one of two things: VirtLens could not find out the value (not known), or there is nothing to show (none). It is empty in a CSV file and a workbook, and it is never 0. Each column section says when its cell is a dash and which of the two it means. See [what a dash means](not-known.md). The whole table can also be not known, and then it shows one of these sentences:

- **The cluster does not serve it:** `virtualmachines.kubevirt.io` is not installed on this cluster (the cluster does not serve it), so there is nothing to list here.
- **Your rights do not allow listing it:** Not readable: your rights do not allow listing `virtualmachines.kubevirt.io`. The notice at the top of the page says which role would allow it.

With several clusters, a table read across them has a first column, **Cluster**: The cluster the row was read from: the name in the clusters file.

## Columns (part 1 of 4)

### VM

The VM the interface belongs to. Opens the VM's page.

- **Key:** `vm`
- **Where the value comes from:** VirtualMachine `metadata.name`.
- **When the cell is a dash:** Never. Every VM has a name.
- **Type:** text that names an object of another table.
- **Opens:** the [Virtual machines](table-vms.md) table, filtered to rows whose VM equals the cell.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `VM`. The RVTools layout writes it as `VM`.

### Namespace

The VM's namespace.

- **Key:** `namespace`
- **Where the value comes from:** VirtualMachine `metadata.namespace`.
- **When the cell is a dash:** Never. Every VM is in a namespace.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Namespace`.

### Interface

The interface's name in the VM's spec. A VM that lists none has one, named default, on the pod network.

- **Key:** `name`
- **Where the value comes from:** The interface names in the VirtualMachine's `spec.template.spec.domain.devices.interfaces`; if the VM lists none, those of the running VirtualMachineInstance; if the VM lists networks but no interfaces, one interface per network; if neither lists any, one interface named default when the VM has the default pod interface.
- **When the cell is a dash:** Never. Every row is made for a named interface.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Interface`. The RVTools layout writes it as `NIC label`.

### Model

The virtual device model, such as virtio or e1000e. Empty when the VM leaves it to the default.

- **Key:** `model`
- **Where the value comes from:** The model of that interface entry (the VirtualMachine's, or the instance's when the VM lists no interfaces).
- **When the cell is a dash:** When the interface sets no model, so KubeVirt uses its default.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Model`. The RVTools layout writes it as `Adapter`.

### Binding

How the interface connects the guest to the network: masquerade, bridge, sriov, macvtap, passt, slirp, or the name of a binding plugin such as l2bridge. The VM's own setting, else the running instance's. Empty when neither names one.

- **Key:** `binding`
- **Where the value comes from:** The VirtualMachine's interface entry first: `binding.name`, else the first of masquerade, bridge, sriov, macvtap, passt and slirp that is present. If the VM names none, the same fields of the VirtualMachineInstance's `spec.domain.devices.interfaces` entry of that name. The VM's setting wins when both exist.
- **When the cell is a dash:** When neither the VM nor the instance names a binding.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Binding`.


## Columns (part 2 of 4)

### Network

Pod network, a primary user-defined network (UDN or CUDN) that replaces it, or a secondary network. A pod network shows as a primary user-defined network only when its namespace's network attachment definitions or UDNs could be read.

- **Key:** `network`
- **Where the value comes from:** A rule over the interface's entry in `spec.template.spec.networks` (the instance's when the VM lists none). A pod entry is Pod network, or Primary UDN, Primary CUDN or Primary network when the namespace has a primary user-defined network. A multus entry is Secondary network.
- **When the cell is a dash:** When the entry is neither pod nor multus, and when the interface is on the pod network and the network attachment definitions were refused.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Network`. The RVTools layout writes it as `Network`.

### Network attachment

The network attachment definition the interface uses, as namespace/name. Empty on the plain pod network. Opens it in the Networks table.

- **Key:** `nad`
- **Where the value comes from:** For a multus network, networks\[\].`multus.networkName` as namespace/name (the VM's own namespace when the name has none). For a primary user-defined network, the network attachment definition that makes it.
- **When the cell is a dash:** On the plain pod network, and when the network is not known.
- **Type:** text that names an object of another table.
- **Opens:** the [Networks](table-networks.md) table, filtered to rows whose Reference equals the cell.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Network attachment`.

### MAC address

The address the VM sets, else the one the running instance reports.

- **Key:** `mac`
- **Where the value comes from:** The interface entry's macAddress in the VirtualMachine; if that is empty, `status.interfaces`\[\].mac of the VirtualMachineInstance for the interface of the same name. The VM wins when both exist.
- **When the cell is a dash:** When the VM sets no address and the VM is not running or the instance reports none.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** searched as a MAC address, whatever separates the digits.
- **Export:** a CSV file and a workbook sheet hold it under the heading `MAC address`. The RVTools layout writes it as `Mac Address`.

### IPv4

Addresses the running VM reports on this interface, link-local ones left out. Needs a running VM.

- **Key:** `ipv4`
- **Where the value comes from:** The VirtualMachineInstance's `status.interfaces`\[\] entry of the same name: ipAddress and ipAddresses, the IPv4 ones, each once, in the order reported. Link-local addresses and the loopback interface are left out.
- **When the cell is a dash:** When the VM is not running, or the instance reports no IPv4 address that is not link-local for the interface.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** searched as an IP address, from the start of each address.
- **Export:** a CSV file and a workbook sheet hold it under the heading `IPv4`. The RVTools layout writes it as `IPv4 Address`.


## Columns (part 3 of 4)

### IPv6

Routable IPv6 addresses the running VM reports on this interface. Link-local (fe80::) addresses are left out. Needs a running VM.

- **Key:** `ipv6`
- **Where the value comes from:** The VirtualMachineInstance's `status.interfaces`\[\] entry of the same name: ipAddress and ipAddresses, the IPv6 ones, each once, in the order reported. Link-local addresses and the loopback interface are left out.
- **When the cell is a dash:** When the VM is not running, or the instance reports no IPv6 address that is not link-local for the interface.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** searched as an IP address, from the start of each address.
- **Export:** a CSV file and a workbook sheet hold it under the heading `IPv6`. The RVTools layout writes it as `IPv6 Address`.

### Primary

Yes for the interface on the VM's main network: the multus network marked default, else the pod network, else the first interface. The VMs table's Primary IP comes from it.

- **Key:** `primary`
- **Where the value comes from:** A rule: the interface on the VM's main network, which is the multus network marked default, else the pod network, else the first interface. When the VM runs and that interface has no routable address, the first interface that has one.
- **When the cell is a dash:** Never. Every interface is marked Yes or No.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Primary`.

### Link state

up or down, as the running instance reports it.

- **Key:** `linkState`
- **Where the value comes from:** VirtualMachineInstance `status.interfaces`\[\].linkState for the interface of the same name.
- **When the cell is a dash:** When the VM is not running, or the instance reports no link state.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Link state`.

### Guest interface

The interface's name inside the guest. Needs the guest agent.

- **Key:** `interfaceName`
- **Where the value comes from:** VirtualMachineInstance `status.interfaces`\[\].interfaceName for the interface of the same name.
- **When the cell is a dash:** When the VM is not running, or the instance reports none (the guest agent has not reported it).
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Guest interface`.

### Info source

Where the running instance's facts about the interface came from: domain, guest-agent, multus-status.

- **Key:** `infoSource`
- **Where the value comes from:** VirtualMachineInstance `status.interfaces`\[\].infoSource for the interface of the same name.
- **When the cell is a dash:** When the VM is not running, or the instance reports none.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Info source`.


## Columns (part 4 of 4)

### Queues

The number of queues the running interface has.

- **Key:** `queueCount`
- **Where the value comes from:** VirtualMachineInstance `status.interfaces`\[\].queueCount for the interface of the same name.
- **When the cell is a dash:** When the VM is not running, or the instance reports none.
- **Type:** whole number.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Queues`.

### Received (per second)

Bytes this interface received each second over the last five minutes. Empty when the VM is not running or Prometheus has no figure under this interface's name.

- **Key:** `rx`
- **Where the value comes from:** Prometheus, query template m4-net-rx: the rate over five minutes of `kubevirt_vmi_network_receive_bytes_total` for the VM's namespace, name and interface name.
- **When the cell is a dash:** When the VM is not running, when metrics were not read, or when Prometheus has no series under this interface's name.
- **Type:** size in bytes. The screen shows it in KiB, MiB or GiB; a CSV file and a workbook hold the number of bytes.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Received (per second) (bytes)`.

### Sent (per second)

Bytes this interface sent each second over the last five minutes. Empty when the VM is not running or Prometheus has no figure under this interface's name.

- **Key:** `tx`
- **Where the value comes from:** Prometheus, query template m5-net-tx: the rate over five minutes of `kubevirt_vmi_network_transmit_bytes_total` for the VM's namespace, name and interface name.
- **When the cell is a dash:** When the VM is not running, when metrics were not read, or when Prometheus has no series under this interface's name.
- **Type:** size in bytes. The screen shows it in KiB, MiB or GiB; a CSV file and a workbook hold the number of bytes.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Sent (per second) (bytes)`.

### Node

The node the VM runs on. Empty when the VM is not running.

- **Key:** `node`
- **Where the value comes from:** VirtualMachineInstance `status.nodeName`.
- **When the cell is a dash:** When the VM is not running.
- **Type:** text that names an object of another table.
- **Opens:** the [Nodes](table-nodes.md) table, filtered to rows whose Node equals the cell.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Node`.


## Next steps

- [Find a VirtLens table and read its columns and sources](reference-tables.md)
- [Filter a VirtLens table with key:value search tokens](search-tokens.md)
- [Save, import and share a view of a VirtLens table](saved-views.md)
- [Find why VirtLens shows Not known or a dash in a cell](troubleshoot-not-known.md)
- [Export the VirtLens inventory to an Excel workbook](tutorial-export-workbook.md)
