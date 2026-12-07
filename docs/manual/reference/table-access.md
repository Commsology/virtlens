# Read the who can do what table in VirtLens: every column

One row is one subject (a user, a group or a service account) named by one role binding, with the rights over VMs that the binding's role gives.

![Read a VirtLens table page: rows, columns and sources: a diagram of Table page, One table per kind of object, Column: source and dash rule, API server, Same columns in CSV and workbook, drawn inside Your browser, VirtLens, OpenShift cluster.](images/reference-tables.drawio.svg)

[Download the diagram](images/reference-tables.drawio.svg) to open and edit it in draw.io.

Bold labels show what a table page describes. Grey frames show the surrounding context.

1. A table lists one kind of object.
2. Each column states where its value comes from.
3. The screen, the CSV file and the workbook use the same columns.

This page is made from VirtLens's own registries, so it always matches the version that you run.

## Terms used in this page

- **Row**: one line of the table. The first section of this page says what a row is.
- **Resource**: a kind of Kubernetes object, named by its plural name and API group, such as `rolebindings.rbac.authorization.k8s.io`. VirtLens lists it with your own token.
- **Key**: the short name of a column, such as `status`. A filter and a search token use it.
- **Dash**: how an empty cell looks (`–`). It means that the value is not known, or that there is nothing to show. It is never 0.
- **not known**: VirtLens could not find out the value, for example because your rights do not allow it to read the object. The cell or the table says why.
- **None**: there is nothing to show, for example a VM that has no backup.

One row is one subject (a user, a group or a service account) named by one role binding, with the rights over VMs that the binding's role gives. It answers who may view, change, start, stop or open a console on VMs, from the role bindings the cluster holds.

This is the table of the [Who can do what report](report-access.md). The report summarises this table in numbers.

## Where the rows come from

- **Rows:** listed from `rolebindings.rbac.authorization.k8s.io`, and from `clusterrolebindings.rbac.authorization.k8s.io`, read with your own token. You need the right to list at least one of them.
- **Better with:** `roles.rbac.authorization.k8s.io`. Without the right to list it, the table is partly shown: the rights of a Role are not known.
- **Better with:** `clusterroles.rbac.authorization.k8s.io`. Without the right to list it, the table is partly shown: the rights of a ClusterRole are not known.

## When the table is not known

A dash (`–`) is how an empty cell looks. It means one of two things: VirtLens could not find out the value (not known), or there is nothing to show (none). It is empty in a CSV file and a workbook, and it is never 0. Each column section says when its cell is a dash and which of the two it means. See [what a dash means](not-known.md). The whole table can also be not known, and then it shows one of these sentences:

- **The cluster does not serve it:** `rolebindings.rbac.authorization.k8s.io` and `clusterrolebindings.rbac.authorization.k8s.io` are not installed on this cluster (the cluster does not serve them), so there is nothing to list here.
- **Your rights do not allow listing it:** Not readable: your rights do not allow listing `rolebindings.rbac.authorization.k8s.io` and `clusterrolebindings.rbac.authorization.k8s.io`. The notice at the top of the page says which role would allow it.

With several clusters, a table read across them has a first column, **Cluster**: The cluster the row was read from: the name in the clusters file.

### When your rights do not allow listing `roles.rbac.authorization.k8s.io`

Partly shown: your rights do not allow listing `roles.rbac.authorization.k8s.io`, so the rights of a Role are not known. The notice at the top of the page says which role would allow it. This is what the role bindings VirtLens could read allow. It does not look at admission (a webhook or policy can refuse what a role allows), impersonation, authorizer webhooks or any other authorizer, SecurityContextConstraints (they are not RBAC), or the members of a group: the cluster does not know them, so a group is one row and a user's groups are not added to the user. Some subjects are authorised without a binding: the group system:masters and any other superuser the cluster treats as authorised outside RBAC, so a subject with no row is not known to have no access. "named VMs only" is slightly generous for view: a list of a resource limited by names is allowed only with a name field selector. The rights shown are not all there are: other subresources (unpause, softreboot, reset, freeze, addvolume, memorydump, usbredir and more) exist and are not shown. A binding with a cluster-wide role applies in every namespace and has the Namespace "All namespaces".

### When your rights do not allow listing `clusterroles.rbac.authorization.k8s.io`

Partly shown: your rights do not allow listing `clusterroles.rbac.authorization.k8s.io`, so the rights of a ClusterRole are not known. The notice at the top of the page says which role would allow it. This is what the role bindings VirtLens could read allow. It does not look at admission (a webhook or policy can refuse what a role allows), impersonation, authorizer webhooks or any other authorizer, SecurityContextConstraints (they are not RBAC), or the members of a group: the cluster does not know them, so a group is one row and a user's groups are not added to the user. Some subjects are authorised without a binding: the group system:masters and any other superuser the cluster treats as authorised outside RBAC, so a subject with no row is not known to have no access. "named VMs only" is slightly generous for view: a list of a resource limited by names is allowed only with a name field selector. The rights shown are not all there are: other subresources (unpause, softreboot, reset, freeze, addvolume, memorydump, usbredir and more) exist and are not shown. A binding with a cluster-wide role applies in every namespace and has the Namespace "All namespaces".

## Columns (part 1 of 8)

### Namespace

Where the binding applies: the namespace of a RoleBinding, or "All namespaces" for a ClusterRoleBinding. A cluster-wide binding also applies in every namespace; filter this column to a namespace and "All namespaces" to see everything that applies there.

- **Key:** `namespace`
- **Where the value comes from:** `metadata.namespace` of the RoleBinding; the text "All namespaces" for a ClusterRoleBinding, which has no namespace.
- **When the cell is a dash:** Never. Every binding is either a RoleBinding, which has a namespace, or a ClusterRoleBinding, which shows "All namespaces".
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Namespace`.

### Subject kind

User, Group or ServiceAccount. A group's members are not known to the cluster, so they are not listed.

- **Key:** `subjectKind`
- **Where the value comes from:** subjects\[\].kind of the binding. A subject of any other kind is left out of the table.
- **When the cell is a dash:** Never. Only rows of kind User, Group or ServiceAccount are made.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Subject kind`.

### Subject

The name the binding gives.

- **Key:** `subject`
- **Where the value comes from:** subjects\[\].name of the RoleBinding or ClusterRoleBinding.
- **When the cell is a dash:** Never. A row is made for every subject the binding lists.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Subject`.

### Subject namespace

The namespace of a service account.

- **Key:** `subjectNamespace`
- **Where the value comes from:** subjects\[\].namespace of the binding, for a service account. When the binding leaves it out, the namespace of the RoleBinding is used. A service account with no namespace in a ClusterRoleBinding gives no row.
- **When the cell is a dash:** Empty (shown as a dash) for a user or a group, which have no namespace.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Subject namespace`.

### Role

The Role or ClusterRole the binding names. `kubevirt.io`:admin, `kubevirt.io`:edit and `kubevirt.io`:view are KubeVirt's, aggregated into admin, edit and view.

- **Key:** `role`
- **Where the value comes from:** `roleRef.name` of the binding.
- **When the cell is a dash:** Never. Every binding names a role.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Role`.


## Columns (part 2 of 8)

### Role kind

Role or ClusterRole.

- **Key:** `roleKind`
- **Where the value comes from:** `roleRef.kind` of the binding.
- **When the cell is a dash:** Never. Every binding names a role and its kind.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Role kind`.

### Granted by

RoleBinding (one namespace) or ClusterRoleBinding (all).

- **Key:** `grantedBy`
- **Where the value comes from:** The kind of the object the row was read from: RoleBinding or ClusterRoleBinding.
- **When the cell is a dash:** Never. A row is made from one of these two kinds.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Granted by`.

### Binding

The name of the binding.

- **Key:** `binding`
- **Where the value comes from:** `metadata.name` of the RoleBinding or ClusterRoleBinding.
- **When the cell is a dash:** Never. Every Kubernetes object has a name.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Binding`.

### View

Read VMs: get and list on virtualmachines. Both are needed. yes: a rule gives it for every VM. named VMs only: only rules with resourceNames give it. no: the role's rules do not. Empty: not known, and the reason column says why.

- **Key:** `view`
- **Where the value comes from:** Worked out from the rules of the Role or ClusterRole the binding names: the verbs on the resource or subresource that this right needs.
- **When the cell is a dash:** A dash when the rules of the role could not be read: the role could not be listed with the user's rights, the cluster does not serve it, or the binding names a kind of role other than Role or ClusterRole. The Reason column says why. A role that does not exist gives "no", not a dash.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `View`.


## Columns (part 3 of 8)

### Create

Create VMs. A rule limited to named VMs never gives this, because the name of a new VM is not known when it is asked. yes: a rule gives it for every VM. named VMs only: only rules with resourceNames give it. no: the role's rules do not. Empty: not known, and the reason column says why.

- **Key:** `create`
- **Where the value comes from:** Worked out from the rules of the Role or ClusterRole the binding names: the verbs on the resource or subresource that this right needs.
- **When the cell is a dash:** A dash when the rules of the role could not be read: the role could not be listed with the user's rights, the cluster does not serve it, or the binding names a kind of role other than Role or ClusterRole. The Reason column says why. A role that does not exist gives "no", not a dash.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Create`.

### Change

Edit VMs: update or patch on virtualmachines. Editing a VM's run strategy also starts or stops it. yes: a rule gives it for every VM. named VMs only: only rules with resourceNames give it. no: the role's rules do not. Empty: not known, and the reason column says why.

- **Key:** `change`
- **Where the value comes from:** Worked out from the rules of the Role or ClusterRole the binding names: the verbs on the resource or subresource that this right needs.
- **When the cell is a dash:** A dash when the rules of the role could not be read: the role could not be listed with the user's rights, the cluster does not serve it, or the binding names a kind of role other than Role or ClusterRole. The Reason column says why. A role that does not exist gives "no", not a dash.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Change`.


## Columns (part 4 of 8)

### Delete

Delete VMs: delete or deletecollection on virtualmachines. yes: a rule gives it for every VM. named VMs only: only rules with resourceNames give it. no: the role's rules do not. Empty: not known, and the reason column says why.

- **Key:** `delete`
- **Where the value comes from:** Worked out from the rules of the Role or ClusterRole the binding names: the verbs on the resource or subresource that this right needs.
- **When the cell is a dash:** A dash when the rules of the role could not be read: the role could not be listed with the user's rights, the cluster does not serve it, or the binding names a kind of role other than Role or ClusterRole. The Reason column says why. A role that does not exist gives "no", not a dash.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Delete`.

### Start

The start subresource (update on virtualmachines/start in `subresources.kubevirt.io`). yes: a rule gives it for every VM. named VMs only: only rules with resourceNames give it. no: the role's rules do not. Empty: not known, and the reason column says why.

- **Key:** `start`
- **Where the value comes from:** Worked out from the rules of the Role or ClusterRole the binding names: the verbs on the resource or subresource that this right needs.
- **When the cell is a dash:** A dash when the rules of the role could not be read: the role could not be listed with the user's rights, the cluster does not serve it, or the binding names a kind of role other than Role or ClusterRole. The Reason column says why. A role that does not exist gives "no", not a dash.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Start`.

### Stop

The stop subresource (update on virtualmachines/stop). yes: a rule gives it for every VM. named VMs only: only rules with resourceNames give it. no: the role's rules do not. Empty: not known, and the reason column says why.

- **Key:** `stop`
- **Where the value comes from:** Worked out from the rules of the Role or ClusterRole the binding names: the verbs on the resource or subresource that this right needs.
- **When the cell is a dash:** A dash when the rules of the role could not be read: the role could not be listed with the user's rights, the cluster does not serve it, or the binding names a kind of role other than Role or ClusterRole. The Reason column says why. A role that does not exist gives "no", not a dash.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Stop`.


## Columns (part 5 of 8)

### Restart

The restart subresource (update on virtualmachines/restart). yes: a rule gives it for every VM. named VMs only: only rules with resourceNames give it. no: the role's rules do not. Empty: not known, and the reason column says why.

- **Key:** `restart`
- **Where the value comes from:** Worked out from the rules of the Role or ClusterRole the binding names: the verbs on the resource or subresource that this right needs.
- **When the cell is a dash:** A dash when the rules of the role could not be read: the role could not be listed with the user's rights, the cluster does not serve it, or the binding names a kind of role other than Role or ClusterRole. The Reason column says why. A role that does not exist gives "no", not a dash.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Restart`.

### Migrate

Start a live migration: the migrate subresource (update on virtualmachines/migrate), or creating a VirtualMachineInstanceMigration. KubeVirt's admin and edit roles give neither; its `kubevirt.io`:migrate role does. yes: a rule gives it for every VM. named VMs only: only rules with resourceNames give it. no: the role's rules do not. Empty: not known, and the reason column says why.

- **Key:** `migrate`
- **Where the value comes from:** Worked out from the rules of the Role or ClusterRole the binding names: the verbs on the resource or subresource that this right needs.
- **When the cell is a dash:** A dash when the rules of the role could not be read: the role could not be listed with the user's rights, the cluster does not serve it, or the binding names a kind of role other than Role or ClusterRole. The Reason column says why. A role that does not exist gives "no", not a dash.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Migrate`.


## Columns (part 6 of 8)

### Pause

The pause subresource of a running VM (update on virtualmachineinstances/pause). yes: a rule gives it for every VM. named VMs only: only rules with resourceNames give it. no: the role's rules do not. Empty: not known, and the reason column says why.

- **Key:** `pause`
- **Where the value comes from:** Worked out from the rules of the Role or ClusterRole the binding names: the verbs on the resource or subresource that this right needs.
- **When the cell is a dash:** A dash when the rules of the role could not be read: the role could not be listed with the user's rights, the cluster does not serve it, or the binding names a kind of role other than Role or ClusterRole. The Reason column says why. A role that does not exist gives "no", not a dash.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Pause`.

### Console

The serial console of a running VM (get on virtualmachineinstances/console). yes: a rule gives it for every VM. named VMs only: only rules with resourceNames give it. no: the role's rules do not. Empty: not known, and the reason column says why.

- **Key:** `console`
- **Where the value comes from:** Worked out from the rules of the Role or ClusterRole the binding names: the verbs on the resource or subresource that this right needs.
- **When the cell is a dash:** A dash when the rules of the role could not be read: the role could not be listed with the user's rights, the cluster does not serve it, or the binding names a kind of role other than Role or ClusterRole. The Reason column says why. A role that does not exist gives "no", not a dash.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Console`.

### VNC

The graphical console of a running VM (get on virtualmachineinstances/vnc). yes: a rule gives it for every VM. named VMs only: only rules with resourceNames give it. no: the role's rules do not. Empty: not known, and the reason column says why.

- **Key:** `vnc`
- **Where the value comes from:** Worked out from the rules of the Role or ClusterRole the binding names: the verbs on the resource or subresource that this right needs.
- **When the cell is a dash:** A dash when the rules of the role could not be read: the role could not be listed with the user's rights, the cluster does not serve it, or the binding names a kind of role other than Role or ClusterRole. The Reason column says why. A role that does not exist gives "no", not a dash.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `VNC`.


## Columns (part 7 of 8)

### Port forward

Forward a port to a VM (get on virtualmachineinstances/portforward or virtualmachines/portforward). yes: a rule gives it for every VM. named VMs only: only rules with resourceNames give it. no: the role's rules do not. Empty: not known, and the reason column says why.

- **Key:** `portforward`
- **Where the value comes from:** Worked out from the rules of the Role or ClusterRole the binding names: the verbs on the resource or subresource that this right needs.
- **When the cell is a dash:** A dash when the rules of the role could not be read: the role could not be listed with the user's rights, the cluster does not serve it, or the binding names a kind of role other than Role or ClusterRole. The Reason column says why. A role that does not exist gives "no", not a dash.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Port forward`.

### Change DataVolumes

Create, change or delete DataVolumes (`cdi.kubevirt.io`). yes: a rule gives it for every VM. named VMs only: only rules with resourceNames give it. no: the role's rules do not. Empty: not known, and the reason column says why.

- **Key:** `dataVolumes`
- **Where the value comes from:** Worked out from the rules of the Role or ClusterRole the binding names: the verbs on the resource or subresource that this right needs.
- **When the cell is a dash:** A dash when the rules of the role could not be read: the role could not be listed with the user's rights, the cluster does not serve it, or the binding names a kind of role other than Role or ClusterRole. The Reason column says why. A role that does not exist gives "no", not a dash.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Change DataVolumes`.

### Take snapshots

Create VM snapshots (`snapshot.kubevirt.io`). yes: a rule gives it for every VM. named VMs only: only rules with resourceNames give it. no: the role's rules do not. Empty: not known, and the reason column says why.

- **Key:** `snapshots`
- **Where the value comes from:** Worked out from the rules of the Role or ClusterRole the binding names: the verbs on the resource or subresource that this right needs.
- **When the cell is a dash:** A dash when the rules of the role could not be read: the role could not be listed with the user's rights, the cluster does not serve it, or the binding names a kind of role other than Role or ClusterRole. The Reason column says why. A role that does not exist gives "no", not a dash.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Take snapshots`.


## Columns (part 8 of 8)

### Flags

Rights over every resource, a wildcard rule covering `kubevirt.io`, a KubeVirt role by name, or a group that reaches everyone signed in.

- **Key:** `flags`
- **Where the value comes from:** Worked out from the role's rules (a rule with a star for group, resource and verb, a star that reaches `kubevirt.io`, a role named `kubevirt.io`:admin, edit or view) and from the subject (a broad group that reaches everyone).
- **When the cell is a dash:** A dash when none of these applies. That is the usual case and does not mean something could not be read.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Flags`.

### Reason

Why the rights are not known, that the role does not exist, or that an aggregated role is behind. Empty otherwise.

- **Key:** `reason`
- **Where the value comes from:** Worked out when the role is looked up: a role that could not be listed, a role that does not exist, a role of an unknown kind, or an aggregated ClusterRole whose selected roles have rules the cluster has not copied into it.
- **When the cell is a dash:** A dash when the role was read, exists and is not behind. That is the usual case.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Reason`.

### OpenShift page

Link to the binding that grants the right in the OpenShift web console. Empty when the console address could not be read.

- **Key:** `consoleLink`
- **Where the value comes from:** The web console address (Console `status.consoleURL`, an http or https address only) joined to the kind, namespace and name of the binding that grants the right.
- **When the cell is a dash:** When the console address cannot be read or is not an http or https address, or when the row stands for something that has no page in the console.
- **Type:** web address.
- **Filter:** none.
- **Sort:** no.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `OpenShift page`.


## Next steps

- [Find a VirtLens table and read its columns and sources](reference-tables.md)
- [Read the who can do what report in VirtLens](report-access.md)
- [Filter a VirtLens table with key:value search tokens](search-tokens.md)
- [Save, import and share a view of a VirtLens table](saved-views.md)
- [Find why VirtLens shows Not known or a dash in a cell](troubleshoot-not-known.md)
- [Export the VirtLens inventory to an Excel workbook](tutorial-export-workbook.md)
