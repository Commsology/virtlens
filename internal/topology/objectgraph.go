package topology

import "github.com/neil1taylor/virtlens/internal/objectgraph"

// maxGraphDepth is how deep into the cluster's graph the view follows. KubeVirt's
// own graph is three levels deep (VM, instance, launcher pod); the limit stops a
// graph of any other shape from being followed without end.
const maxGraphDepth = 8

// objectGraph adds what the cluster's object graph of the VM names and the spec
// view does not draw, and says what became of the read. A graph that was not read
// leaves the view as the spec made it; what the graph would have added is then
// not known, and the note says why. It runs after the spec view is drawn.
//
// Cited from KubeVirt's source, never checked against a real cluster's answer
// (research/2026-11-21-objectgraph.md): the route, the ObjectGraph gate (alpha;
// off answers 400), the node fields, the options and the RBAC right
// (get on virtualmachines/objectgraph). UNPROVEN: the answer itself; how the
// instance type, preference and revision nodes map onto boxes; that a 404 means the
// route is absent (it can also mean the VM is gone); that OpenShift Virtualization
// (ROVS) ships the gate and the role as KubeVirt main does: the only thing seen
// there is the lab's gate-off answer.
//
// KubeVirt builds the graph with virt-api's own rights, not the user's, so a node can
// name an object in a namespace the user cannot read; those nodes are dropped.
func (b *builder) objectGraph(ns, name, selfID string, seen map[string]bool, add func(string, Node, string),
	claimNode func(string) Node, dataVolumeNode func(string) Node) {
	r := b.graph
	info := &ObjectGraphInfo{State: "not_read"}
	b.g.ObjectGraph = info
	const spec = "so what it would add to this view (objects the VM's spec does not name, such as its launcher pod) is not known, and the view is built from the VM's own spec and the inventory tables"
	switch {
	case r == nil:
		info.Reason = "the cluster's object graph was not read for this view"
		b.note("The cluster's object graph was not read for this view, %s.", spec)
		return
	case r.State == objectgraph.OK && !matchesVM(r.Root, ns, name):
		info.State = string(objectgraph.Failed)
		info.Reason = "the cluster's graph is for another object than " + ns + "/" + name
		b.note("The cluster's object graph is for another object than this VM, %s.", spec)
		return
	case r.State != objectgraph.OK:
		info.State, info.Reason = string(r.State), r.Reason
		switch r.State {
		case objectgraph.Off:
			b.note("The cluster's object graph is switched off (its ObjectGraph feature gate is not enabled: %s), %s.", r.Reason, spec)
		case objectgraph.Absent:
			b.note("This cluster does not serve the object graph, or the VM no longer exists (%s), %s.", r.Reason, spec)
		case objectgraph.Refused:
			b.note("The cluster's object graph was not read: %s, %s.", r.Reason, spec)
		default:
			b.note("The cluster's object graph could not be read (%s), %s.", r.Reason, spec)
		}
		return
	}

	info.State = string(objectgraph.OK)
	skipped, unreadable := 0, 0
	inScope := b.namespaceReader(ns)
	expanded := map[string]bool{}
	var walk func(parent string, o objectgraph.Object, depth int)
	walk = func(parent string, o objectgraph.Object, depth int) {
		for _, c := range o.Children {
			if !inScope(c.Namespace) {
				unreadable += 1 + countObjects(c)
				continue
			}
			n, label := b.graphNode(c, ns, claimNode, dataVolumeNode)
			if !seen[n.ID] {
				if len(b.g.Nodes) >= MaxNodes {
					skipped += 1 + countObjects(c)
					continue
				}
				info.Added++
			}
			add(parent, n, label)
			if depth+1 >= maxGraphDepth {
				skipped += countObjects(c)
				continue
			}
			if !expanded[n.ID] {
				expanded[n.ID] = true
				walk(n.ID, c, depth+1)
			}
		}
	}
	walk(selfID, *r.Root, 0)
	b.g.TotalObjects = len(b.g.Nodes) + skipped + unreadable
	b.note("%d objects were read from the cluster's object graph and added to what the VM's spec names; a line labelled depends on is the graph's own.", info.Added)
	b.note("The object graph is not a full list of dependencies: KubeVirt's graph does not yet cover VM snapshots, exports and migrations, and it names no node, storage class or claim state. Its answer has not been checked against a real cluster's, so its mapping onto these boxes is unproven.")
	if unreadable > 0 {
		b.note("%d objects in the cluster's object graph are in namespaces you cannot read, so they are not drawn.", unreadable)
	}
	if skipped > 0 {
		b.note("%d more objects in the cluster's object graph are not drawn: the view draws at most %d boxes, or the graph goes deeper than %d levels.", skipped, MaxNodes, maxGraphDepth)
	}
}

// namespaceReader says whether a graph node's namespace may be drawn for this
// user: the VM's own, a cluster-wide object (no namespace), any namespace for a
// full-read user, else one of the limited user's.
func (b *builder) namespaceReader(vmNS string) func(string) bool {
	allowed := map[string]bool{"": true, vmNS: true}
	for _, n := range b.s.Scope.Namespaces {
		allowed[n] = true
	}
	return func(ns string) bool { return b.s.Scope.FullRead || allowed[ns] }
}

func matchesVM(o *objectgraph.Object, ns, name string) bool {
	return o != nil && o.Kind == "VirtualMachine" && o.Namespace == ns && o.Name == name
}

func countObjects(o objectgraph.Object) int {
	n := 0
	for _, c := range o.Children {
		n += 1 + countObjects(c)
	}
	return n
}

// graphNode draws one object of the graph. An object the spec view already draws
// gets the same id, so it is one box; a kind with no table is drawn as an object
// that says its Kubernetes kind. The graph says an object exists, not what state
// it is in, so a state comes from a table or is "not known", never assumed.
func (b *builder) graphNode(o objectgraph.Object, vmNS string, claimNode, dataVolumeNode func(string) Node) (Node, string) {
	n := b.graphNodeOf(o, vmNS, claimNode, dataVolumeNode)
	if o.Optional && n.Kind != "pvc" && n.Kind != "dataVolume" {
		if n.Detail != "" {
			n.Detail += ", "
		}
		n.Detail += "optional"
	}
	return n, "depends on"
}

func (b *builder) graphNodeOf(o objectgraph.Object, vmNS string, claimNode, dataVolumeNode func(string) Node) Node {
	ns := o.Namespace
	if ns == "" {
		ns = vmNS
	}
	switch {
	case o.Kind == "PersistentVolumeClaim" && ns == vmNS:
		return claimNode(o.Name)
	case o.Kind == "DataVolume" && ns == vmNS:
		return dataVolumeNode(o.Name)
	case o.Kind == "Secret":
		return plain("secret", ns, o.Name)
	case o.Kind == "ConfigMap":
		return plain("configMap", ns, o.Name)
	case o.Kind == "ServiceAccount":
		return plain("serviceAccount", ns, o.Name)
	case o.Kind == "NetworkAttachmentDefinition":
		key := ns + "/" + o.Name
		return Node{ID: "net:" + key, Kind: "network", Label: key, Status: StatusNeutral, Link: &Link{Table: "nics", Filters: []string{filter("nad", key)}}}
	case o.Kind == "VirtualMachineInstancetype" || o.Kind == "VirtualMachineClusterInstancetype":
		return Node{ID: "instancetype:" + o.Name, Kind: "instanceType", Label: o.Name, Status: StatusNeutral, Detail: "instance type",
			Link: &Link{Table: "templates", Filters: []string{filter("name", o.Name)}}}
	case o.Kind == "VirtualMachinePreference" || o.Kind == "VirtualMachineClusterPreference":
		return Node{ID: "preference:" + o.Name, Kind: "instanceType", Label: o.Name, Status: StatusNeutral, Detail: "preference",
			Link: &Link{Table: "templates", Filters: []string{filter("name", o.Name)}}}
	}
	n := Node{ID: "obj:" + o.Kind + ":" + o.Name, Kind: "object", Label: o.Name, Status: StatusNeutral, Detail: o.Kind}
	if o.Namespace != "" {
		n.ID = "obj:" + o.Kind + ":" + o.Namespace + "/" + o.Name
		n.Label = o.Namespace + "/" + o.Name
	}
	if o.Optional {
		n.Detail += ", optional"
	}
	return n
}
