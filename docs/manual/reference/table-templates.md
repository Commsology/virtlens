# Read the templates and instance types table in VirtLens

One row per OpenShift Template, instance type, cluster instance type, preference or cluster preference that the cluster holds. Each column names its source.

![Read a VirtLens table page: rows, columns and sources: a diagram of Table page, One table per kind of object, Column: source and dash rule, API server, Same columns in CSV and workbook, drawn inside Your browser, VirtLens, OpenShift cluster.](images/reference-tables.drawio.svg)

[Download the diagram](images/reference-tables.drawio.svg) to open and edit it in draw.io.

Bold labels show what a table page describes. Grey frames show the surrounding context.

1. A table lists one kind of object.
2. Each column states where its value comes from.
3. The screen, the CSV file and the workbook use the same columns.

This page is made from VirtLens's own registries, so it always matches the version that you run.

## Terms used in this page

- **Row**: one line of the table. The first section of this page says what a row is.
- **Resource**: a kind of Kubernetes object, named by its plural name and API group, such as `templates.template.openshift.io`. VirtLens lists it with your own token.
- **Key**: the short name of a column, such as `status`. A filter and a search token use it.
- **Dash**: how an empty cell looks (`–`). It means that the value is not known, or that there is nothing to show. It is never 0.
- **not known**: VirtLens could not find out the value, for example because your rights do not allow it to read the object. The cell or the table says why.
- **None**: there is nothing to show, for example a VM that has no backup.
- **RVTools layout**: a workbook layout that tools built for RVTools can read. It is an export option, and the page names the RVTools sheet and heading of each value.

One row per OpenShift Template, instance type, cluster instance type, preference or cluster preference that the cluster holds. It shows what a VM can be built from and how many VMs use each.

## Where the rows come from

- **Rows:** listed from `templates.template.openshift.io`, and from `virtualmachineinstancetypes.instancetype.kubevirt.io`, `virtualmachineclusterinstancetypes.instancetype.kubevirt.io`, `virtualmachinepreferences.instancetype.kubevirt.io` and `virtualmachineclusterpreferences.instancetype.kubevirt.io`, read with your own token. You need the right to list at least one of them.
- **RVTools layout:** the rows are written to the RVTools sheet `vTemplate`.

## When the table is not known

A dash (`–`) is how an empty cell looks. It means one of two things: VirtLens could not find out the value (not known), or there is nothing to show (none). It is empty in a CSV file and a workbook, and it is never 0. Each column section says when its cell is a dash and which of the two it means. See [what a dash means](not-known.md). The whole table can also be not known, and then it shows one of these sentences:

- **The cluster does not serve it:** `templates.template.openshift.io`, `virtualmachineinstancetypes.instancetype.kubevirt.io`, `virtualmachineclusterinstancetypes.instancetype.kubevirt.io`, `virtualmachinepreferences.instancetype.kubevirt.io` and `virtualmachineclusterpreferences.instancetype.kubevirt.io` are not installed on this cluster (the cluster does not serve them), so there is nothing to list here.
- **Your rights do not allow listing it:** Not readable: your rights do not allow listing `templates.template.openshift.io`, `virtualmachineinstancetypes.instancetype.kubevirt.io`, `virtualmachineclusterinstancetypes.instancetype.kubevirt.io`, `virtualmachinepreferences.instancetype.kubevirt.io` and `virtualmachineclusterpreferences.instancetype.kubevirt.io`. The notice at the top of the page says which role would allow it.

With several clusters, a table read across them has a first column, **Cluster**: The cluster the row was read from: the name in the clusters file.

## Columns (part 1 of 3)

### Name

The object's name.

- **Key:** `name`
- **Where the value comes from:** `metadata.name` of the object.
- **When the cell is a dash:** Never. Every object has a name.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** searched as text, anywhere in the cell, ignoring case.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Name`.

### Kind

Template (an OpenShift Template for a VM), Instance type or Cluster instance type (a size), Preference or Cluster preference (guest settings). The cluster ones are not in a namespace.

- **Key:** `kind`
- **Where the value comes from:** Set by the resource the row is read from: Template, VirtualMachineClusterInstancetype, VirtualMachineInstancetype, VirtualMachineClusterPreference or VirtualMachinePreference.
- **When the cell is a dash:** Never. Every row comes from one of those five resources.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Kind`.

### Namespace

Empty for a cluster instance type or cluster preference.

- **Key:** `namespace`
- **Where the value comes from:** `metadata.namespace` of the object.
- **When the cell is a dash:** A cluster instance type and a cluster preference are not in a namespace, so the cell is not known for them.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** searched as text, anywhere in the cell, ignoring case.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Namespace`.

### vCPUs

A template's sockets x cores x threads, or an instance type's guest CPUs. Empty for a preference, and for a template that has no VM in it.

- **Key:** `vcpus`
- **Where the value comes from:** Template: the VirtualMachine object inside the template's objects list, `spec.template.spec.domain.cpu` sockets x cores x threads, where a part that is not set counts as 1. Instance type: `spec.cpu.guest`.
- **When the cell is a dash:** Not known for a preference. Not known for a template that holds no VirtualMachine object or whose cpu sets none of sockets, cores and threads. Not known for an instance type whose `spec.cpu.guest` is missing or 0.
- **Type:** whole number.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `vCPUs`.


## Columns (part 2 of 3)

### Memory

The guest memory. A template's can be a parameter, and then it is the parameter's default. Empty for a preference.

- **Key:** `memory`
- **Where the value comes from:** Template: the same VirtualMachine's `spec.template.spec.domain.memory.guest`, else `spec.template.spec.domain.resources.requests.memory`. A value written as ${NAME} is replaced by the default value of that parameter in the template's parameters list. Instance type: `spec.memory.guest`.
- **When the cell is a dash:** Not known for a preference. Not known for a template that holds no VirtualMachine object, or whose memory is missing, is 0, cannot be read as a quantity or names a parameter that has no value. Not known for an instance type whose `spec.memory.guest` is missing or 0.
- **Type:** size in bytes. The screen shows it in KiB, MiB or GiB; a CSV file and a workbook hold the number of bytes.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Memory (bytes)`.

### OS

A template's operating system, from its `os.template.kubevirt.io` labels. A preference's os-type label.

- **Key:** `os`
- **Where the value comes from:** Template: the first annotation, in key order, that starts with `name.os.template.kubevirt.io`/ and has a value; else the part after `os.template.kubevirt.io`/ in the first label that starts with it. Preference: the label instancetype.kubevirt.io/os-type. An instance type has no operating system.
- **When the cell is a dash:** Not known when none of those is present. Always not known for an instance type or a cluster instance type.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `OS`.

### Workload

A template's `workload.template.kubevirt.io` label (server, desktop, highperformance), or an instance type's class.

- **Key:** `workload`
- **Where the value comes from:** Template: the part after `workload.template.kubevirt.io`/ in the first label, in key order, that starts with it. Instance type: the label instancetype.kubevirt.io/class.
- **When the cell is a dash:** Not known when the label is missing. Always not known for a preference.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Workload`.

### Flavor

A template's `flavor.template.kubevirt.io` label (tiny, small, medium...), or an instance type's size label.

- **Key:** `flavor`
- **Where the value comes from:** Template: the part after `flavor.template.kubevirt.io`/ in the first label, in key order, that starts with it. Instance type: the label instancetype.kubevirt.io/size.
- **When the cell is a dash:** Not known when the label is missing. Always not known for a preference.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Flavor`.


## Columns (part 3 of 3)

### Used by

VMs that name this template, instance type or preference. Needs the right to read the VMs of every namespace; empty without it.

- **Key:** `usedBy`
- **Where the value comes from:** Counts the VirtualMachines that name the object. Template: the VM labels `vm.kubevirt.io/template` and vm.kubevirt.io/template.namespace. Instance type and preference: `spec.instancetype` and `spec.preference` of the VM, by name and kind; no kind or a cluster kind means the cluster object, and the namespaced kind means the object in the VM's own namespace.
- **When the cell is a dash:** Not known when VirtLens could not read the VMs of every namespace, because the count would then be too low. When the VMs were all read and none uses the object, the cell shows 0.
- **Type:** whole number.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Used by`.

### Deprecated

Yes when the object carries the deprecated annotation. A deprecated template or instance type still works but is going away.

- **Key:** `deprecated`
- **Where the value comes from:** Template: the annotation `template.kubevirt.io/deprecated` equal to true. Instance type and preference: the annotation `instancetype.kubevirt.io/deprecated` equal to true. Yes when it is, otherwise No.
- **When the cell is a dash:** Never. An object without the annotation is shown as No.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Deprecated`.

### Created

When the object was created.

- **Key:** `created`
- **Where the value comes from:** `metadata.creationTimestamp` of the object.
- **When the cell is a dash:** Not known when the object has no creation time or the time cannot be read.
- **Type:** date and time.
- **Filter:** none.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Created`.

### Console

Link to the template, instance type or preference in the OpenShift web console. Empty when the console address could not be read.

- **Key:** `console`
- **Where the value comes from:** The web console address (Console `status.consoleURL`, an http or https address only) joined to the kind, namespace and name of the template, instance type or preference.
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
