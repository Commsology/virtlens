# Read the passed-through devices table in VirtLens

One row per GPU, host device, USB client passthrough and SR-IOV interface that a VM is given from the hardware of its node. This page describes all 8 columns.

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

One row per GPU, host device, USB client passthrough and SR-IOV interface that a VM is given from the hardware of its node. It shows whether KubeVirt permits each device.

## Where the rows come from

- **Rows:** one per object listed from `virtualmachines.kubevirt.io`, read with your own token. You need the right to list it.
- **Better with:** `kubevirts.kubevirt.io`. Without the right to list it, the table is partly shown: whether a GPU or host device is permitted is not known.
- **Better with:** `network-attachment-definitions.k8s.cni.cncf.io`. Without the right to list it, the table is partly shown: the resource of an SR-IOV interface is not known.
- **RVTools layout:** the rows are written to the RVTools sheet `vUSB`.

## When the table is not known

A dash (`–`) is how an empty cell looks. It means one of two things: VirtLens could not find out the value (not known), or there is nothing to show (none). It is empty in a CSV file and a workbook, and it is never 0. Each column section says when its cell is a dash and which of the two it means. See [what a dash means](not-known.md). The whole table can also be not known, and then it shows one of these sentences:

- **The cluster does not serve it:** `virtualmachines.kubevirt.io` is not installed on this cluster (the cluster does not serve it), so there is nothing to list here.
- **Your rights do not allow listing it:** Not readable: your rights do not allow listing `virtualmachines.kubevirt.io`. The notice at the top of the page says which role would allow it.

With several clusters, a table read across them has a first column, **Cluster**: The cluster the row was read from: the name in the clusters file.

### When your rights do not allow listing `kubevirts.kubevirt.io`

Partly shown: your rights do not allow listing `kubevirts.kubevirt.io`, so whether a GPU or host device is permitted is not known. The notice at the top of the page says which role would allow it.

### When your rights do not allow listing `network-attachment-definitions.k8s.cni.cncf.io`

Partly shown: your rights do not allow listing `network-attachment-definitions.k8s.cni.cncf.io`, so the resource of an SR-IOV interface is not known. The notice at the top of the page says which role would allow it.

## Columns (part 1 of 2)

### VM

The VM the device is given to. Opens the VM's page.

- **Key:** `vm`
- **Where the value comes from:** VirtualMachine `metadata.name`.
- **When the cell is a dash:** Never. Every VM has a name.
- **Type:** text that names an object of another table.
- **Opens:** the [Virtual machines](table-vms.md) table, filtered to rows whose VM equals the cell.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `VM`.

### Namespace

The namespace the VM is in.

- **Key:** `namespace`
- **Where the value comes from:** VirtualMachine `metadata.namespace`.
- **When the cell is a dash:** Never. Every VM is in a namespace.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Namespace`.

### Kind

GPU, host device, USB client passthrough (a USB device of the person looking at the VM's console) or SR-IOV (a network interface that is a function of a physical card).

- **Key:** `kind`
- **Where the value comes from:** Set by the rule that makes the row: an entry in `domain.devices.gpus` is a GPU; one in hostDevices is a Host device; a clientPassthrough entry is USB client passthrough; an interface with sriov is SR-IOV. The VM's template is read first, else the running instance.
- **When the cell is a dash:** Never. Every row is made for one of the four kinds.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Kind`.

### Name

The device's name in the VM's spec, or the interface's for SR-IOV.

- **Key:** `name`
- **Where the value comes from:** The name of the entry in `domain.devices.gpus` or hostDevices; for SR-IOV the name of the interface; for USB client passthrough the fixed text clientPassthrough.
- **When the cell is a dash:** When the entry has no name.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Name`.

### Resource

The resource name the device is asked for by. For SR-IOV, the one the network attachment definition names. Empty for USB client passthrough, and for SR-IOV when the attachment definition cannot be read or names none.

- **Key:** `resource`
- **Where the value comes from:** For a GPU or host device, its deviceName. For SR-IOV, the annotation `k8s.v1.cni.cncf.io/resourceName` of the NetworkAttachmentDefinition the interface names. USB client passthrough has none.
- **When the cell is a dash:** For USB client passthrough; when a GPU or host device names no deviceName; and for SR-IOV when the attachment definition cannot be read, is not a multus network, or has no such annotation.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Resource`.


## Columns (part 2 of 2)

### Network attachment

For SR-IOV: the network attachment definition the interface uses, as namespace/name. Opens it in the Networks table.

- **Key:** `network`
- **Where the value comes from:** For SR-IOV, the multus networkName of the interface's network, written as namespace/name.
- **When the cell is a dash:** For a GPU, host device or USB client passthrough row, and for an SR-IOV interface whose network is not a multus network.
- **Type:** text that names an object of another table.
- **Opens:** the [Networks](table-networks.md) table, filtered to rows whose Reference equals the cell.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Network attachment`.

### Node

The node the VM runs on, which is the node whose device it has. Empty when the VM is not running.

- **Key:** `node`
- **Where the value comes from:** VirtualMachineInstance `status.nodeName`.
- **When the cell is a dash:** When the VM has no running instance, or the instance has no node name yet. A stopped VM has no node.
- **Type:** text that names an object of another table.
- **Opens:** the [Nodes](table-nodes.md) table, filtered to rows whose Node equals the cell.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Node`.

### Permitted

For a GPU or host device: whether its resource name is in the KubeVirt object's permittedHostDevices. No means KubeVirt will not start a VM that asks for it. Not required for USB client passthrough and SR-IOV, which are not listed there. Empty when the KubeVirt object cannot be read.

- **Key:** `permitted`
- **Where the value comes from:** For a GPU or host device, whether its deviceName is a resourceName in KubeVirt `spec.configuration.permittedHostDevices` (pciHostDevices, mediatedDevices or usb): Yes or No. USB client passthrough and SR-IOV show Not required.
- **When the cell is a dash:** When no KubeVirt object was read, or a GPU or host device names no deviceName.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Permitted`.


## Next steps

- [Find a VirtLens table and read its columns and sources](reference-tables.md)
- [Filter a VirtLens table with key:value search tokens](search-tokens.md)
- [Save, import and share a view of a VirtLens table](saved-views.md)
- [Find why VirtLens shows Not known or a dash in a cell](troubleshoot-not-known.md)
- [Export the VirtLens inventory to an Excel workbook](tutorial-export-workbook.md)
