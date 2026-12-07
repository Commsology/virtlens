package health

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

const kindVM = "VirtualMachine"

// vmFacts is one VM with its running instance. Running facts come from the
// instance, configured facts from the VM.
type vmFacts struct {
	vm, vmi  snapshot.Object
	tpl      snapshot.Object // vm.spec.template.spec
	ns, name string
}

func (v vmFacts) ref() ObjectRef { return ObjectRef{Kind: kindVM, Namespace: v.ns, Name: v.name} }
func (v vmFacts) label() string  { return v.ns + "/" + v.name }
func (v vmFacts) running() bool  { return v.vmi != nil }

// up says the instance is in phase Running: it is on a node, and its metrics exist.
func (v vmFacts) up() bool       { return v.vmi.Str("status", "phase") == "Running" }
func (v vmFacts) status() string { return v.vm.Str("status", "printableStatus") }

// vmsOf lists the snapshot's VMs in namespace and name order.
func vmsOf(s *snapshot.Snapshot) []vmFacts {
	var out []vmFacts
	for _, vm := range s.VMs() {
		ns, name := vm.Str("metadata", "namespace"), vm.Str("metadata", "name")
		out = append(out, vmFacts{vm: vm, vmi: s.VMI(ns, name), tpl: vm.Map("spec", "template", "spec"), ns: ns, name: name})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].label() < out[j].label() })
	return out
}

func refs(vms []vmFacts) []ObjectRef {
	out := make([]ObjectRef, len(vms))
	for i, v := range vms {
		out[i] = v.ref()
	}
	return out
}

// names is "a, b and c", at most five of them, then "and N more".
func names(vms []vmFacts) string {
	var l []string
	for _, v := range vms {
		l = append(l, v.label())
	}
	if len(l) > 5 {
		return strings.Join(l[:5], ", ") + fmt.Sprintf(" and %d more", len(l)-5)
	}
	if len(l) > 1 {
		return strings.Join(l[:len(l)-1], ", ") + " and " + l[len(l)-1]
	}
	return strings.Join(l, "")
}

func plural(n int, one, many string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, one)
	}
	return fmt.Sprintf("%d %s", n, many)
}

// condition returns the status ("True", "False", "") of a condition and when it
// last changed. The probe time is not used: it moves on every probe.
func condition(o snapshot.Object, typ string) (status string, at time.Time, hasTime bool) {
	for _, c := range o.List("status", "conditions") {
		if c.Str("type") != typ {
			continue
		}
		if t, err := time.Parse(time.RFC3339, c.Str("lastTransitionTime")); err == nil {
			return c.Str("status"), t, true
		}
		return c.Str("status"), time.Time{}, false
	}
	return "", time.Time{}, false
}

// phaseSince is when the instance entered its present phase, from the phase
// transition list.
func phaseSince(vmi snapshot.Object) (time.Time, bool) {
	phase := vmi.Str("status", "phase")
	for _, p := range vmi.List("status", "phaseTransitionTimestamps") {
		if p.Str("phase") == phase {
			if t, err := time.Parse(time.RFC3339, p.Str("phaseTransitionTimestamp")); err == nil {
				return t, true
			}
		}
	}
	return time.Time{}, false
}

func topology(o snapshot.Object) (int64, bool) {
	if o == nil {
		return 0, false
	}
	sockets, okS := o.Int("sockets")
	cores, okC := o.Int("cores")
	threads, okT := o.Int("threads")
	if !okS && !okC && !okT {
		return 0, false
	}
	n := int64(1)
	for _, f := range []struct {
		v  int64
		ok bool
	}{{sockets, okS}, {cores, okC}, {threads, okT}} {
		if f.ok && f.v > 0 {
			n *= f.v
		}
	}
	return n, true
}

// vcpus is what runs now, else what is configured; false when neither the
// instance nor the VM's own spec says (an instance type that is not read).
func (v vmFacts) vcpus(s *snapshot.Snapshot) (int64, bool) {
	if n, ok := topology(v.vmi.Map("status", "currentCPUTopology")); ok {
		return n, true
	}
	if n, ok := topology(v.vmi.Map("spec", "domain", "cpu")); ok {
		return n, true
	}
	if n, ok := topology(v.tpl.Map("domain", "cpu")); ok {
		return n, true
	}
	if it := v.instancetype(s); it != nil {
		if n, ok := it.Int("cpu", "guest"); ok && n > 0 {
			return n, true
		}
	}
	return 0, false
}

// instancetype is the spec of the live instance type the VM names, when it is
// readable.
func (v vmFacts) instancetype(s *snapshot.Snapshot) snapshot.Object {
	ref := v.vm.Map("spec", "instancetype")
	if ref == nil {
		return nil
	}
	want := ref.Str("name")
	switch strings.ToLower(ref.Str("kind")) {
	case "virtualmachineinstancetype", "virtualmachineinstancetypes":
		for _, o := range s.Of(snapshot.ResInstancetypes) {
			if o.Str("metadata", "namespace") == v.ns && o.Str("metadata", "name") == want {
				return o.Map("spec")
			}
		}
	case "virtualmachineclusterinstancetype", "virtualmachineclusterinstancetypes", "":
		for _, o := range s.Of(snapshot.ResClusterInstancetypes) {
			if o.Str("metadata", "name") == want {
				return o.Map("spec")
			}
		}
	}
	return nil
}

// domain is the domain spec that holds: the instance's when it has its devices
// (a started instance always does, with defaults and the instance type applied
// in it), else the VM's template.
func (v vmFacts) domain() (d snapshot.Object, applied bool) {
	if v.vmi.Has("spec", "domain", "devices") {
		return v.vmi.Map("spec", "domain"), true
	}
	return v.tpl.Map("domain"), false
}

// namesAPreference says the VM names a preference, which may set what its own
// spec leaves out.
func (v vmFacts) namesAPreference() bool { return v.vm.Has("spec", "preference") }

// preference is the spec of the preference the VM names, when it can be read.
func (v vmFacts) preference(s *snapshot.Snapshot) snapshot.Object {
	ref := v.vm.Map("spec", "preference")
	if ref == nil {
		return nil
	}
	want := ref.Str("name")
	if strings.Contains(strings.ToLower(ref.Str("kind")), "cluster") || ref.Str("kind") == "" {
		for _, o := range s.Of(snapshot.ResClusterPreferences) {
			if o.Str("metadata", "name") == want {
				return o.Map("spec")
			}
		}
		return nil
	}
	for _, o := range s.Of(snapshot.ResPreferences) {
		if o.Str("metadata", "namespace") == v.ns && o.Str("metadata", "name") == want {
			return o.Map("spec")
		}
	}
	return nil
}

// refusedIn says the user may not list the resource in the namespace (or at all).
func refusedIn(s *snapshot.Snapshot, resource, ns string) bool {
	if s.IsMissing(resource) || s.Refused(resource) {
		return true
	}
	for _, r := range s.Scope.Refusals {
		if r.Resource == resource && (r.Namespace == "" || r.Namespace == ns) {
			return true
		}
	}
	return false
}

func isTrue(o snapshot.Object, key string) bool {
	b, _ := o[key].(bool)
	return b
}

type osFamily int

const (
	osUnknown osFamily = iota
	osLinux
	osWindows
)

// family says what the guest runs, from what the guest reported, else the
// annotation or preference of the VM. Unknown when none says.
func (v vmFacts) family() osFamily {
	info := v.vmi.Map("status", "guestOSInfo")
	id := strings.ToLower(info.Str("id") + " " + info.Str("name") + " " + info.Str("prettyName"))
	if strings.TrimSpace(id) != "" {
		if strings.Contains(id, "windows") {
			return osWindows
		}
		return osLinux
	}
	for _, h := range []string{
		v.vm.Str("spec", "template", "metadata", "annotations", "vm.kubevirt.io/os"),
		v.vm.Str("spec", "preference", "name"),
		v.vmi.Str("metadata", "annotations", "vm.kubevirt.io/os"),
	} {
		h = strings.ToLower(h)
		switch {
		case h == "":
		case strings.HasPrefix(h, "windows") || strings.HasPrefix(h, "win"):
			return osWindows
		default:
			return osLinux
		}
	}
	return osUnknown
}
