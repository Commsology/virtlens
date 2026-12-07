package demo

import (
	"fmt"
	"sort"

	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

const cloneNamespaces = 40

// BundleWithVMs is the demo bundle grown to n VMs, to test views at the size of
// a large estate. The demo's own VMs stay as they are; the rest are copies of
// one running demo VM with its instance, claim and data volume, named vm-0001
// and so on, spread over the namespaces ns-00 to ns-39, the six nodes and the
// storage classes in turn. One in six is stopped, as in the demo. There are no
// random numbers, so the same n gives the same bundle.
func BundleWithVMs(seed int64, n int) *fixtures.Bundle {
	return BundleWithVMsIn(seed, n, cloneNamespaces)
}

// BundleWithVMsIn is BundleWithVMs with the copies spread over the given number
// of namespaces, so one namespace can be made to hold a thousand VMs.
func BundleWithVMsIn(seed int64, n, namespaces int) *fixtures.Bundle {
	b := Bundle(seed)
	have := map[string]*fixtures.List{}
	for i := range b.Lists {
		have[b.Lists[i].ID()] = &b.Lists[i]
	}
	vms, vmis, pvcs, dvs := have[snapshot.ResVMs], have[snapshot.ResVMIs], have[snapshot.ResPVCs], have[snapshot.ResDataVolumes]
	tpl := templateVM(vms.Items, vmis.Items, pvcs.Items, dvs.Items)
	for i := 0; len(vms.Items) < n; i++ {
		clone(tpl, i, namespaces, vms, vmis, pvcs, dvs)
	}
	for _, l := range []*fixtures.List{vms, vmis, pvcs, dvs} {
		sort.SliceStable(l.Items, func(a, c int) bool {
			return l.Items[a].Str("metadata", "namespace")+"/"+l.Items[a].Str("metadata", "name") <
				l.Items[c].Str("metadata", "namespace")+"/"+l.Items[c].Str("metadata", "name")
		})
	}
	b.Subresources = guestAnswers(b.Lists)
	return b
}

type vmTemplate struct{ vm, vmi, pvc, dv snapshot.Object }

// templateVM finds a running VM that has an instance, a claim and a data volume.
func templateVM(vms, vmis, pvcs, dvs []snapshot.Object) vmTemplate {
	find := func(items []snapshot.Object, ns, name string) snapshot.Object {
		for _, o := range items {
			if o.Str("metadata", "namespace") == ns && o.Str("metadata", "name") == name {
				return o
			}
		}
		return nil
	}
	for _, vm := range vms {
		ns, name := vm.Str("metadata", "namespace"), vm.Str("metadata", "name")
		vmi, pvc, dv := find(vmis, ns, name), find(pvcs, ns, name+"-rootdisk"), find(dvs, ns, name+"-rootdisk")
		if vmi != nil && pvc != nil && dv != nil && vmi.Str("status", "nodeName") != "" && vm.Str("status", "printableStatus") == "Running" {
			return vmTemplate{cloneObject(vm), cloneObject(vmi), cloneObject(pvc), cloneObject(dv)}
		}
	}
	panic("demo: no running VM with an instance, claim and data volume to copy")
}

func clone(t vmTemplate, i, namespaces int, vms, vmis, pvcs, dvs *fixtures.List) {
	ns, name := fmt.Sprintf("ns-%02d", i%namespaces), fmt.Sprintf("vm-%04d", i+1)
	claim := name + "-rootdisk"
	class := storageClasses[i%len(storageClasses)]
	node := fmt.Sprintf("node-%d", i%nodeCount+1)
	uid := func(kind string) string { return fmt.Sprintf("%s-%04d-%s", kind, i+1, "0000-0000-000000000000") }
	rename := func(o snapshot.Object, n string) snapshot.Object {
		o = cloneObject(o)
		o.Map("metadata")["name"], o.Map("metadata")["namespace"] = n, ns
		return o
	}

	vm := rename(t.vm, name)
	vm.Map("metadata")["uid"] = uid("vm")
	spec := vm.Map("spec")
	for _, d := range spec["dataVolumeTemplates"].([]any) {
		d.(map[string]any)["metadata"].(map[string]any)["name"] = claim
	}
	for _, v := range spec["template"].(map[string]any)["spec"].(map[string]any)["volumes"].([]any) {
		if dv, ok := v.(map[string]any)["dataVolume"].(map[string]any); ok {
			dv["name"] = claim
		}
		if p, ok := v.(map[string]any)["persistentVolumeClaim"].(map[string]any); ok {
			p["claimName"] = claim
		}
	}
	running := i%6 != 5
	if !running {
		spec["runStrategy"] = "Halted"
		vm.Map("status")["printableStatus"] = "Stopped"
		vm.Map("status")["ready"] = false
		vm.Map("status")["created"] = false
	}
	vms.Items = append(vms.Items, vm)

	if running {
		vmi := rename(t.vmi, name)
		vmi.Map("metadata")["uid"] = uid("vmi")
		st := vmi.Map("status")
		st["nodeName"] = node
		for _, v := range vmi.List("status", "volumeStatus") {
			if info := v.Map("persistentVolumeClaimInfo"); info != nil {
				info["claimName"] = claim
			}
		}
		for _, ifc := range vmi.List("status", "interfaces") {
			ip := fmt.Sprintf("10.%d.%d.%d", 127+i%nodeCount, 100+i/250, 2+i%250)
			ifc["ipAddress"], ifc["ipAddresses"] = ip, []any{ip}
		}
		vmis.Items = append(vmis.Items, vmi)
	}

	pvc := rename(t.pvc, claim)
	pvc.Map("metadata")["uid"] = uid("pvc")
	pvc.Map("spec")["storageClassName"] = class
	pvc.Map("spec")["volumeName"] = "pvc-" + uid("pv")
	pvcs.Items = append(pvcs.Items, pvc)

	dv := rename(t.dv, claim)
	dv.Map("metadata")["uid"] = uid("dv")
	dv.Map("spec").Map("storage")["storageClassName"] = class
	dvs.Items = append(dvs.Items, dv)
}
