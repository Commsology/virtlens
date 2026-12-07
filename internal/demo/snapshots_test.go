package demo_test

import (
	"testing"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

const (
	vsID   = "volumesnapshots.snapshot.storage.k8s.io"
	vscID  = "volumesnapshotcontents.snapshot.storage.k8s.io"
	vmsID  = "virtualmachinesnapshots.snapshot.kubevirt.io"
	vmscID = "virtualmachinesnapshotcontents.snapshot.kubevirt.io"
	clsID  = "volumesnapshotclasses.snapshot.storage.k8s.io"
)

func byKey(s *snapshot.Snapshot, id string) map[string]snapshot.Object {
	out := map[string]snapshot.Object{}
	for _, o := range s.Of(id) {
		out[o.Str("metadata", "namespace")+"/"+o.Str("metadata", "name")] = o
	}
	return out
}

func TestTheDemosSnapshotObjectsPointAtEachOther(t *testing.T) {
	s := demo.Generate(demo.DefaultSeed)
	vs, vsc, vms, vmsc, cls := byKey(s, vsID), byKey(s, vscID), byKey(s, vmsID), byKey(s, vmscID), byKey(s, clsID)
	if len(vs) == 0 || len(vsc) == 0 || len(vms) == 0 || len(vmsc) == 0 || len(cls) == 0 {
		t.Fatalf("a snapshot kind is empty: %d %d %d %d %d", len(vs), len(vsc), len(vms), len(vmsc), len(cls))
	}
	for id, o := range vs {
		bound := o.Str("status", "boundVolumeSnapshotContentName")
		if bound == "" {
			continue
		}
		c := vsc["/"+bound]
		if c == nil {
			t.Errorf("VolumeSnapshot %s is bound to %s, which is not a content of the demo", id, bound)
			continue
		}
		if ref := c.Str("spec", "volumeSnapshotRef", "namespace") + "/" + c.Str("spec", "volumeSnapshotRef", "name"); ref != id {
			t.Errorf("content %s refers to %s, but %s is bound to it", bound, ref, id)
		}
		if class := o.Str("spec", "volumeSnapshotClassName"); class != "" && cls["/"+class] == nil {
			t.Errorf("VolumeSnapshot %s names the class %s, which the demo does not have", id, class)
		}
		for _, r := range o.List("metadata", "ownerReferences") {
			if vmsc[o.Str("metadata", "namespace")+"/"+r.Str("name")] == nil {
				t.Errorf("VolumeSnapshot %s is owned by %s, which is not a VM snapshot content of the demo", id, r.Str("name"))
			}
		}
	}
	for id, o := range vms {
		if o.Str("status", "phase") != "Succeeded" {
			continue
		}
		c := vmsc[o.Str("metadata", "namespace")+"/"+o.Str("status", "virtualMachineSnapshotContentName")]
		if c == nil {
			t.Errorf("VM snapshot %s names no content of the demo", id)
			continue
		}
		for _, b := range c.List("spec", "volumeBackups") {
			if vs[c.Str("metadata", "namespace")+"/"+b.Str("volumeSnapshotName")] == nil {
				t.Errorf("content of %s names the volume snapshot %s, which the demo does not have", id, b.Str("volumeSnapshotName"))
			}
		}
	}
}

func TestTheDemoShowsSnapshotsOfEveryKindAndStateTheTablesHave(t *testing.T) {
	s := demo.Generate(demo.DefaultSeed)
	snaps, _ := tables.Get("snapshots")
	got := map[string]map[string]bool{"kind": {}, "ready": {}, "deletionPolicy": {}, "indications": {}}
	managed, unmanaged, withError := 0, 0, 0
	for _, r := range snaps.Rows(s) {
		for k, seen := range got {
			if v, ok := r.Cells[k].(string); ok {
				seen[v] = true
			}
		}
		if r.Cells["kind"] == "VolumeSnapshot" {
			if r.Cells["vmSnapshot"] != nil {
				managed++
			} else {
				unmanaged++
			}
		}
		if r.Cells["error"] != nil {
			withError++
		}
	}
	for k, want := range map[string][]string{"kind": {"VMSnapshot", "VolumeSnapshot"}, "ready": {"Ready", "Not ready"}, "deletionPolicy": {"Delete", "Retain"}, "indications": {"Online, NoGuestAgent"}} {
		for _, w := range want {
			if !got[k][w] {
				t.Errorf("no row of the demo has %s %q; has %v", k, w, got[k])
			}
		}
	}
	if managed == 0 || unmanaged == 0 || withError == 0 {
		t.Errorf("volume snapshots a VM snapshot manages %d, made by hand %d, rows with an error %d", managed, unmanaged, withError)
	}
}

func TestTheDemoHasOrphanedContentsOfBothPoliciesOnMoreThanOneDriverAndNamespace(t *testing.T) {
	s := demo.Generate(demo.DefaultSeed)
	tbl, _ := tables.Get("snapshotContents")
	rows := tbl.Rows(s)
	if len(rows) < 5 {
		t.Fatalf("%d orphaned contents", len(rows))
	}
	seen := map[string]map[string]bool{"freesSpace": {}, "driver": {}, "sourceNamespace": {}, "class": {}}
	noSize := 0
	for _, r := range rows {
		for k, set := range seen {
			if v, ok := r.Cells[k].(string); ok {
				set[v] = true
			}
		}
		if r.Cells["size"] == nil {
			noSize++
		}
	}
	if !seen["freesSpace"]["Yes"] || !seen["freesSpace"]["No"] || len(seen["driver"]) < 2 || len(seen["sourceNamespace"]) < 3 || len(seen["class"]) < 2 || noSize == 0 {
		t.Errorf("the orphans cover too little: %v, %d without a size", seen, noSize)
	}
	// Every bound content is not an orphan: the contents the VolumeSnapshots hold are not in the table.
	if n := len(s.Of(vscID)); len(rows) >= n {
		t.Errorf("%d of %d contents are orphans: the bound ones are missing", len(rows), n)
	}
}

func TestTheDemoHasContentsThatAreWaitingBeingDeletedAndInUseAsWellAsOrphans(t *testing.T) {
	s := demo.Generate(demo.DefaultSeed)
	tbl, _ := tables.Get("snapshotContents")
	status := map[string]int{}
	snaps := map[string]bool{}
	for _, r := range tbl.Rows(s) {
		status[r.Cells["status"].(string)]++
		snaps[r.Cells["snapshot"].(string)] = true
	}
	if status["Orphan"] < 5 || status["Waiting to be bound"] != 1 || status["Being deleted"] != 1 || status["Not known"] != 0 {
		t.Errorf("statuses %v", status)
	}
	for _, inUse := range []string{"prod/vmsnapshot-recreating-volume-rootdisk", "data/etl-group-member-1", "data/etl-group-member-2"} {
		if snaps[inUse] {
			t.Errorf("%s is in use (a VM snapshot is making it, or a group snapshot holds it) and is not listed", inUse)
		}
	}
	for _, id := range []string{
		"volumegroupsnapshots.groupsnapshot.storage.k8s.io", "volumegroupsnapshotcontents.groupsnapshot.storage.k8s.io",
		"volumegroupsnapshots.groupsnapshot.storage.openshift.io", "volumegroupsnapshotcontents.groupsnapshot.storage.openshift.io",
	} {
		if len(s.Of(id)) == 0 {
			t.Errorf("no %s in the demo", id)
		}
	}
}
