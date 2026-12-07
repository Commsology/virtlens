# See how VMs, nodes and storage connect in VirtLens topology

The Topology page draws how VMs, nodes, storage classes, claims, namespaces and networks connect, in six views, and lists the same objects in a table.

![See how VMs, nodes and storage connect: a diagram of Namespaces, Nodes, Storage classes, Networks, drawn inside Topology: Overview.](images/topology-views.drawio.svg)

[Download the diagram](images/topology-views.drawio.svg) to open and edit it in draw.io.

Bold labels show the four columns of hubs.

1. Namespaces: a line joins each namespace to what its VMs or claims use.
2. Nodes.
3. Storage classes.
4. Networks.

## Terms used in this page

- **Box**: one object, or one group of objects, in the drawing. A line between two boxes means the objects are related, and a label on a line says how many.
- **Hub**: a box that other boxes hang under, such as a node with the VMs that run on it.
- **Group**: one box that stands for several objects, drawn when a view would otherwise need more than 300 boxes.
- **Focus**: the one object a view is about. A view can be opened on one namespace, node, storage class or network, or on one VM.

## Choose a view

Open "Topology" in the side navigation and choose a view in the "View" list:

| View | What it draws |
| --- | --- |
| Overview | Four columns of hubs: namespaces, nodes, storage classes and networks. A line joins a namespace to each node, storage class and network that its VMs or claims use, labelled with how many. Each column holds up to 74 hubs, the largest first, and one "+N more" box for the rest. |
| Nodes and their VMs | Each node with the VMs that run on it. VMs that are not on a node are not drawn, and a note gives their number. |
| Storage classes, claims and VMs | Each storage class with its claims and the VMs that mount them. Claims that name no storage class are not drawn, and a note gives their number. |
| Namespaces and their VMs | Each namespace with its VMs. |
| Networks and their VMs | Each network with the VMs that use it. |
| What one VM depends on | One VM and what it needs: its node, disks, claims, storage classes and networks. |

For the last view, type the VM as `namespace/name` in "VM (namespace/name)" and choose "Show dependencies". Until you do, the page asks you to choose a VM.

At the top of the drawing, the page says how many boxes it shows out of how many objects the view holds. Notes under that line explain what the view left out or inferred.

## Read the drawing

The drawing has two tabs. "Diagram" is the picture. "Table" lists the same objects in rows, with the same links, for a keyboard or a screen reader and for a view too large to read as a picture. If the diagram cannot be laid out, a message says so and the Table tab still works.

The colour of a box shows its state, and the legend under the diagram names each colour with a word, so colour is never the only signal:

- **OK**: a VM that is Running, a node that is Ready, or a claim that is Bound.
- **Warning**: a VM that is migrating, paused, starting, stopping, provisioning or waiting, a node that is Ready but cordoned, or a claim that is Pending.
- **Problem**: a VM in an error state, a node that is not Ready, or a claim that is Lost.
- **Off**: a VM that is Stopped.
- The word "Not known" marks a box whose state VirtLens could not read. It is never drawn as OK.
- A box with no colour word has no state of its own, such as a namespace or a storage class.

## Move around

- Choose a box to select it. A panel under the diagram names the object, its state, and the actions that apply.
- "Open in the table" opens the table of that kind of object with the filters that select exactly the rows the box stands for.
- "Show what is inside" opens a view of one hub or group. "Show what this VM depends on" does the same for a VM.
- Choosing a group box or a "+N more" box opens it. Double-clicking any box opens its table, or its inside when it has no table.
- With a box focused by the keyboard, Enter opens a group or selects the box. Escape clears the selection.
- When a view is opened on one object, a path over the drawing, starting with "All of this view", takes you back.
- The controls at the corner of the diagram zoom it. VirtLens keeps your zoom and place while a new reading of the cluster is laid out.

## What the views draw from

The server builds every view from the rows of the tables that your own account may read. A box therefore never shows an object that its table would not show you. A table that cannot be read gives a note that says so, and the view draws without it.

For the VM view, VirtLens works out the dependencies from the VM's own settings. When the cluster serves KubeVirt's object graph, VirtLens adds what the graph names. [Use the object graph and the audit log in VirtLens](optional-sources.md) says how to turn the graph on.

## Next steps

- [Understand a dash or "Not known" in a VirtLens table](not-known.md)
- [Browse every VM by namespace or node in VirtLens Fleet](browse-fleet.md)
