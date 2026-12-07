package tables

import (
	"sort"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// The Disks, CPU and Memory tables read the same VM spec in three ways. The
// helpers here say, once, where a setting comes from: the running instance's
// spec when it has one (that is what the guest was started with, instance type
// and preference already applied), else the VM's template with the instance
// type the VM names.

// applied is true when the running instance carries its own domain spec, so
// whatever the VM says now or its instance type says is not needed to know what
// the instance was started with.
func (v vmView) applied() bool { return v.vmi.Has("spec", "domain") }

// settled is true when what the instance type would add is known: the instance
// carries it, the instance type was read, or the VM names none. A VM that names
// an instance type nobody could read has settings no table may call "No".
func (v vmView) settled() bool {
	return v.applied() || v.it != nil || !v.vm.Has("spec", "instancetype")
}

// domainPart is the part of the domain spec at key ("cpu", "memory", "resources")
// that holds, and the instance type's part of the same name when the VM's own
// template is what is read (an instance's spec has it applied already).
func (v vmView) domainPart(key string) (own, fromType snapshot.Object) {
	if v.applied() {
		return v.vmi.Map("spec", "domain", key), nil
	}
	return v.tpl.Map("domain", key), v.it.Map(key)
}

// bytesOf reads a byte quantity that is a positive number.
func bytesOf(q string) (int64, bool) {
	n, ok := parseBytes(q)
	return n, ok && n > 0
}

// firstBytes is the first of the quantities that is a positive number of bytes.
func firstBytes(qs ...string) Cell {
	for _, q := range qs {
		if n, ok := bytesOf(q); ok {
			return n
		}
	}
	return nil
}

// flagCell is Yes when a setting is on, No when every place the setting could
// come from is known and none turns it on, and not known otherwise.
func flagCell(known, on bool) Cell {
	switch {
	case on:
		return "Yes"
	case known:
		return "No"
	}
	return nil
}

func isTrue(o snapshot.Object, key string) bool {
	b, _ := o[key].(bool)
	return b
}

// sortedVMs returns the snapshot's VMs in namespace and name order, so rows that
// come several to a VM keep a stable order.
func sortedVMs(s *snapshot.Snapshot) []snapshot.Object {
	vms := append([]snapshot.Object(nil), s.VMs()...)
	sort.SliceStable(vms, func(i, j int) bool {
		a, b := vms[i], vms[j]
		an, bn := a.Str("metadata", "namespace"), b.Str("metadata", "namespace")
		if an != bn {
			return an < bn
		}
		return a.Str("metadata", "name") < b.Str("metadata", "name")
	})
	return vms
}
