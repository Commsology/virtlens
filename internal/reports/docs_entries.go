package reports

// docEntries is the Doc of every report, keyed by report id.
func docEntries() map[string]Doc {
	return map[string]Doc{
		Rightsize: {
			What: "Shows which VMs have more vCPUs or memory than they used over a window of days, and which VMs have been stopped for a long time or never started. " +
				"The usage figures come from Prometheus; the thresholds are VirtLens's own and are set by flags. " +
				"A user who may read only some namespaces sees only the VMs of those namespaces, and the page says so.",
			Cards: []ItemDoc{
				{ID: "fewer-vcpus", Means: "Running or migrating VMs with more than one vCPU whose 95th-percentile CPU use over the window is less than the CPU line. The count is made over the running and migrating VMs only.",
					Unknown: "Not known when the VMs could not be read, or when usage as a whole could not be used (Prometheus unreachable, no data, or less history than the report needs). The card then shows the reason and no number. When some running VMs have no figure, the count stands and a note says how many were left out; when none has a figure, it is not known."},
				{ID: "less-memory", Means: "Running or migrating VMs whose average guest memory in use over the window is less than the memory line. The count is made over the running and migrating VMs only.",
					Unknown: "Not known when the VMs could not be read, or when usage as a whole could not be used. When some running VMs have no memory figure, the count stands and a note says how many were left out; when none has one, it is not known."},
				{ID: "stopped-long", Means: "Stopped VMs whose Ready condition went to False more than the stopped-days threshold before the inventory was taken.",
					Unknown: "Not known when the VMs could not be read, or when no stopped VM has a usable time for when it stopped. When only some have no time, the count stands and a note says how many are left out."},
				{ID: "never-started", Means: "Stopped VMs whose Ready condition last changed within a minute of the VM being made, so that they have not run.",
					Unknown: "Not known when the VMs could not be read. A stopped VM with no usable time is not counted here, and the stopped-long card says so."},
				{ID: "not-assessed", Means: "Running or migrating VMs for which no CPU suggestion could be made, because a figure needed was not known.",
					Unknown: "Not known when the VMs could not be read, or when usage as a whole could not be used; the card then shows the reason and no number."},
			},
		},
		Licence: {
			What: "Counts the nodes, their physical cores, and the VMs whose guest is Windows or Red Hat Enterprise Linux, as the numbers a licence count starts from. " +
				"It is a count only: it makes no statement about how many licences are needed, which depends on the terms of an agreement. " +
				"A user who may read only some namespaces sees the VMs of those namespaces, and the cards say so.",
			Cards: []ItemDoc{
				{ID: "nodes", Means: "Every node in the Nodes table.",
					Unknown: "Never. It is a count of the nodes listed."},
				{ID: "cores", Means: "The physical cores of every node, added up from the Cores column of the Nodes table.",
					Unknown: "Not known when the cores of any node are not known, or when there are no nodes. The card says for how many nodes, and no total is given."},
				{ID: "sockets", Means: "The physical CPU sockets of every node.",
					Unknown: "Always not known: no source VirtLens may use gives a socket count, on any node. The card says so."},
				{ID: "windows-vms", Means: "VMs whose guest OS is Windows, in every state, including stopped VMs that are on no node.",
					Unknown: "Not known when the VMs could not be read, or when no VM has a known guest OS. When only some have none, the count stands and a note says how many are in neither the Windows nor the Red Hat count."},
				{ID: "windows-vcpus", Means: "The vCPUs of the Windows VMs that have a running instance on a node.",
					Unknown: "Not known when the VMs could not be read, or when any of those VMs has no known vCPUs. No partial total is given."},
				{ID: "rhel-vms", Means: "VMs whose guest OS is Red Hat Enterprise Linux, in every state.",
					Unknown: "Not known when the VMs could not be read, or when no VM has a known guest OS. When only some have none, the count stands and a note says how many are in neither count."},
			},
			Lists: []ItemDoc{
				{ID: "guest-os", Means: "Every VM counted by its guest OS name, largest group first. A VM with no known guest OS is counted under Not known.",
					Unknown: "Not known when the VMs could not be read. The list then has no rows and shows the reason, because an empty list would read as no VMs."},
			},
		},
		Showback: {
			What: "Adds up, for each namespace, the VMs, vCPUs, memory and provisioned storage allocated to it, so that the cost can be shared out to the team that owns it. " +
				"It shows what is allocated now, not what was used. When unit rates are entered, it multiplies them out into an estimate for one month, which is not a bill. " +
				"A user who may read only some namespaces sees the totals of those namespaces, and the cards say so.",
			Cards: []ItemDoc{
				{ID: "namespaces", Means: "Namespaces that have at least one VM.",
					Unknown: "Not known when the VMs could not be read. The card then shows the reason and no number."},
				{ID: "vms", Means: "Every VM in every namespace listed, in any state.",
					Unknown: "Not known when the VMs could not be read. The card then shows the reason and no number."},
				{ID: "vcpus", Means: "The vCPUs of the VMs that hold an instance on a node (running, migrating or paused). A stopped VM holds none.",
					Unknown: "Not known when the VMs could not be read, or when any of those VMs has no known vCPUs. No partial total is given, and the card says how many VMs have no figure."},
				{ID: "memory", Means: "The guest memory of the VMs that hold an instance on a node (running, migrating or paused).",
					Unknown: "Not known when the VMs could not be read, or when any of those VMs has no known memory. No partial total is given."},
				{ID: "storage", Means: "The provisioned storage of every VM, in any state.",
					Unknown: "Not known when the VMs could not be read, or when any VM has no known provisioned storage. No partial total is given, and the card says how many VMs have no figure."},
			},
		},
		Capacity: {
			What: "Says how much room each node still has for new VMs, and how many VMs of three set sizes and one size you choose would fit on the nodes. " +
				"It also gives the same count with the largest node taken away, after its VMs have been placed on the others (the N+1 figures). " +
				"The room is arithmetic on cores and memory only; it does not check node selectors, affinity, devices or storage. " +
				"A user who may read only some namespaces cannot see all the instances, so the load and the free room are not known.",
			Cards: capacityCardDocs(),
		},
		Drain: {
			What: "Says, for each node, what draining it would do to the VMs that run on it: which would be live-migrated, which would be shut down, and which would block the drain. " +
				"It also checks that the other nodes have room for the VMs that would move, and gives each node a verdict. " +
				"It is a check made from the cluster's objects; it does not drain anything. A user who may read only some namespaces cannot see all the instances, so the verdicts are not known.",
			Cards: []ItemDoc{
				{ID: "ready", Means: "Nodes whose verdict is Ready: every VM on the node is known, none blocks, none shuts down, and the VMs that move have room on other nodes.",
					Unknown: "Not known when no node could be checked. When only some could not, the count stands and a note says how many nodes are left out. A count never leads when it rests on nodes that could not be checked."},
				{ID: "shuts", Means: "Nodes whose verdict is Shuts VMs down: nothing blocks and there is room, but at least one VM would be shut down.",
					Unknown: "Not known when no node could be checked. When only some could not, the count stands and a note says how many nodes are left out."},
				{ID: "blocked", Means: "Nodes whose verdict is Blocked: at least one VM would stop the drain from finishing.",
					Unknown: "Not known when no node could be checked. When only some could not, the count stands and a note says how many nodes are left out."},
				{ID: "noroom", Means: "Nodes whose verdict is No room: nothing blocks, but the other nodes that take new VMs do not have the cores and memory for the VMs that would migrate.",
					Unknown: "Not known when no node could be checked. When only some could not, the count stands and a note says how many nodes are left out."},
				{ID: "notknown", Means: "Nodes whose verdict is Not known, because what a drain does to a VM on them, or whether there is room, could not be told.",
					Unknown: "Never. It is a count of the nodes whose verdict is Not known, and 0 means every node could be judged."},
			},
		},
		Backups: {
			What: "Says, for each VM, whether a recent KubeVirt snapshot or a recent OADP/Velero backup that VirtLens can see covers it. Recent means at most 48 hours old when the inventory was taken. " +
				"VirtLens does not read Veeam, Cohesity, Kasten, IBM Cloud Backup and Recovery or Regional DR here, so a VM with no recent backup VirtLens can see may still be protected by one of them. " +
				"A user who may read only some namespaces cannot read Velero's backups, which are kept in the namespace OADP runs in, so the backup counts are not known.",
			Cards: []ItemDoc{
				{ID: "vms", Means: "Every VM listed.", Unknown: "Never. It is a count of the VMs listed."},
				{ID: "both", Means: "VMs with a recent ready snapshot and a recent completed backup.",
					Unknown: "Not known when either the snapshots or Velero's backups could not be read; the card then shows the reason and no number. A note warns that a backup that selects a VM may not hold its disks."},
				{ID: "snapshot", Means: "VMs with a recent ready snapshot and no recent completed backup that VirtLens can see.",
					Unknown: "Not known when the snapshots could not be read. When Velero's backups could not be read, the count stands and a note says a VM counted here may also have a backup."},
				{ID: "backup", Means: "VMs with a recent completed backup and no recent snapshot.",
					Unknown: "Not known when either the snapshots or Velero's backups could not be read; the card then shows the reason and no number."},
				{ID: "none", Means: "VMs with neither a recent snapshot nor a recent completed backup that VirtLens can see, and with nothing unread that could cover them.",
					Unknown: "Not known when no VM could be checked. When only some could not, the count stands and a note says how many VMs are left out."},
				{ID: "notknown", Means: "VMs whose coverage could not be told: something needed to judge them could not be read, or the inventory has no time.",
					Unknown: "Never. It is a count, and 0 means every VM could be judged."},
			},
		},
		NetPolicies: {
			What: "Says, for each network interface of each VM, whether a NetworkPolicy or a MultiNetworkPolicy that VirtLens can read selects it. " +
				"A NetworkPolicy does not police a secondary network; only a MultiNetworkPolicy can, and only where it is switched on. " +
				"VirtLens does not read admin network policies, EgressFirewall, or firewalls outside the cluster, so an interface with no policy VirtLens can see may still be restricted.",
			Cards: []ItemDoc{
				{ID: "vms", Means: "VMs that have at least one interface in the table.", Unknown: "Never. It is a count of the VMs with a row."},
				{ID: "interfaces", Means: "Every VM interface in the table: one row for each interface of each VM.", Unknown: "Never. It is a count of the rows."},
				{ID: "selected", Means: "Interfaces that a NetworkPolicy or MultiNetworkPolicy selects.",
					Unknown: "Not known when no interface could be checked. When only some could not, the count stands and a note says how many interfaces are left out."},
				{ID: "none", Means: "Interfaces that no policy VirtLens can read selects, and on which a policy could be enforced.",
					Unknown: "Not known when no interface could be checked. When only some could not, the count stands and a note says how many interfaces are left out."},
				{ID: "notenforceable", Means: "Interfaces on a secondary network where MultiNetworkPolicy is switched off in the cluster network configuration, so no policy can be enforced there.",
					Unknown: "Not known when no interface could be checked. When only some could not, the count stands and a note says how many interfaces are left out."},
				{ID: "notknown", Means: "Interfaces whose coverage could not be told, because something needed to judge them could not be read.",
					Unknown: "Never. It is a count, and 0 means every interface could be judged."},
			},
		},
		DRStatus: {
			What: "Gathers, for each VM, what VirtLens can read that covers it: Regional DR volume replication groups, Kasten policies and restore points, recent KubeVirt snapshots and recent OADP backups. " +
				"A replication group that lists a VM's disk is not proof that the VM can be recovered, and the report never states a recovery point objective. " +
				"IBM Cloud Backup and Recovery cannot be read from the cluster, so the report says only whether its components are present. " +
				"A user who may read only some namespaces cannot read some of these objects, so the answer for those products is not known.",
			Cards: []ItemDoc{
				{ID: "vms", Means: "Every VM listed.", Unknown: "Never. It is a count of the VMs listed."},
				{ID: "regional", Means: "VMs whose disks a Regional DR volume replication group lists, wholly or in part.",
					Unknown: "Not known when Regional DR's replication groups could not be read, or when no VM could be checked. When only some VMs could not, the count stands and a note says how many are left out. A note says a listed disk is not proof the VM can be recovered."},
				{ID: "kasten", Means: "VMs that a Kasten policy with a backup action selects.",
					Unknown: "Not known when Kasten's policies could not be read, or when no VM could be checked. When only some VMs could not, the count stands and a note says how many are left out."},
				{ID: "none", Means: "VMs for which no Regional DR group, Kasten policy or restore point, recent snapshot or recent backup was found, and with nothing unread that could cover them.",
					Unknown: "Not known when no VM could be checked. When only some could not, the count stands and a note says how many VMs are left out."},
				{ID: "notknown", Means: "VMs whose answer could not be told, because something needed to judge them could not be read.",
					Unknown: "Never. It is a count, and 0 means every VM could be judged."},
			},
		},
		Access: {
			What: "Says who may do what to VMs, from the role bindings and roles the cluster holds: view, change, delete, start, stop, migrate, open a console and more. " +
				"It reads RBAC only. It does not look at admission, impersonation, other authorizers, SecurityContextConstraints, or the members of a group, so a subject with no row is not known to have no access. " +
				"A user who may read only some namespaces sees the bindings of those namespaces, and the cards say the count could be higher.",
			Cards: []ItemDoc{
				{ID: "subjects", Means: "Distinct subjects (users, groups and service accounts) with at least one right over VMs, through any binding that was read.",
					Unknown: "Not known when no binding could be read. When some bindings have roles that could not be read, or the bindings of some namespaces could not be read, the card shows the reason and no number, because the count could be higher."},
				{ID: "delete", Means: "Distinct subjects whose role gives the right to delete VMs (yes: for every VM, not only for named VMs).",
					Unknown: "Not known under the same rules as the subjects card."},
				{ID: "console", Means: "Distinct subjects who can open a console or a VNC session on VMs.",
					Unknown: "Not known under the same rules as the subjects card."},
				{ID: "clusterwide", Means: "Distinct subjects with rights over VMs through a cluster-wide binding, so in every namespace.",
					Unknown: "Not known when the cluster-wide bindings could not be read, or when some of them have roles that could not be read."},
				{ID: "notknown", Means: "Bindings whose role could not be read, so their rights are not known.",
					Unknown: "Not known when no binding could be read. Otherwise it is a count, and 0 means every role was read."},
			},
			Lists: []ItemDoc{
				{ID: "rights", Means: "For each right over VMs, how many distinct subjects hold it for every VM (yes) in the bindings read.",
					Unknown: "Not shown when anything the counts rest on could not be read: the list is left out, because a count that left out what could not be read would be taken for the whole."},
			},
		},
	}
}

// capacityCardDocs documents the fit card and the N+1 card of each of the four sizes.
func capacityCardDocs() []ItemDoc {
	var out []ItemDoc
	for _, k := range []struct{ key, name string }{{"small", "small (2 vCPUs, 4 GiB)"}, {"medium", "medium (4 vCPUs, 16 GiB)"}, {"large", "large (8 vCPUs, 32 GiB)"}, {"custom", "the custom size set by --capacity-vcpus and --capacity-memory-gib"}} {
		out = append(out,
			ItemDoc{ID: "fit-" + k.key, Means: "How many more VMs of the " + k.name + " fit on all the nodes that take new VMs, each node counted by the smaller of its free cores and its free memory, rounded down.",
				Unknown: "Not known when it is not known whether a node takes new VMs, or when the free room of a node that takes them is not known (its allocatable, or the load on it). The card then shows the reason and no number."},
			ItemDoc{ID: "fit-" + k.key + "-n1", Means: "The same count with the largest node removed, after the instances on it have been placed on the other nodes. It is 0 when they do not all fit.",
				Unknown: "Not known when the largest node cannot be told, when the instances could not all be read or one has no known size, or when another node's room is not known and the instances did not fit on the rest. The card then shows the reason."})
	}
	return out
}
