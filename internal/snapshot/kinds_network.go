package snapshot

// Kind ids of the network kinds the network tables read.
const (
	ResNADs  = "network-attachment-definitions.k8s.cni.cncf.io"
	ResUDNs  = "userdefinednetworks.k8s.ovn.org"
	ResCUDNs = "clusteruserdefinednetworks.k8s.ovn.org"
	ResNNCPs = "nodenetworkconfigurationpolicies.nmstate.io"
	ResNNCEs = "nodenetworkconfigurationenactments.nmstate.io"
)

// Every network kind is part of the full-read check, as every registered kind
// is. A network object holds subnets, address ranges, gateways and host
// addresses, and it has its own rights; a user who may list the VMs of every
// namespace but not these is not handed a shared snapshot that holds them. They
// read the namespaces they may see, and the kinds they cannot list show as
// refused.
//
// The enactment is read at nmstate.io/v1beta1, the version its CRD stores; the
// policy at v1.
func init() {
	Register(Kind{Group: "k8s.cni.cncf.io", Version: "v1", Resource: "network-attachment-definitions", Namespaced: true})
	Register(Kind{Group: "k8s.ovn.org", Version: "v1", Resource: "userdefinednetworks", Namespaced: true})
	Register(Kind{Group: "k8s.ovn.org", Version: "v1", Resource: "clusteruserdefinednetworks"})
	Register(Kind{Group: "nmstate.io", Version: "v1", Resource: "nodenetworkconfigurationpolicies", Project: projectPolicy})
	Register(Kind{Group: "nmstate.io", Version: "v1beta1", Resource: "nodenetworkconfigurationenactments", Project: projectEnactment})
}

func conditionsOf(o Object, keys ...string) []any {
	var out []any
	for _, c := range o.List("status", "conditions") {
		kept := map[string]any{}
		for _, k := range keys {
			if v := c.Str(k); v != "" {
				kept[k] = v
			}
		}
		out = append(out, kept)
	}
	return out
}

func nameOnlyMeta(o Object) map[string]any {
	meta := map[string]any{}
	if v := o.Str("metadata", "name"); v != "" {
		meta["name"] = v
	}
	if v := o.Str("metadata", "creationTimestamp"); v != "" {
		meta["creationTimestamp"] = v
	}
	return meta
}

// projectEnactment keeps the enactment's name, the labels that name its node and
// policy and its conditions. The desired and captured states hold every address,
// MAC and route of the node, and no table reads them.
func projectEnactment(o Object) Object {
	meta := nameOnlyMeta(o)
	if l := o.Map("metadata", "labels"); l != nil {
		labels := map[string]any{}
		for _, k := range []string{"nmstate.io/node", "nmstate.io/policy"} {
			if v, ok := l[k]; ok {
				labels[k] = v
			}
		}
		meta["labels"] = labels
	}
	out := Object{"metadata": meta}
	if c := conditionsOf(o, "type", "status", "reason", "message", "lastTransitionTime"); c != nil {
		out["status"] = map[string]any{"conditions": c}
	}
	return out
}

// projectPolicy keeps the policy's name, node selector, the name, type and state
// of each interface it sets, its OVN bridge mappings and its conditions. The
// addresses, routes and DNS servers of a policy are not read by any table.
func projectPolicy(o Object) Object {
	out := Object{"metadata": nameOnlyMeta(o)}
	spec := map[string]any{}
	if sel := o.Map("spec", "nodeSelector"); sel != nil {
		spec["nodeSelector"] = map[string]any(sel)
	}
	desired := map[string]any{}
	var ifaces []any
	for _, i := range o.List("spec", "desiredState", "interfaces") {
		kept := map[string]any{}
		for _, k := range []string{"name", "type", "state"} {
			if v := i.Str(k); v != "" {
				kept[k] = v
			}
		}
		ifaces = append(ifaces, kept)
	}
	if ifaces != nil {
		desired["interfaces"] = ifaces
	}
	var mappings []any
	for _, m := range o.List("spec", "desiredState", "ovn", "bridge-mappings") {
		kept := map[string]any{}
		for _, k := range []string{"localnet", "bridge", "state"} {
			if v := m.Str(k); v != "" {
				kept[k] = v
			}
		}
		mappings = append(mappings, kept)
	}
	if mappings != nil {
		desired["ovn"] = map[string]any{"bridge-mappings": mappings}
	}
	if len(desired) > 0 {
		spec["desiredState"] = desired
	}
	if len(spec) > 0 {
		out["spec"] = spec
	}
	if c := conditionsOf(o, "type", "status", "reason", "message", "lastTransitionTime"); c != nil {
		out["status"] = map[string]any{"conditions": c}
	}
	return out
}
