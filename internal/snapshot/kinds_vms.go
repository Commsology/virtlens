package snapshot

// Kind ids the VMs table reads besides VirtualMachines and instances.
const (
	// ResInstancetypes and ResClusterInstancetypes size a VM that names an
	// instance type and sets no CPU or memory of its own.
	ResInstancetypes        = "virtualmachineinstancetypes.instancetype.kubevirt.io"
	ResClusterInstancetypes = "virtualmachineclusterinstancetypes.instancetype.kubevirt.io"
	// ResConsoles holds the one Console object, "cluster", whose status names the
	// web console's address, for the link from a VM to its console page.
	ResConsoles = "consoles.config.openshift.io"
	// ResControllerRevisions holds only the revisions KubeVirt stores of the
	// instance types in use: the exact spec a VM was given, which can differ from
	// the live instance type if that was edited since.
	ResControllerRevisions = "controllerrevisions.apps"
)

// Like every registered kind, these are part of the full-read check: a user who
// may not list one reads a snapshot of their own, where the columns that need it
// show "not known".
func init() {
	Register(Kind{Group: "instancetype.kubevirt.io", Version: "v1beta1", Resource: "virtualmachineinstancetypes", Namespaced: true})
	Register(Kind{Group: "instancetype.kubevirt.io", Version: "v1beta1", Resource: "virtualmachineclusterinstancetypes"})
	Register(Kind{Group: "config.openshift.io", Version: "v1", Resource: "consoles"})
	// Only revisions of instance types and preferences carry this label, so the
	// list leaves out the many revisions of stateful sets and daemon sets.
	Register(Kind{Group: "apps", Version: "v1", Resource: "controllerrevisions", Namespaced: true,
		LabelSelector: "instancetype.kubevirt.io/object-name", Project: projectRevision})
}

// projectRevision keeps a revision's name, namespace and labels, and the CPU and
// memory of the instance type spec it holds: all the VMs table reads.
func projectRevision(o Object) Object {
	meta := map[string]any{}
	for _, k := range []string{"name", "namespace"} {
		if v := o.Str("metadata", k); v != "" {
			meta[k] = v
		}
	}
	if l := o.Map("metadata", "labels"); l != nil {
		meta["labels"] = map[string]any(l)
	}
	spec := map[string]any{}
	for _, k := range []string{"cpu", "memory"} {
		if v := o.Map("data", "spec", k); v != nil {
			spec[k] = map[string]any(v)
		}
	}
	return Object{"metadata": meta, "data": map[string]any{"spec": spec}}
}
