package demo

import "fmt"

// find returns the generated object of the resource with the namespace and name.
func (g *gen) find(group, resource, ns, name string) map[string]any {
	for _, o := range g.list(group, "", resource).Items {
		if o.Str("metadata", "namespace") == ns && o.Str("metadata", "name") == name {
			return o
		}
	}
	panic(fmt.Sprintf("demo: no %s %s/%s", resource, ns, name)) // the names below are core VMs of vmDefs
}

func sub(o map[string]any, path ...string) map[string]any {
	for _, p := range path {
		o = o[p].(map[string]any)
	}
	return o
}

// claim adds a bound claim of the size.
func (g *gen) claim(ns, name, size, class, mode string) {
	g.add("", "v1", "persistentvolumeclaims", map[string]any{
		"metadata": map[string]any{"name": name, "namespace": ns, "uid": g.uid(), "creationTimestamp": g.age(1, 100)},
		"spec": map[string]any{"accessModes": []any{"ReadWriteMany"}, "storageClassName": class, "volumeMode": mode,
			"volumeName": "pvc-" + g.uid(), "resources": map[string]any{"requests": map[string]any{"storage": size}}},
		"status": map[string]any{"phase": "Bound", "capacity": map[string]any{"storage": size}},
	})
}

// extraDisks gives a few core VMs what the Disks, CPU and Memory tables show
// beyond one root disk: a data disk and a volume hot-plugged while it ran (db-01),
// an install CD-ROM (dev-04), and pinned CPUs with huge pages (db-02). It runs
// after every VM exists and changes only those VMs.
func (g *gen) extraDisks() {
	const (
		kv    = "kubevirt.io"
		class = "ocs-storagecluster-ceph-rbd-virtualization"
	)
	vm := g.find(kv, "virtualmachines", "prod", "db-01")
	vmi := g.find(kv, "virtualmachineinstances", "prod", "db-01")
	tpl := sub(vm, "spec", "template", "spec")
	dom := sub(tpl, "domain", "devices")
	dom["disks"] = append(dom["disks"].([]any),
		map[string]any{"name": "data", "disk": map[string]any{"bus": "scsi"}, "cache": "none", "io": "native", "dedicatedIOThread": true},
		map[string]any{"name": "scratch", "disk": map[string]any{"bus": "scsi"}})
	tpl["volumes"] = append(tpl["volumes"].([]any),
		map[string]any{"name": "data", "persistentVolumeClaim": map[string]any{"claimName": "db-01-data"}},
		map[string]any{"name": "scratch", "persistentVolumeClaim": map[string]any{"claimName": "db-01-scratch", "hotpluggable": true}})
	g.claim("prod", "db-01-data", "500Gi", class, "Block")
	g.claim("prod", "db-01-scratch", "100Gi", class, "Block")
	st := sub(vmi, "status")
	st["volumeStatus"] = append(st["volumeStatus"].([]any),
		map[string]any{"name": "data", "target": "sdb", "persistentVolumeClaimInfo": map[string]any{"claimName": "db-01-data",
			"capacity": map[string]any{"storage": "500Gi"}, "accessModes": []any{"ReadWriteMany"}, "volumeMode": "Block"}},
		map[string]any{"name": "scratch", "target": "sdc", "hotplugVolume": map[string]any{"attachPodName": "hp-volume-x7k2q", "attachPodUID": g.uid()},
			"persistentVolumeClaimInfo": map[string]any{"claimName": "db-01-scratch",
				"capacity": map[string]any{"storage": "100Gi"}, "accessModes": []any{"ReadWriteMany"}, "volumeMode": "Block"}})

	cd := g.find(kv, "virtualmachines", "dev", "dev-04")
	ctpl := sub(cd, "spec", "template", "spec")
	cdev := sub(ctpl, "domain", "devices")
	cdev["disks"] = append(cdev["disks"].([]any), map[string]any{"name": "installer", "cdrom": map[string]any{"bus": "sata"}, "bootOrder": 2})
	ctpl["volumes"] = append(ctpl["volumes"].([]any), map[string]any{"name": "installer", "containerDisk": map[string]any{"image": "quay.io/containerdisks/fedora:42"}})

	pin := g.find(kv, "virtualmachines", "prod", "db-02")
	pdom := sub(pin, "spec", "template", "spec", "domain")
	cpu := pdom["cpu"].(map[string]any)
	cpu["dedicatedCpuPlacement"], cpu["isolateEmulatorThread"], cpu["model"] = true, true, "Cascadelake-Server-noTSX"
	pdom["memory"].(map[string]any)["hugepages"] = map[string]any{"pageSize": "2Mi"}
	pdom["resources"] = map[string]any{"requests": map[string]any{"cpu": "8", "memory": "64Gi"}, "limits": map[string]any{"cpu": "8", "memory": "64Gi"}}

	g.add("kubevirt.io", "v1", "kubevirts", map[string]any{
		"metadata": map[string]any{"name": "kubevirt-kubevirt-hyperconverged", "namespace": "openshift-cnv", "uid": g.uid(), "creationTimestamp": g.age(300, 400)},
		"spec":     map[string]any{"configuration": map[string]any{"cpuModel": "Cascadelake-Server-noTSX", "evictionStrategy": "LiveMigrate"}},
	})
	g.add("hco.kubevirt.io", "v1beta1", "hyperconvergeds", map[string]any{
		"metadata": map[string]any{"name": "kubevirt-hyperconverged", "namespace": "openshift-cnv", "uid": g.uid(), "creationTimestamp": g.age(300, 400)},
		"spec":     map[string]any{"higherWorkloadDensity": map[string]any{"memoryOvercommitPercentage": 150}},
	})
}

// instanceSpecs gives every instance the spec a cluster writes into it when it
// starts: the VM's CPU, memory and resources as they were, with the CPU model the
// VM chose or else the cluster default, and the memory the guest was asked for.
func (g *gen) instanceSpecs() {
	const clusterDefault = "Cascadelake-Server-noTSX"
	for _, vmi := range g.list("kubevirt.io", "", "virtualmachineinstances").Items {
		vm := g.find("kubevirt.io", "virtualmachines", vmi.Str("metadata", "namespace"), vmi.Str("metadata", "name"))
		own := sub(vm, "spec", "template", "spec", "domain")
		dom := map[string]any{}
		for _, k := range []string{"cpu", "memory", "resources"} {
			if v, ok := own[k]; ok {
				dom[k] = cloneJSON(v)
			}
		}
		cpu, _ := dom["cpu"].(map[string]any)
		if cpu == nil {
			cpu = map[string]any{}
			dom["cpu"] = cpu
		}
		if cpu["model"] == nil {
			cpu["model"] = clusterDefault
		}
		vmi["spec"] = map[string]any{"domain": dom}
		if st := sub(vmi, "status"); st["nodeName"] != nil {
			if mem, ok := st["memory"].(map[string]any); ok {
				if guest, _ := sub(own, "memory")["guest"].(string); guest != "" {
					mem["guestRequested"] = guest
				}
			}
		}
	}
}

func cloneJSON(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, e := range x {
			out[k] = cloneJSON(e)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = cloneJSON(e)
		}
		return out
	}
	return v
}
