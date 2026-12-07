# Read the networks table in VirtLens: columns and sources

One row is a network a VM can attach to: a NetworkAttachmentDefinition (NAD), a UserDefinedNetwork (UDN) or a ClusterUserDefinedNetwork (CUDN).

![Read a VirtLens table page: rows, columns and sources: a diagram of Table page, One table per kind of object, Column: source and dash rule, API server, Same columns in CSV and workbook, drawn inside Your browser, VirtLens, OpenShift cluster.](images/reference-tables.drawio.svg)

[Download the diagram](images/reference-tables.drawio.svg) to open and edit it in draw.io.

Bold labels show what a table page describes. Grey frames show the surrounding context.

1. A table lists one kind of object.
2. Each column states where its value comes from.
3. The screen, the CSV file and the workbook use the same columns.

This page is made from VirtLens's own registries, so it always matches the version that you run.

## Terms used in this page

- **Row**: one line of the table. The first section of this page says what a row is.
- **Resource**: a kind of Kubernetes object, named by its plural name and API group, such as `network-attachment-definitions.k8s.cni.cncf.io`. VirtLens lists it with your own token.
- **Key**: the short name of a column, such as `status`. A filter and a search token use it.
- **Dash**: how an empty cell looks (`–`). It means that the value is not known, or that there is nothing to show. It is never 0.
- **not known**: VirtLens could not find out the value, for example because your rights do not allow it to read the object. The cell or the table says why.
- **None**: there is nothing to show, for example a VM that has no backup.

One row is a network a VM can attach to: a NetworkAttachmentDefinition (NAD), a UserDefinedNetwork (UDN) or a ClusterUserDefinedNetwork (CUDN). Use it to see each network's type, address pool, VLAN and how many VMs use it. A NAD that a UDN or CUDN made also has a row.

## Where the rows come from

- **Rows:** listed from `network-attachment-definitions.k8s.cni.cncf.io`, and from `userdefinednetworks.k8s.ovn.org` and `clusteruserdefinednetworks.k8s.ovn.org`, read with your own token. You need the right to list at least one of them.

## When the table is not known

A dash (`–`) is how an empty cell looks. It means one of two things: VirtLens could not find out the value (not known), or there is nothing to show (none). It is empty in a CSV file and a workbook, and it is never 0. Each column section says when its cell is a dash and which of the two it means. See [what a dash means](not-known.md). The whole table can also be not known, and then it shows one of these sentences:

- **The cluster does not serve it:** `network-attachment-definitions.k8s.cni.cncf.io`, `userdefinednetworks.k8s.ovn.org` and `clusteruserdefinednetworks.k8s.ovn.org` are not installed on this cluster (the cluster does not serve them), so there is nothing to list here.
- **Your rights do not allow listing it:** Not readable: your rights do not allow listing `network-attachment-definitions.k8s.cni.cncf.io`, `userdefinednetworks.k8s.ovn.org` and `clusteruserdefinednetworks.k8s.ovn.org`. The notice at the top of the page says which role would allow it.

With several clusters, a table read across them has a first column, **Cluster**: The cluster the row was read from: the name in the clusters file.

## Columns (part 1 of 5)

### Name

The name of the network object.

- **Key:** `name`
- **Where the value comes from:** `metadata.name` of the NetworkAttachmentDefinition, UserDefinedNetwork or ClusterUserDefinedNetwork.
- **When the cell is a dash:** Never. Every object has a name.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** searched as text, anywhere in the cell, ignoring case.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Name`.

### Kind

NAD is a network attachment definition, UDN a user-defined network in one namespace, CUDN a cluster user-defined network that can span namespaces.

- **Key:** `kind`
- **Where the value comes from:** Set by VirtLens from the kind of object the row is made from: NAD, UDN or CUDN.
- **When the cell is a dash:** Never. Every row is made from one of the three kinds.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Kind`.

### Namespaces

The namespace of a NAD or UDN. For a CUDN, the namespaces it has made a NAD in; not known when the NADs could not be read.

- **Key:** `namespaces`
- **Where the value comes from:** NAD and UDN: `metadata.namespace`. CUDN: the namespaces of the NADs whose first owner reference is this CUDN, sorted. It reads none when no such NAD exists. When the NADs are only partly readable, it says so after the list.
- **When the cell is a dash:** A CUDN row is empty when the NADs could not be read: the cluster has no NAD resource, or your user was refused it. A NAD or UDN row is never empty.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Namespaces`.

### Topology

layer2, layer3 or localnet for an OVN-Kubernetes network; bridge, macvlan or sriov for other NADs. Empty when a NAD's plugin is none of these.

- **Key:** `topology`
- **Where the value comes from:** NAD: read from `spec.config` (a JSON text). For the OVN-Kubernetes plugin it is the topology field in lower case. For the bridge, cnv-bridge and ovs plugins it is bridge. For macvlan and sriov it is that plugin name. UDN: `spec.topology` in lower case. CUDN: `spec.network.topology` in lower case. For a conflist the first plugin is read.
- **When the cell is a dash:** A dash when `spec.config` is not valid JSON, when the NAD uses a plugin that is none of OVN-Kubernetes, bridge, cnv-bridge, ovs, macvlan or sriov, when an OVN-Kubernetes NAD names no topology (it stands for the cluster default network), or when a UDN or CUDN names none.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Topology`.


## Columns (part 2 of 5)

### Role

primary networks replace the pod network; secondary ones are extra interfaces. "primary (cluster default)" is the platform's own OVN-Kubernetes network that carries the pod network: a NetworkPolicy polices it.

- **Key:** `role`
- **Where the value comes from:** NAD with the OVN-Kubernetes plugin: the role field of `spec.config` in lower case. When it is absent and the config names no topology, VirtLens shows primary (cluster default). When it is absent and a topology is named, it shows secondary. Every other NAD plugin is secondary. UDN and CUDN: the role field of the layer2, layer3 or localnet block, in lower case.
- **When the cell is a dash:** A dash when a NAD's `spec.config` is not valid JSON, or when a UDN or CUDN has no topology block or the block has no role.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Role`.

### Subnets

The address pool: the subnets of an OVN-Kubernetes network, or the range of a NAD's IPAM. None when the network gives out no addresses, so the guest uses its own or DHCP outside.

- **Key:** `subnets`
- **Where the value comes from:** NAD with the OVN-Kubernetes plugin: the subnets field of `spec.config`, split at commas. Other NADs: the ipam block of `spec.config` (range, subnet, ranges or addresses), else the ipam type, else none. UDN and CUDN: the subnets of the topology block. A subnet that has a host subnet size shows it as per node.
- **When the cell is a dash:** A dash when a NAD's `spec.config` is not valid JSON, or when a UDN or CUDN has no topology block. A network that gives out no addresses shows none, which is a known answer.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Subnets`.

### MTU

Empty when the network does not set one: it then uses the cluster's OVN MTU, or the plugin's default.

- **Key:** `mtu`
- **Where the value comes from:** NAD: the mtu field of `spec.config` (a number or a string of digits). UDN and CUDN: the mtu field of the topology block.
- **When the cell is a dash:** A dash when the network sets no MTU, or when a NAD's `spec.config` is not valid JSON. The network then uses the cluster MTU or the plugin default.
- **Type:** whole number.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `MTU`.


## Columns (part 3 of 5)

### Physical network

The physical network name of a localnet network, which an NNCP's bridge mapping connects to a bridge on each node.

- **Key:** `physicalNetwork`
- **Where the value comes from:** NAD: the physicalNetworkName field of `spec.config`. UDN and CUDN: the physicalNetworkName field of the topology block.
- **When the cell is a dash:** A dash when the network names none, which is the case for every network that is not localnet, or when a NAD's `spec.config` is not valid JSON.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Physical network`.

### Bridge

The bridge of a bridge NAD, or the parent interface of a macvlan one.

- **Key:** `bridge`
- **Where the value comes from:** NAD only: the bridge field of `spec.config`, else its master field.
- **When the cell is a dash:** A dash for every UDN and CUDN, and for a NAD that sets neither field or whose `spec.config` is not valid JSON.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Bridge`.

### VLAN

The VLAN ID, when the network sets one.

- **Key:** `vlan`
- **Where the value comes from:** NAD: the vlan field of `spec.config`, else its vlanID field (a number or a string of digits). UDN and CUDN: `vlan.access.id` of the topology block.
- **When the cell is a dash:** A dash when the network sets no VLAN, or when a NAD's `spec.config` is not valid JSON.
- **Type:** whole number.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `VLAN`.

### VMs

VMs with at least one interface on the network, counted once each. A primary network counts the VMs on the pod network of its namespace. Not known unless you may read the VMs of every namespace.

- **Key:** `vmCount`
- **Where the value comes from:** Counted by VirtLens: the VMs that have at least one interface on this network, each counted once. The interfaces come from the VM's template, or from the running VMI when the template lists none. A pod-network interface counts for the primary network of its namespace. A CUDN counts the VMs on its NADs. It is 0 when KubeVirt is not installed.
- **When the cell is a dash:** A dash when you may not read the VMs of every namespace, or when the VM list was refused. A CUDN row is also empty when the NADs could not be read.
- **Type:** whole number.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `VMs`.


## Columns (part 4 of 5)

### Status

Ready when every condition of a UDN or CUDN is true. A NAD has no status.

- **Key:** `status`
- **Where the value comes from:** UDN and CUDN: worked out from `status.conditions`. Ready when every condition is True, Not ready when one is False, Unknown otherwise.
- **When the cell is a dash:** A dash for every NAD, because a NAD has no status, and for a UDN or CUDN that has no conditions yet.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Status`.

### Conditions

The conditions of a UDN or CUDN, as type=status.

- **Key:** `conditions`
- **Where the value comes from:** UDN and CUDN: each entry of `status.conditions` as type=status, joined with commas.
- **When the cell is a dash:** A dash for every NAD, and for a UDN or CUDN that has no conditions yet.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Conditions`.

### Managed by

For a NAD, the UDN or CUDN that made it, or none when it was made by hand. Edit the UDN or CUDN, not its NADs.

- **Key:** `managedBy`
- **Where the value comes from:** NAD: the kind (UDN or CUDN) and name of the first owner reference of the NAD. It reads none when the NAD has no owner reference.
- **When the cell is a dash:** A dash for every UDN and CUDN row, because no other network makes them. A NAD row always has a value.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Managed by`.

### Plugin

The CNI plugin of the NAD's config; UDNs and CUDNs are built on the OVN-Kubernetes plugin.

- **Key:** `plugin`
- **Where the value comes from:** NAD: the type field of `spec.config` (for a conflist, of its first plugin). UDN and CUDN: always the OVN-Kubernetes plugin name, because they are built on it.
- **When the cell is a dash:** A dash when a NAD's `spec.config` is not valid JSON or has no type.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Plugin`.

### Reference

namespace/name of a NAD or UDN, or the name of a CUDN. What the Network attachment column of the Network interfaces table links to.

- **Key:** `ref`
- **Where the value comes from:** Built by VirtLens: namespace/name for a NAD or UDN, the name alone for a CUDN.
- **When the cell is a dash:** Never. Every object has a name.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** searched as text, anywhere in the cell, ignoring case.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Reference`.


## Columns (part 5 of 5)

### Created

When the network object was created.

- **Key:** `created`
- **Where the value comes from:** `metadata.creationTimestamp` of the network object.
- **When the cell is a dash:** A dash when the object carries no creationTimestamp.
- **Type:** date and time.
- **Filter:** none.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Created`.

### Console

Link to the network in the OpenShift web console. Empty when the console address could not be read.

- **Key:** `console`
- **Where the value comes from:** The web console address (Console `status.consoleURL`, an http or https address only) joined to the kind, namespace and name of the network.
- **When the cell is a dash:** When the console address cannot be read or is not an http or https address, or when the row stands for something that has no page in the console.
- **Type:** web address.
- **Filter:** none.
- **Sort:** no.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Console`.


## Next steps

- [Find a VirtLens table and read its columns and sources](reference-tables.md)
- [Filter a VirtLens table with key:value search tokens](search-tokens.md)
- [Save, import and share a view of a VirtLens table](saved-views.md)
- [Find why VirtLens shows Not known or a dash in a cell](troubleshoot-not-known.md)
- [Export the VirtLens inventory to an Excel workbook](tutorial-export-workbook.md)
