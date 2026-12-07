# Read the node network policies table in VirtLens

One row per enactment of a NodeNetworkConfigurationPolicy on a node. A policy that has no enactment is one row of its own. This page describes all 11 columns.

![Read a VirtLens table page: rows, columns and sources: a diagram of Table page, One table per kind of object, Column: source and dash rule, API server, Same columns in CSV and workbook, drawn inside Your browser, VirtLens, OpenShift cluster.](images/reference-tables.drawio.svg)

[Download the diagram](images/reference-tables.drawio.svg) to open and edit it in draw.io.

Bold labels show what a table page describes. Grey frames show the surrounding context.

1. A table lists one kind of object.
2. Each column states where its value comes from.
3. The screen, the CSV file and the workbook use the same columns.

This page is made from VirtLens's own registries, so it always matches the version that you run.

## Terms used in this page

- **Row**: one line of the table. The first section of this page says what a row is.
- **Resource**: a kind of Kubernetes object, named by its plural name and API group, such as `nodenetworkconfigurationpolicies.nmstate.io`. VirtLens lists it with your own token.
- **Key**: the short name of a column, such as `status`. A filter and a search token use it.
- **Dash**: how an empty cell looks (`–`). It means that the value is not known, or that there is nothing to show. It is never 0.
- **not known**: VirtLens could not find out the value, for example because your rights do not allow it to read the object. The cell or the table says why.
- **None**: there is nothing to show, for example a VM that has no backup.

One row per enactment of a NodeNetworkConfigurationPolicy on a node. A policy that has no enactment is one row of its own. The table shows what each node network policy did on each node.

## Where the rows come from

- **Rows:** listed from `nodenetworkconfigurationpolicies.nmstate.io`, and from `nodenetworkconfigurationenactments.nmstate.io`, read with your own token. You need the right to list at least one of them.

## When the table is not known

A dash (`–`) is how an empty cell looks. It means one of two things: VirtLens could not find out the value (not known), or there is nothing to show (none). It is empty in a CSV file and a workbook, and it is never 0. Each column section says when its cell is a dash and which of the two it means. See [what a dash means](not-known.md). The whole table can also be not known, and then it shows one of these sentences:

- **The cluster does not serve it:** `nodenetworkconfigurationpolicies.nmstate.io` and `nodenetworkconfigurationenactments.nmstate.io` are not installed on this cluster (the cluster does not serve them), so there is nothing to list here.
- **Your rights do not allow listing it:** Not readable: your rights do not allow listing `nodenetworkconfigurationpolicies.nmstate.io` and `nodenetworkconfigurationenactments.nmstate.io`. The notice at the top of the page says which role would allow it.

With several clusters, a table read across them has a first column, **Cluster**: The cluster the row was read from: the name in the clusters file.

## Columns (part 1 of 3)

### Policy

The NodeNetworkConfigurationPolicy, which sets the network of every node its selector matches.

- **Key:** `policy`
- **Where the value comes from:** NodeNetworkConfigurationPolicy `metadata.name`. For an enactment whose policy is not among the policies read, the enactment's label nmstate.io/policy.
- **When the cell is a dash:** When an enactment has no `nmstate.io/policy` label, and when you may not list the policies (the name is then hidden).
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** searched as text, anywhere in the cell, ignoring case.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Policy`.

### Node

The node the enactment applies the policy to. Empty for a policy that has no enactment yet, or when enactments could not be read.

- **Key:** `node`
- **Where the value comes from:** The enactment's label `nmstate.io/node`; if that is missing, the enactment's name with the ending of a dot and the policy name taken off.
- **When the cell is a dash:** For a policy row that has no enactment (not applied yet, or enactments could not be read), and when the enactment gives no node by either rule.
- **Type:** text that names an object of another table.
- **Opens:** the [Nodes](table-nodes.md) table, filtered to rows whose Node equals the cell.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Node`.

### Status

The condition of the enactment that is true: Available, Progressing, Pending, Failing or Aborted. For a row with no enactment, the policy's own: Available, Progressing, Degraded or Ignored. Empty when none is true.

- **Key:** `status`
- **Where the value comes from:** The NodeNetworkConfigurationPolicyEnactment `status.conditions` entry whose status is True. If several are true, the first in this order wins: Failing, Aborted, Progressing, Pending, Available. For a policy row with no enactment, the policy's own `status.conditions` in this order: Degraded, Progressing, Ignored, Available.
- **When the cell is a dash:** When none of those conditions is true.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Status`.

### Policy status

The policy's own condition that is true, summing up all its nodes. Empty when the policy is gone or none is true.

- **Key:** `policyStatus`
- **Where the value comes from:** The policy's `status.conditions` entry whose status is True. If several are true, the first in this order wins: Degraded, Progressing, Ignored, Available.
- **When the cell is a dash:** When the policy is not among the policies read (only its enactment is), or when none of its conditions is true.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Policy status`.


## Columns (part 2 of 3)

### Message

What NMState said about the condition that is true: why a node failed, for example.

- **Key:** `message`
- **Where the value comes from:** The message of the condition that decided Status, with every IP address and MAC address replaced by the word \[address\]. When you may not read the policy, a row with a message shows the words not shown: you cannot read the policy.
- **When the cell is a dash:** When no condition is true, or the condition has no message.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Message`.

### Last change

When the condition that is true last changed.

- **Key:** `lastChange`
- **Where the value comes from:** The lastTransitionTime of the condition that decided Status.
- **When the cell is a dash:** When no condition is true, or the condition has no lastTransitionTime.
- **Type:** date and time.
- **Filter:** none.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Last change`.

### Reason

The reason the condition that decided Status gives.

- **Key:** `reason`
- **Where the value comes from:** The reason field of the condition that decided Status.
- **When the cell is a dash:** When no condition is true, or the condition gives no reason.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Reason`.

### Interfaces

The interfaces the policy sets, as name (type). Their addresses and routes are not read.

- **Key:** `interfaces`
- **Where the value comes from:** NodeNetworkConfigurationPolicy `spec.desiredState.interfaces`\[\], each as name (type), or the name alone when it has no type.
- **When the cell is a dash:** When the policy sets no interfaces, and when the policy is not among the policies read.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Interfaces`.

### Bridge mappings

The OVN bridge mappings the policy sets, as physical network: bridge. A localnet network names a physical network, and its bridge is the one mapped to it here.

- **Key:** `bridgeMappings`
- **Where the value comes from:** NodeNetworkConfigurationPolicy `spec.desiredState.ovn.bridge-mappings`\[\], each entry that has a localnet as localnet: bridge.
- **When the cell is a dash:** When the policy sets no bridge mapping, and when the policy is not among the policies read.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Bridge mappings`.


## Columns (part 3 of 3)

### Node selector

The labels a node needs for the policy to apply to it.

- **Key:** `nodeSelector`
- **Where the value comes from:** NodeNetworkConfigurationPolicy `spec.nodeSelector`, each label as key=value (the key alone when the value is empty), in key order.
- **When the cell is a dash:** When the policy sets no node selector, and when the policy is not among the policies read.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Node selector`.

### Console

Link to the policy or its enactment on the node in the OpenShift web console. Empty when the console address could not be read.

- **Key:** `console`
- **Where the value comes from:** The web console address (Console `status.consoleURL`, an http or https address only) joined to the kind, namespace and name of the policy or its enactment on the node.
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
