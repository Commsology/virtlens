package snapshot

import (
	"slices"
	"sync"
	"time"
)

// Kind is one kind of cluster object VirtLens reads. The registry of kinds is
// the one place a kind is described: the collector's discovery, listing and
// refusals, the full-read check and the snapshot's storage all read it. Adding
// a kind is one Register call, in an init function, plus its tests. Every
// registered kind is part of the full-read check: a user shares the cluster
// snapshot only if they may list all of it, and there is no way to opt a kind out.
type Kind struct {
	Group, Version, Resource string // Group is empty for the core group; Resource is the plural
	Namespaced               bool   // false for a cluster-scoped kind, which is listed once, never per namespace
	// Namespace, for a namespaced kind, says it is read in that one namespace for
	// every user, never cluster-wide and never per namespace of a limited user:
	// the virt-handler pods in openshift-cnv. The full-read check asks about it in
	// that namespace, and any refusal of it is a refusal of the kind.
	Namespace string
	// Name, with Namespace, says the kind is one named object read with a GET, never listed: the user needs
	// only "get" on that one object. ID() then has the name after the resource, so it differs from a list of
	// the same resource.
	Name string
	// LabelSelector, when set, is sent with every list ("key=value").
	LabelSelector string
	// Project, when set, reduces each listed object to what the tables read, so
	// a large object (a pod) is not stored whole, shown to others or captured.
	Project func(Object) Object
	// Optional says the kind is not part of the full-read check. A user who may read everything else but not this
	// kind still shares the cluster snapshot, in a group of those who also may not, whose snapshot does not read the
	// kind and shows it as refused. A user who may read it shares with others who may, so nobody is handed what
	// another's right to read it put into a snapshot. Used by the two kinds of the checkups, which a role often lacks.
	Optional bool
	// Select, when set, reduces the kind's whole list after it is read and
	// projected: events keep only the kinds and the last day the tables show, and
	// at most MaxEvents. It runs on each list and again on the merged result.
	Select func(objs []Object, now time.Time) []Object
	// Filter, when set, is the part of Select that judges one object alone (events: about a shown kind, and inside
	// the window). The collector applies it as each page arrives and counts only what it keeps, so objects the table
	// would drop never count against a cap or fill memory. It must keep exactly what Select would keep of the same
	// objects, apart from Select's own ordering and limit.
	Filter func(o Object, now time.Time) bool
}

// ID names the kind in snapshots, refusals and the missing list:
// "<plural>.<group>", or the plural alone for the core group, and "/<name>"
// for a kind that is one named object.
func (k Kind) ID() string {
	id := k.Resource
	if k.Group != "" {
		id += "." + k.Group
	}
	if k.Name != "" {
		id += "/" + k.Name
	}
	return id
}

var (
	registryMu sync.RWMutex
	registry   []Kind
)

// Register adds a kind and returns a function that removes it again (tests
// use that; init functions ignore it). Registering one id twice panics: it is a
// programming error, found at start.
func Register(k Kind) (unregister func()) {
	registryMu.Lock()
	defer registryMu.Unlock()
	for _, have := range registry {
		if have.ID() == k.ID() {
			panic("snapshot: kind registered twice: " + k.ID())
		}
	}
	registry = append(registry, k)
	return func() {
		registryMu.Lock()
		defer registryMu.Unlock()
		registry = slices.DeleteFunc(registry, func(have Kind) bool { return have.ID() == k.ID() })
	}
}

// Kinds returns the registered kinds in registration order.
func Kinds() []Kind {
	registryMu.RLock()
	defer registryMu.RUnlock()
	return slices.Clone(registry)
}

// kindByID returns the registered kind with the id.
func kindByID(id string) (Kind, bool) {
	registryMu.RLock()
	defer registryMu.RUnlock()
	for _, k := range registry {
		if k.ID() == id {
			return k, true
		}
	}
	return Kind{}, false
}

func init() {
	Register(Kind{Group: "kubevirt.io", Version: "v1", Resource: "virtualmachines", Namespaced: true})
	Register(Kind{Group: "kubevirt.io", Version: "v1", Resource: "virtualmachineinstances", Namespaced: true})
	// Nodes are cluster-wide facts, so a user who may not list them must not be
	// handed a shared snapshot another user read them into.
	Register(Kind{Version: "v1", Resource: "nodes"})
	// Pods in every namespace the user may read, each reduced by projectPod to
	// what finds virt-handler and says which claims a pod mounts.
	Register(Kind{Version: "v1", Resource: "pods", Namespaced: true, Project: projectPod})
}

// projectPod keeps a pod's namespace, name, kubevirt.io label, node, phase and
// Ready condition, the reason of any terminated container, and the claim names of its volumes (a volume keeps nothing
// else). No environment, arguments, image, address or other volume is stored.
func projectPod(o Object) Object {
	out := map[string]any{}
	for _, k := range []string{"name", "namespace"} {
		copyPath(out, o, "metadata", k)
	}
	copyKeys(out, o, []string{"metadata", "labels"}, "kubevirt.io")
	copyPath(out, o, "spec", "nodeName")
	var vols []any
	for _, v := range o.List("spec", "volumes") {
		if c := v.Str("persistentVolumeClaim", "claimName"); c != "" {
			vols = append(vols, map[string]any{"persistentVolumeClaim": map[string]any{"claimName": c}})
		}
	}
	if vols != nil {
		setPath(out, vols, "spec", "volumes")
	}
	copyPath(out, o, "status", "phase")
	var conds []any
	for _, c := range o.List("status", "conditions") {
		if c.Str("type") == "Ready" {
			conds = append(conds, map[string]any{"type": "Ready", "status": c.Str("status")})
		}
	}
	if conds != nil {
		setPath(out, conds, "status", "conditions")
	}
	// A container that was killed (OOMKilled for memory) says so in its status.
	// Only the name and the reason of a terminated state are kept.
	var terminated []any
	for _, c := range o.List("status", "containerStatuses") {
		kept := map[string]any{}
		for _, which := range []string{"state", "lastState"} {
			if r := c.Str(which, "terminated", "reason"); r != "" {
				kept[which] = map[string]any{"terminated": map[string]any{"reason": r}}
			}
		}
		if len(kept) > 0 {
			kept["name"] = c.Str("name")
			terminated = append(terminated, kept)
		}
	}
	if terminated != nil {
		setPath(out, terminated, "status", "containerStatuses")
	}
	return Object(out)
}
