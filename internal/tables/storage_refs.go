package tables

import (
	"sort"
	"strings"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// Helpers the storage tables share: what was read, who uses a claim, and the
// shape of a few objects.

// readInScope reports whether the user could list the kind wherever they were
// read: a kind the cluster does not serve has no objects (nothing was missed),
// but a refusal anywhere, even in one namespace, may have hidden objects.
func readInScope(s *snapshot.Snapshot, id string) bool {
	if s == nil || s.IsMissing(id) {
		return true
	}
	for _, r := range s.Scope.Refusals {
		if r.Resource == id {
			return false
		}
	}
	return true
}

// readEverywhere is readInScope for a user who also read every namespace: a
// count over a kind needs both, or it understates.
func readEverywhere(s *snapshot.Snapshot, id string) bool {
	return s != nil && s.Scope.FullRead && readInScope(s, id)
}

func objKey(o snapshot.Object) string {
	return o.Str("metadata", "namespace") + "/" + o.Str("metadata", "name")
}

// boolCell is Yes or No for a JSON boolean, not known for anything else.
func boolCell(v any) Cell {
	b, ok := v.(bool)
	switch {
	case !ok:
		return nil
	case b:
		return "Yes"
	}
	return "No"
}

func strList(v any) []string {
	items, _ := v.([]any)
	var out []string
	for _, it := range items {
		if s, ok := it.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func joinOrNil(items []string) Cell {
	if len(items) == 0 {
		return nil
	}
	return strings.Join(items, ", ")
}

func sortedUnique(items []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, i := range items {
		if !seen[i] {
			seen[i] = true
			out = append(out, i)
		}
	}
	sort.Strings(out)
	return out
}

// condStatus returns the status of the condition of the type, "" when absent.
func condStatus(o snapshot.Object, typ string) string {
	for _, c := range o.List("status", "conditions") {
		if c.Str("type") == typ {
			return c.Str("status")
		}
	}
	return ""
}

// use is one VM's reference to a claim, through a volume of the VM or its instance.
type use struct {
	vm      string
	hotplug bool
}

// volumeUses adds each volume of the pod spec in o at path to uses, by namespace
// and claim. A data volume volume uses the claim of the same name.
func volumeUses(uses map[string][]use, o snapshot.Object, vm string, path ...string) {
	ns := o.Str("metadata", "namespace")
	for _, v := range o.Map(path...).List("volumes") {
		if c := v.Map("persistentVolumeClaim"); c != nil {
			hot, _ := c["hotpluggable"].(bool)
			uses[ns+"/"+c.Str("claimName")] = append(uses[ns+"/"+c.Str("claimName")], use{vm, hot})
		}
		if m := v.Map("memoryDump"); m != nil && m.Str("claimName") != "" {
			// A memory dump volume (virtctl memory-dump): the claim holds a dump.
			uses[ns+"/"+m.Str("claimName")] = append(uses[ns+"/"+m.Str("claimName")], use{vm, false})
		}
		if d := v.Map("dataVolume"); d != nil {
			hot, _ := d["hotpluggable"].(bool)
			uses[ns+"/"+d.Str("name")] = append(uses[ns+"/"+d.Str("name")], use{vm, hot})
		}
	}
}

// claimUses indexes which VMs use each claim, from the VMs' own volumes and
// data volume templates and from their running instances' volumes (a volume
// hot-plugged without persisting exists only on the instance).
func claimUses(s *snapshot.Snapshot) map[string][]use {
	uses := map[string][]use{}
	for _, vm := range s.VMs() {
		name := vm.Str("metadata", "name")
		volumeUses(uses, vm, name, "spec", "template", "spec")
		for _, t := range vm.List("spec", "dataVolumeTemplates") {
			k := vm.Str("metadata", "namespace") + "/" + t.Str("metadata", "name")
			uses[k] = append(uses[k], use{name, false})
		}
		// A requested memory dump names its claim in the status before the volume is attached.
		if c := vm.Str("status", "memoryDumpRequest", "claimName"); c != "" {
			k := vm.Str("metadata", "namespace") + "/" + c
			uses[k] = append(uses[k], use{name, false})
		}
	}
	for _, vmi := range s.VMIs() {
		volumeUses(uses, vmi, vmi.Str("metadata", "name"), "spec")
	}
	return uses
}

// usedBy names the VMs of a list of uses, sorted and without repeats.
func usedBy(us []use) []string {
	var names []string
	for _, u := range us {
		names = append(names, u.vm)
	}
	return sortedUnique(names)
}
