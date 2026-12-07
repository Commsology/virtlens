# Read the network policy coverage table in VirtLens

One row per network interface of a VM, with the network policies VirtLens can see that select it. It shows which interfaces a policy covers.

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

One row per network interface of a VM, with the network policies VirtLens can see that select it. It shows which interfaces a policy covers. It does not say what a policy's rules allow.

This is the table of the [Network policy coverage report](report-net-policies.md). The report summarises this table in numbers.

## Where the rows come from

- **Rows:** one per object listed from `virtualmachines.kubevirt.io`, read with your own token. You need the right to list it.
- **Better with:** `networkpolicies.networking.k8s.io`. Without the right to list it, the table is partly shown: which NetworkPolicies select a VM is not known.
- **Better with:** `multi-networkpolicies.k8s.cni.cncf.io`. Without the right to list it, the table is partly shown: which MultiNetworkPolicies select a VM is not known.
- **Better with:** `network-attachment-definitions.k8s.cni.cncf.io`. Without the right to list it, the table is partly shown: the network of an interface is not known.

## When the table is not known

A dash (`–`) is how an empty cell looks. It means one of two things: VirtLens could not find out the value (not known), or there is nothing to show (none). It is empty in a CSV file and a workbook, and it is never 0. Each column section says when its cell is a dash and which of the two it means. See [what a dash means](not-known.md). The whole table can also be not known, and then it shows one of these sentences:

- **The cluster does not serve it:** `virtualmachines.kubevirt.io` is not installed on this cluster (the cluster does not serve it), so there is nothing to list here.
- **Your rights do not allow listing it:** Not readable: your rights do not allow listing `virtualmachines.kubevirt.io`. The notice at the top of the page says which role would allow it.

With several clusters, a table read across them has a first column, **Cluster**: The cluster the row was read from: the name in the clusters file.

### When your rights do not allow listing `networkpolicies.networking.k8s.io`

Partly shown: your rights do not allow listing `networkpolicies.networking.k8s.io`, so which NetworkPolicies select a VM is not known. The notice at the top of the page says which role would allow it. VirtLens reads NetworkPolicy and MultiNetworkPolicy objects and whether MultiNetworkPolicy is switched on. It does not read AdminNetworkPolicy, BaselineAdminNetworkPolicy, EgressFirewall, firewalls or security groups outside the cluster, so an interface shown as having no policy VirtLens can see may still be restricted by one of them. Your rights do not allow listing NetworkPolicy objects, so they are not known. The cluster network configuration has no object to read, so MultiNetworkPolicy is taken to be on because the cluster serves it (inferred).

### When your rights do not allow listing `multi-networkpolicies.k8s.cni.cncf.io`

Partly shown: your rights do not allow listing `multi-networkpolicies.k8s.cni.cncf.io`, so which MultiNetworkPolicies select a VM is not known. The notice at the top of the page says which role would allow it. VirtLens reads NetworkPolicy and MultiNetworkPolicy objects and whether MultiNetworkPolicy is switched on. It does not read AdminNetworkPolicy, BaselineAdminNetworkPolicy, EgressFirewall, firewalls or security groups outside the cluster, so an interface shown as having no policy VirtLens can see may still be restricted by one of them. The cluster network configuration has no object to read, so MultiNetworkPolicy is taken to be on because the cluster serves it (inferred). Your rights do not allow listing MultiNetworkPolicy objects, so they are not known.

### When your rights do not allow listing `network-attachment-definitions.k8s.cni.cncf.io`

Partly shown: your rights do not allow listing `network-attachment-definitions.k8s.cni.cncf.io`, so the network of an interface is not known. The notice at the top of the page says which role would allow it. VirtLens reads NetworkPolicy and MultiNetworkPolicy objects and whether MultiNetworkPolicy is switched on. It does not read AdminNetworkPolicy, BaselineAdminNetworkPolicy, EgressFirewall, firewalls or security groups outside the cluster, so an interface shown as having no policy VirtLens can see may still be restricted by one of them. The cluster network configuration has no object to read, so MultiNetworkPolicy is taken to be on because the cluster serves it (inferred).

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
- **Global search:** searched as text, anywhere in the cell, ignoring case.
- **Export:** a CSV file and a workbook sheet hold it under the heading `VM`.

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

- **Key:** `interface`
- **Where the value comes from:** The interface names in the VirtualMachine's `spec.template.spec.domain.devices.interfaces`; if the VM lists none, those of the running VirtualMachineInstance; if neither lists any, one interface named default when the VM has the default pod interface.
- **When the cell is a dash:** Never. Every row is made for a named interface.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Interface`.

### VM status

The VM's status. A VM that is not running is judged by the labels of its template, as its policies will apply when it starts.

- **Key:** `status`
- **Where the value comes from:** VirtualMachine `status.printableStatus`.
- **When the cell is a dash:** When the VM reports no printableStatus.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `VM status`.

### Network

Pod network, a primary user-defined network that replaces it (a NetworkPolicy polices both), or a secondary network (a NetworkPolicy does not police it; only a MultiNetworkPolicy can, where it is switched on). Empty when the network attachment definitions could not be read.

- **Key:** `network`
- **Where the value comes from:** A rule over the interface's network entry. A pod network entry is Pod network, or Primary UDN, Primary CUDN or Primary network when the namespace has a primary user-defined network (read from network attachment definitions and UserDefinedNetworks). A multus network entry is Secondary network.
- **When the cell is a dash:** When the network attachment definitions were refused and the interface is on the pod network, and when the interface names neither a pod nor a multus network.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Network`.


## Columns (part 2 of 4)

### Network attachment

The network attachment definition the interface uses, as namespace/name. Opens it in the Networks table.

- **Key:** `nad`
- **Where the value comes from:** For a multus network, `spec.template.spec.networks`\[\].`multus.networkName` as namespace/name (the VM's own namespace when the name has none). For a primary user-defined network, the network attachment definition that makes it.
- **When the cell is a dash:** On the plain pod network, and when the network is not known.
- **Type:** text that names an object of another table.
- **Opens:** the [Networks](table-networks.md) table, filtered to rows whose Reference equals the cell.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Network attachment`.

### Coverage

Policy selects it: a NetworkPolicy (pod network, primary network) or a MultiNetworkPolicy that names the network (secondary network) selects the VM's launcher pod. No policy VirtLens can see: none does. That does not mean the interface is unrestricted. VirtLens reads NetworkPolicy and MultiNetworkPolicy objects and whether MultiNetworkPolicy is switched on. It does not read AdminNetworkPolicy, BaselineAdminNetworkPolicy, EgressFirewall, firewalls or security groups outside the cluster, so an interface shown as having no policy VirtLens can see may still be restricted by one of them. Not enforceable here: a secondary network where MultiNetworkPolicy is switched off. Not known: the answer needs something VirtLens could not read, and the reason column says what.

- **Key:** `coverage`
- **Where the value comes from:** Worked out once for this table and for the health check NW001. The policies of the VM's namespace are matched against the labels of the VM's launcher pod, taken from the VirtualMachineInstance's `metadata.labels` when it runs, else from the VM's `spec.template.metadata.labels`. NetworkPolicies are used for the pod network and primary networks, and MultiNetworkPolicies, which must name the network, for a secondary network.
- **When the cell is a dash:** Never. When the answer cannot be worked out, the cell holds the words Not known and the Reason column says why.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Coverage`.

### Policies

The policies that select the interface, by name. NetworkPolicies for the pod network and primary networks, MultiNetworkPolicies for a secondary network; the one kind is never listed for the other.

- **Key:** `policies`
- **Where the value comes from:** The names of the policies of the VM's namespace whose podSelector selects the launcher pod and that apply to the interface's network.
- **When the cell is a dash:** When no policy is confirmed to select the interface, and when the coverage is not known or not enforceable here.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Policies`.


## Columns (part 3 of 4)

### Ingress

Selected by a policy when a policy that selects the interface names ingress in its policy types (no types means ingress). The policy's rules are not read, so a policy that allows everything counts the same as one that allows little. Otherwise no policy VirtLens can see selects ingress.

- **Key:** `ingress`
- **Where the value comes from:** A rule over the policies that select the interface: Selected by a policy when one of them isolates ingress (`spec.policyTypes` names Ingress, or lists no type).
- **When the cell is a dash:** When the coverage is not known or not enforceable here, or when a policy that VirtLens cannot decide selects the interface and VirtLens cannot decide whether it isolates ingress.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Ingress`.

### Egress

Selected by a policy when a policy that selects the interface names egress in its policy types (no types means egress only when the policy has egress rules). The policy's rules are not read. Otherwise no policy VirtLens can see selects egress.

- **Key:** `egress`
- **Where the value comes from:** A rule over the policies that select the interface: Selected by a policy when one of them isolates egress (`spec.policyTypes` names Egress, or lists no type and the policy has egress rules).
- **When the cell is a dash:** When the coverage is not known or not enforceable here, or when a policy that VirtLens cannot decide selects the interface and VirtLens cannot decide whether it isolates egress.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Egress`.

### Deny-all policy

Ingress, Egress or Ingress and egress when a policy that selects the interface names that direction and has no rule for it, so it allows nothing that way. None when no such policy is seen.

- **Key:** `denyAll`
- **Where the value comes from:** A rule over the policies that select the interface: the direction (Ingress, Egress, or Ingress and egress) in which a selecting policy isolates the direction and has no rule for it. None when no such policy is found.
- **When the cell is a dash:** When the coverage is not known or not enforceable here, or when VirtLens cannot decide whether a policy is a deny-all policy.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Deny-all policy`.


## Columns (part 4 of 4)

### Reason

Why the coverage is not known or not enforceable here, or a caution about a known one. Empty otherwise.

- **Key:** `reason`
- **Where the value comes from:** A sentence the policy check writes: why the coverage is not known or not enforceable, or a caution about a known one (for example that the VM is not running and its template's labels were used).
- **When the cell is a dash:** A dash when there is nothing to say. That is not a missing fact.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Reason`.


## Next steps

- [Find a VirtLens table and read its columns and sources](reference-tables.md)
- [Read the network policy coverage report in VirtLens](report-net-policies.md)
- [Filter a VirtLens table with key:value search tokens](search-tokens.md)
- [Save, import and share a view of a VirtLens table](saved-views.md)
- [Find why VirtLens shows Not known or a dash in a cell](troubleshoot-not-known.md)
- [Export the VirtLens inventory to an Excel workbook](tutorial-export-workbook.md)
