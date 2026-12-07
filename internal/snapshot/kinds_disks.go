package snapshot

// Kind ids the Disks, CPU and Memory tables read besides VirtualMachines and
// instances.
const (
	// ResKubeVirt holds the one object whose spec sets the cluster's default CPU model.
	ResKubeVirt = "kubevirts.kubevirt.io"
	// ResHyperConverged holds the one object whose spec sets the cluster's memory
	// overcommit percentage.
	ResHyperConverged = "hyperconvergeds.hco.kubevirt.io"
)

// Like every registered kind, each is part of the full-read check: a user who
// may not list one does not share the cluster snapshot.
func init() {
	// Claims and data volumes, which the Disks table also reads, are registered once,
	// with the union of what both tickets' tables read, in kinds_storage.go.
	// Both read only in openshift-cnv, where the one object of each lives.
	Register(Kind{Group: "kubevirt.io", Version: "v1", Resource: "kubevirts", Namespaced: true,
		Namespace: "openshift-cnv", Project: projectKubeVirt})
	Register(Kind{Group: "hco.kubevirt.io", Version: "v1beta1", Resource: "hyperconvergeds", Namespaced: true,
		Namespace: "openshift-cnv", Project: projectHyperConverged})
}

// copyPaths returns an object holding only the listed paths of o, each given as
// path segments, so a stored object carries what the tables read and nothing
// else (no annotations, owner references or uids).
func copyPaths(o Object, paths ...[]string) Object {
	out := Object{}
	for _, p := range paths {
		v, ok := o.get(p)
		if !ok {
			continue
		}
		cur := map[string]any(out)
		for _, seg := range p[:len(p)-1] {
			next, _ := cur[seg].(map[string]any)
			if next == nil {
				next = map[string]any{}
				cur[seg] = next
			}
			cur = next
		}
		cur[p[len(p)-1]] = v
	}
	return out
}

// projectHyperConverged keeps the memory overcommit percentage (the Memory table), the
// rotation settings of KubeVirt's own certificates (the certificates table) and what the
// Operators table reads: the status, the versions and the conditions.
func projectHyperConverged(o Object) Object {
	paths := [][]string{{"spec", "higherWorkloadDensity", "memoryOvercommitPercentage"}}
	for _, who := range []string{"ca", "server"} {
		for _, k := range []string{"duration", "renewBefore"} {
			// v1beta1, the version read, keeps them at spec.certConfig; v1 at spec.security.certConfig.
			paths = append(paths, []string{"spec", "certConfig", who, k}, []string{"spec", "security", "certConfig", who, k})
		}
	}
	return mergeObjects(projectOperator(o), copyPaths(o, paths...))
}

// projectKubeVirt keeps the default CPU model (the CPU table), the default eviction
// strategy (the health checks) and what the Operators table reads.
func projectKubeVirt(o Object) Object {
	out := copyPaths(o, []string{"metadata", "name"}, []string{"metadata", "namespace"},
		[]string{"spec", "configuration", "cpuModel"}, []string{"spec", "configuration", "evictionStrategy"})
	// Only the resource names a VM may ask for. The selectors that find the
	// devices on a node are not read.
	permitted := map[string]any{}
	for _, kind := range []string{"pciHostDevices", "mediatedDevices", "usb"} {
		var names []any
		for _, d := range o.List("spec", "configuration", "permittedHostDevices", kind) {
			if n := d.Str("resourceName"); n != "" {
				names = append(names, map[string]any{"resourceName": n})
			}
		}
		if names != nil {
			permitted[kind] = names
		}
	}
	if len(permitted) > 0 {
		setPath(map[string]any(out), permitted, "spec", "configuration", "permittedHostDevices")
	}
	return mergeObjects(projectOperator(o), out)
}

// mergeObjects returns b's paths added to a.
func mergeObjects(a, b Object) Object {
	for k, v := range b {
		if am, ok := a[k].(map[string]any); ok {
			if bm, ok := v.(map[string]any); ok {
				a[k] = map[string]any(mergeObjects(Object(am), Object(bm)))
				continue
			}
		}
		a[k] = v
	}
	return a
}
