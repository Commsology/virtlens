package tables

import (
	"sort"
	"strings"
	"time"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// snapIndex holds the lookups the two snapshot tables share: which VM snapshot
// manages a volume snapshot, which VM owns a claim, and the contents and classes
// by name. It is built once per call of a table's Rows.
type snapIndex struct {
	s       *snapshot.Snapshot
	content map[string]snapshot.Object // VolumeSnapshotContent by name
	classes map[string]snapshot.Object
	vmSnaps map[string]snapshot.Object // VM snapshots by namespace/name
	// vmContent is a VM snapshot's content, by namespace/name.
	vmContent map[string]snapshot.Object
	// vmSnapOfContent is the name of the VM snapshot whose status names the content, by namespace/content name.
	vmSnapOfContent map[string]string
	// managedBy is the VM snapshot (namespace/name) that manages a volume snapshot (namespace/name).
	managedBy map[string]string
	// managed lists the volume snapshots of a VM snapshot, by namespace/name.
	managed map[string][]snapshot.Object
	// vmsByClaim lists the VMs that use a claim, by namespace/claim; known only to a user who reads every VM.
	vmsByClaim map[string][]string
	vmsKnown   bool
}

const ownerVMSnapshotContent = "VirtualMachineSnapshotContent"

func nsName(o snapshot.Object) string {
	return o.Str("metadata", "namespace") + "/" + o.Str("metadata", "name")
}

func newSnapIndex(s *snapshot.Snapshot) *snapIndex {
	x := &snapIndex{s: s, vmSnaps: map[string]snapshot.Object{}, content: map[string]snapshot.Object{}, classes: map[string]snapshot.Object{}, vmContent: map[string]snapshot.Object{},
		vmSnapOfContent: map[string]string{}, managedBy: map[string]string{}, managed: map[string][]snapshot.Object{}, vmsByClaim: map[string][]string{}}
	for _, c := range s.Of(snapshot.ResVolumeSnapshotContents) {
		x.content[c.Str("metadata", "name")] = c
	}
	for _, c := range s.Of(snapshot.ResVolumeSnapshotClasses) {
		x.classes[c.Str("metadata", "name")] = c
	}
	for _, c := range s.Of(snapshot.ResVMSnapshotContents) {
		x.vmContent[nsName(c)] = c
	}
	for _, v := range s.Of(snapshot.ResVMSnapshots) {
		x.vmSnaps[nsName(v)] = v
		if c := v.Str("status", "virtualMachineSnapshotContentName"); c != "" {
			x.vmSnapOfContent[v.Str("metadata", "namespace")+"/"+c] = v.Str("metadata", "name")
		}
	}
	for _, v := range s.Of(snapshot.ResVolumeSnapshots) {
		if m := x.manager(v); m != "" {
			key := v.Str("metadata", "namespace") + "/" + m
			x.managedBy[nsName(v)] = key
			x.managed[key] = append(x.managed[key], v)
		}
	}
	x.vmsKnown = s.IsMissing(snapshot.ResVMs) || (s.Scope.FullRead && !s.Refused(snapshot.ResVMs))
	for _, vm := range s.VMs() {
		ns, name := vm.Str("metadata", "namespace"), vm.Str("metadata", "name")
		for _, claim := range vmClaims(vm) {
			key := ns + "/" + claim
			if !contains(x.vmsByClaim[key], name) {
				x.vmsByClaim[key] = append(x.vmsByClaim[key], name)
			}
		}
	}
	return x
}

// vmClaims names the claims a VM's volumes use: a claim volume's claim, a data
// volume volume's data volume (CDI gives its claim the data volume's name), and
// the data volume templates, which make claims of their own names.
func vmClaims(vm snapshot.Object) []string {
	var out []string
	for _, v := range templateSpec(vm).List("volumes") {
		if n := v.Str("persistentVolumeClaim", "claimName"); n != "" {
			out = append(out, n)
		}
		if n := v.Str("dataVolume", "name"); n != "" {
			out = append(out, n)
		}
	}
	for _, t := range vm.List("spec", "dataVolumeTemplates") {
		if n := t.Str("metadata", "name"); n != "" {
			out = append(out, n)
		}
	}
	return out
}

// manager is the name of the VM snapshot that manages the volume snapshot, or "".
// KubeVirt makes a VolumeSnapshot for each volume of a VM snapshot and gives it
// the VM snapshot's content as its owner; the content also names it in its
// volume backups. Either says so.
func (x *snapIndex) manager(vs snapshot.Object) string {
	ns := vs.Str("metadata", "namespace")
	for _, r := range vs.List("metadata", "ownerReferences") {
		if r.Str("kind") != ownerVMSnapshotContent {
			continue
		}
		if c := x.vmContent[ns+"/"+r.Str("name")]; c != nil {
			if n := c.Str("spec", "virtualMachineSnapshotName"); n != "" {
				return n
			}
		}
		if n := x.vmSnapOfContent[ns+"/"+r.Str("name")]; n != "" {
			return n
		}
	}
	name := vs.Str("metadata", "name")
	for _, c := range x.sortedVMContents() {
		if c.Str("metadata", "namespace") != ns {
			continue
		}
		for _, b := range c.List("spec", "volumeBackups") {
			if b.Str("volumeSnapshotName") == name {
				if n := c.Str("spec", "virtualMachineSnapshotName"); n != "" {
					return n
				}
			}
		}
	}
	return ""
}

func (x *snapIndex) sortedVMContents() []snapshot.Object {
	var out []snapshot.Object
	for _, c := range x.vmContent {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return nsName(out[i]) < nsName(out[j]) })
	return out
}

// boundContent is the content a volume snapshot is bound to, or nil.
func (x *snapIndex) boundContent(vs snapshot.Object) snapshot.Object {
	if n := vs.Str("status", "boundVolumeSnapshotContentName"); n != "" {
		return x.content[n]
	}
	return nil
}

func policyName(v string) Cell {
	switch strings.ToLower(v) {
	case "delete":
		return "Delete"
	case "retain":
		return "Retain"
	}
	return nil
}

func readyCell(o snapshot.Object) Cell {
	ready, ok := o.Map("status")["readyToUse"].(bool)
	switch {
	case !ok:
		return nil
	case ready:
		return "Ready"
	}
	return "Not ready"
}

// quantityBytes reads a size the API gives as a quantity string (a VolumeSnapshot)
// or as whole bytes (a content). A size of 0 means the driver did not say.
func quantityBytes(o snapshot.Object, path ...string) (int64, bool) {
	if q := o.Str(path...); q != "" {
		if n, ok := parseBytes(q); ok && n > 0 {
			return n, true
		}
		return 0, false
	}
	if n, ok := o.Int(path...); ok && n > 0 {
		return n, true
	}
	return 0, false
}

func bytesCell(n int64, ok bool) Cell {
	if !ok {
		return nil
	}
	return n
}

// ageCell is the seconds from the object's creation to the moment the snapshot
// was read; not known when either time is.
func ageCell(s *snapshot.Snapshot, created string) Cell {
	t, err := time.Parse(time.RFC3339, created)
	if err != nil || s.TakenAt.IsZero() || s.TakenAt.Before(t) {
		return nil
	}
	return int64(s.TakenAt.Sub(t).Seconds())
}

func errorMessage(o snapshot.Object) Cell {
	if m := o.Str("status", "error", "message"); m != "" {
		return redactAddresses(m)
	}
	return nil
}

func joinCell(list []string) Cell {
	if len(list) == 0 {
		return nil
	}
	return strings.Join(list, ", ")
}

func uniqueNonEmpty(in []string) []string {
	set := map[string]bool{}
	for _, v := range in {
		if v != "" {
			set[v] = true
		}
	}
	return sortedSet(set)
}
