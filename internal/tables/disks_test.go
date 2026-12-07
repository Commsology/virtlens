package tables_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

// kindsOf is a snapshot of the kinds the tests of the disks, CPU and memory
// tables give, by kind id, each object as JSON.
type kindsOf map[string][]string

const (
	pvcs = "persistentvolumeclaims"
	dvs  = "datavolumes.cdi.kubevirt.io"
	hco  = "hyperconvergeds.hco.kubevirt.io"
)

func snapFrom(t *testing.T, k kindsOf) *snapshot.Snapshot {
	t.Helper()
	s := &snapshot.Snapshot{Objects: map[string][]snapshot.Object{}}
	for id, items := range k {
		s.Objects[id] = objs(t, items...)
	}
	return s
}

func tableOf(t *testing.T, id string) tables.Table {
	t.Helper()
	tbl, ok := tables.Get(id)
	if !ok {
		t.Fatalf("%s table is not registered", id)
	}
	return tbl
}

// rowsOf returns the cells of every row of a table, in row order.
func rowsOf(t *testing.T, id string, s *snapshot.Snapshot) []tables.Row {
	t.Helper()
	return tableOf(t, id).Rows(s)
}

func cellsOfTable(t *testing.T, id string, s *snapshot.Snapshot) map[string]map[string]tables.Cell {
	t.Helper()
	out := map[string]map[string]tables.Cell{}
	for _, r := range rowsOf(t, id, s) {
		out[r.ID] = r.Cells
	}
	return out
}

func want(t *testing.T, label string, got map[string]tables.Cell, w map[string]tables.Cell) {
	t.Helper()
	for k, v := range w {
		if got[k] != v {
			t.Errorf("%s: %s = %#v, want %#v", label, k, got[k], v)
		}
	}
}

func columnKeys(tbl tables.Table) []string {
	var keys []string
	for _, c := range tbl.Columns {
		keys = append(keys, c.Key)
	}
	return keys
}

func visibleKeys(tbl tables.Table) []string {
	var keys []string
	for _, c := range tbl.Columns {
		if c.Default {
			keys = append(keys, c.Key)
		}
	}
	return keys
}

func TestTheDisksTableDefinesTheDataModelColumnsAndShowsTheBoldOnes(t *testing.T) {
	tbl := tableOf(t, "disks")
	if tbl.Title != "Disks" || tbl.RVSheet != "vDisk" || tbl.Needs != snapshot.ResVMs {
		t.Errorf("title %q sheet %q needs %q", tbl.Title, tbl.RVSheet, tbl.Needs)
	}
	wantKeys := []string{"vm", "namespace", "disk", "device", "bus", "cache", "io", "bootOrder", "volumeType", "pvc", "storageClass", "capacity",
		"iopsRead", "iopsWrite", "latencyRead", "latencyWrite", "throughputRead", "throughputWrite", "volumeMode", "accessModes", "hotplug", "dedicatedIOThread", "node"}
	if got := columnKeys(tbl); !reflect.DeepEqual(got, wantKeys) {
		t.Errorf("columns %v, want %v (used, from the guest file systems, is not built)", got, wantKeys)
	}
	// Bold in docs/data-model.md, plus hotplug, which the ticket asks to be flagged where it is seen.
	wantVisible := []string{"vm", "namespace", "disk", "bus", "volumeType", "pvc", "storageClass", "capacity", "iopsRead", "iopsWrite", "hotplug"}
	if got := visibleKeys(tbl); !reflect.DeepEqual(got, wantVisible) {
		t.Errorf("visible by default %v, want %v", got, wantVisible)
	}
	for _, c := range tbl.Columns {
		if c.Label == "" || c.Help == "" {
			t.Errorf("column %s has no label or help", c.Key)
		}
	}
	vm, _ := tbl.Column("vm")
	node, _ := tbl.Column("node")
	if vm.Type != tables.TypeLink || vm.LinkTable != "vms" || vm.LinkColumn != "name" ||
		node.Type != tables.TypeLink || node.LinkTable != "nodes" || node.LinkColumn != "name" {
		t.Errorf("vm %+v node %+v: VM cells link to the VMs table and node cells to the Nodes table", vm, node)
	}
	if pvc, _ := tbl.Column("pvc"); pvc.Type != tables.TypeString {
		t.Errorf("pvc is %s: it stays a plain value until the PVCs table exists", pvc.Type)
	}
}

const dbVM = `{"metadata":{"name":"db","namespace":"n"},"spec":{"template":{"spec":{"domain":{"devices":{"disks":[
  {"name":"root","disk":{"bus":"virtio"},"bootOrder":1,"cache":"none","io":"native","dedicatedIOThread":true},
  {"name":"data","disk":{"bus":"scsi"}},
  {"name":"cloudinit","disk":{"bus":"virtio"}}]}},
 "volumes":[{"name":"root","dataVolume":{"name":"db-root"}},{"name":"data","persistentVolumeClaim":{"claimName":"db-data"}},{"name":"cloudinit","cloudInitNoCloud":{}}]}}}}`

const dbVMI = `{"metadata":{"name":"db","namespace":"n"},"status":{"nodeName":"node-1","volumeStatus":[
  {"name":"root","target":"vda","persistentVolumeClaimInfo":{"claimName":"db-root","capacity":{"storage":"30Gi"},"accessModes":["ReadWriteOnce"],"volumeMode":"Filesystem"}},
  {"name":"data","target":"vdb","persistentVolumeClaimInfo":{"claimName":"db-data","capacity":{"storage":"100Gi"}}},
  {"name":"cloudinit","target":"vdc","size":1048576}]}}`

const dbPVCs = `{"metadata":{"name":"db-root","namespace":"n"},"spec":{"storageClassName":"ceph","accessModes":["ReadWriteMany","ReadWriteOnce"],"volumeMode":"Block","resources":{"requests":{"storage":"30Gi"}}},"status":{"phase":"Bound","capacity":{"storage":"32Gi"}}}`

func TestOneRowPerVolumeInTheOrderOfTheSpecWithConfiguredAndRunningFacts(t *testing.T) {
	s := snapFrom(t, kindsOf{snapshot.ResVMs: {dbVM}, snapshot.ResVMIs: {dbVMI}, pvcs: {dbPVCs,
		`{"metadata":{"name":"db-data","namespace":"n"},"spec":{"storageClassName":"local","accessModes":["ReadWriteOnce"],"volumeMode":"Filesystem","resources":{"requests":{"storage":"90Gi"}}},"status":{"phase":"Bound","capacity":{"storage":"100Gi"}}}`}})
	rows := rowsOf(t, "disks", s)
	var ids []string
	for _, r := range rows {
		ids = append(ids, r.ID)
	}
	if !reflect.DeepEqual(ids, []string{"n/db/root", "n/db/data", "n/db/cloudinit"}) {
		t.Fatalf("rows %v", ids)
	}
	by := cellsOfTable(t, "disks", s)
	want(t, "root", by["n/db/root"], map[string]tables.Cell{
		"vm": "db", "namespace": "n", "disk": "root", "device": "Disk", "bus": "virtio", "cache": "none", "io": "native", "bootOrder": int64(1),
		"volumeType": "dataVolume", "pvc": "db-root", "storageClass": "ceph", "capacity": int64(32 << 30), "volumeMode": "Block",
		"accessModes": "ReadWriteMany, ReadWriteOnce", "hotplug": "No", "dedicatedIOThread": "Yes", "node": "node-1",
	})
	want(t, "data", by["n/db/data"], map[string]tables.Cell{
		"bus": "scsi", "cache": nil, "io": nil, "bootOrder": nil, "volumeType": "persistentVolumeClaim", "pvc": "db-data", "storageClass": "local",
		"capacity": int64(100 << 30), "dedicatedIOThread": "No", "hotplug": "No",
	})
	want(t, "cloudinit", by["n/db/cloudinit"], map[string]tables.Cell{
		"volumeType": "cloudInitNoCloud", "pvc": nil, "storageClass": nil, "capacity": int64(1048576), "volumeMode": nil, "accessModes": nil,
	})
}

func TestAStoppedVMShowsItsDisksFromTheSpecAndNoRunningFacts(t *testing.T) {
	s := snapFrom(t, kindsOf{snapshot.ResVMs: {dbVM}, pvcs: {dbPVCs}})
	by := cellsOfTable(t, "disks", s)
	want(t, "root", by["n/db/root"], map[string]tables.Cell{"node": nil, "capacity": int64(32 << 30), "bus": "virtio"})
	// No instance and no claim in the snapshot: the size is not known, it is not 0.
	want(t, "data", by["n/db/data"], map[string]tables.Cell{"node": nil, "capacity": nil, "storageClass": nil})
	want(t, "cloudinit", by["n/db/cloudinit"], map[string]tables.Cell{"capacity": nil})
}

func TestACapacityIsNeverZeroWhileAClaimIsBinding(t *testing.T) {
	vm := `{"metadata":{"name":"b","namespace":"n"},"spec":{"dataVolumeTemplates":[{"metadata":{"name":"b-root"},"spec":{"storage":{"storageClassName":"tmpl","resources":{"requests":{"storage":"40Gi"}}}}}],
	  "template":{"spec":{"domain":{"devices":{"disks":[{"name":"root","disk":{"bus":"virtio"}}]}},"volumes":[{"name":"root","dataVolume":{"name":"b-root"}}]}}}}`
	for name, pvc := range map[string]string{
		"pending with no capacity": `{"metadata":{"name":"b-root","namespace":"n"},"spec":{"storageClassName":"ibmc","resources":{"requests":{"storage":"50Gi"}}},"status":{"phase":"Pending"}}`,
		"capacity reported as 0":   `{"metadata":{"name":"b-root","namespace":"n"},"spec":{"storageClassName":"ibmc","resources":{"requests":{"storage":"50Gi"}}},"status":{"phase":"Pending","capacity":{"storage":"0"}}}`,
		"capacity reported as 0Gi": `{"metadata":{"name":"b-root","namespace":"n"},"spec":{"storageClassName":"ibmc","resources":{"requests":{"storage":"50Gi"}}},"status":{"capacity":{"storage":"0Gi"}}}`,
	} {
		c := cellsOfTable(t, "disks", snapFrom(t, kindsOf{snapshot.ResVMs: {vm}, pvcs: {pvc}}))["n/b/root"]
		want(t, name, c, map[string]tables.Cell{"capacity": int64(50 << 30), "storageClass": "ibmc"})
	}
	// The claim is not created yet: the data volume template says what was asked for.
	c := cellsOfTable(t, "disks", snapFrom(t, kindsOf{snapshot.ResVMs: {vm}}))["n/b/root"]
	want(t, "no claim", c, map[string]tables.Cell{"capacity": int64(40 << 30), "storageClass": "tmpl", "pvc": "b-root"})
}

func TestTheCapacityComesFromTheClaimThenTheInstanceThenWhatWasRequested(t *testing.T) {
	vm := `{"metadata":{"name":"c","namespace":"n"},"spec":{"template":{"spec":{"domain":{"devices":{"disks":[{"name":"d","disk":{}}]}},"volumes":[{"name":"d","persistentVolumeClaim":{"claimName":"c-d"}}]}}}}`
	vmi := `{"metadata":{"name":"c","namespace":"n"},"status":{"volumeStatus":[{"name":"d","persistentVolumeClaimInfo":{"claimName":"c-d","capacity":{"storage":"20Gi"},"requests":{"storage":"20Gi"}}}]}}`
	claim := `{"metadata":{"name":"c-d","namespace":"n"},"spec":{"resources":{"requests":{"storage":"10Gi"}}},"status":{"capacity":{"storage":"25Gi"}}}`
	pending := `{"metadata":{"name":"c-d","namespace":"n"},"spec":{"resources":{"requests":{"storage":"10Gi"}}},"status":{"phase":"Pending"}}`
	for name, tc := range map[string]struct {
		k    kindsOf
		want tables.Cell
	}{
		"the claim's own status":                     {kindsOf{snapshot.ResVMs: {vm}, snapshot.ResVMIs: {vmi}, pvcs: {claim}}, int64(25 << 30)},
		"the running instance when no claim is read": {kindsOf{snapshot.ResVMs: {vm}, snapshot.ResVMIs: {vmi}}, int64(20 << 30)},
		"the instance before the request":            {kindsOf{snapshot.ResVMs: {vm}, snapshot.ResVMIs: {vmi}, pvcs: {pending}}, int64(20 << 30)},
		"the request when only the claim is read":    {kindsOf{snapshot.ResVMs: {vm}, pvcs: {pending}}, int64(10 << 30)},
		"nothing": {kindsOf{snapshot.ResVMs: {vm}}, nil},
	} {
		if got := cellsOfTable(t, "disks", snapFrom(t, tc.k))["n/c/d"]["capacity"]; got != tc.want {
			t.Errorf("%s: capacity %#v, want %#v", name, got, tc.want)
		}
	}
}

func TestAClaimThatCannotBeReadLeavesItsColumnsNotKnownAndTheRestOfTheRowIntact(t *testing.T) {
	s := snapFrom(t, kindsOf{snapshot.ResVMs: {dbVM}, snapshot.ResVMIs: {dbVMI}})
	s.Scope.Refusals = []snapshot.Refusal{{Resource: pvcs, Verb: "list", Role: "view"}}
	by := cellsOfTable(t, "disks", s)
	// The instance still says size, access modes and volume mode; the storage class lives only on the claim.
	want(t, "root", by["n/db/root"], map[string]tables.Cell{"capacity": int64(30 << 30), "storageClass": nil, "volumeMode": "Filesystem", "accessModes": "ReadWriteOnce", "pvc": "db-root", "bus": "virtio"})
}

func TestADataVolumeNamesTheClaimAndSizesAVolumeWhoseClaimIsNotThereYet(t *testing.T) {
	vm := `{"metadata":{"name":"v","namespace":"n"},"spec":{"template":{"spec":{"domain":{"devices":{"disks":[{"name":"root","disk":{"bus":"virtio"}}]}},"volumes":[{"name":"root","dataVolume":{"name":"golden"}}]}}}}`
	dv := `{"metadata":{"name":"golden","namespace":"n"},"spec":{"storage":{"storageClassName":"ceph","volumeMode":"Block","accessModes":["ReadWriteMany"],"resources":{"requests":{"storage":"20Gi"}}}},"status":{"phase":"ImportInProgress"}}`
	by := cellsOfTable(t, "disks", snapFrom(t, kindsOf{snapshot.ResVMs: {vm}, dvs: {dv}}))["n/v/root"]
	want(t, "dv", by, map[string]tables.Cell{"pvc": "golden", "capacity": int64(20 << 30), "storageClass": "ceph", "volumeMode": "Block", "accessModes": "ReadWriteMany"})
	old := `{"metadata":{"name":"golden","namespace":"n"},"spec":{"pvc":{"storageClassName":"old","resources":{"requests":{"storage":"15Gi"}}}}}`
	want(t, "dv with a pvc spec", cellsOfTable(t, "disks", snapFrom(t, kindsOf{snapshot.ResVMs: {vm}, dvs: {old}}))["n/v/root"],
		map[string]tables.Cell{"capacity": int64(15 << 30), "storageClass": "old"})
}

func TestAHotPlugVolumeIsFlaggedWhetherOrNotItWasWrittenIntoTheVM(t *testing.T) {
	vm := `{"metadata":{"name":"h","namespace":"n"},"spec":{"template":{"spec":{"domain":{"devices":{"disks":[{"name":"root","disk":{"bus":"virtio"}},{"name":"kept","disk":{"bus":"scsi"}}]}},
	  "volumes":[{"name":"root","persistentVolumeClaim":{"claimName":"h-root"}},{"name":"kept","persistentVolumeClaim":{"claimName":"h-kept","hotpluggable":true}}]}}}}`
	vmi := `{"metadata":{"name":"h","namespace":"n"},"spec":{"domain":{"devices":{"disks":[{"name":"root","disk":{"bus":"virtio"}},{"name":"kept","disk":{"bus":"scsi"}},{"name":"gone","disk":{"bus":"scsi"}}]}},
	  "volumes":[{"name":"root","persistentVolumeClaim":{"claimName":"h-root"}},{"name":"kept","persistentVolumeClaim":{"claimName":"h-kept","hotpluggable":true}},{"name":"gone","dataVolume":{"name":"h-gone","hotpluggable":true}}]},
	  "status":{"nodeName":"node-2","volumeStatus":[{"name":"root","target":"vda"},{"name":"kept","target":"sda","hotplugVolume":{"attachPodName":"hp-volume-a","attachPodUID":"u1"}},
	   {"name":"gone","target":"sdb","hotplugVolume":{"attachPodName":"hp-volume-b"},"persistentVolumeClaimInfo":{"claimName":"h-gone","capacity":{"storage":"5Gi"}}}]}}`
	by := cellsOfTable(t, "disks", snapFrom(t, kindsOf{snapshot.ResVMs: {vm}, snapshot.ResVMIs: {vmi}}))
	if len(by) != 3 {
		t.Fatalf("rows %v: a volume hot-plugged without --persist is only in the instance and must still be listed", by)
	}
	want(t, "root", by["n/h/root"], map[string]tables.Cell{"hotplug": "No"})
	want(t, "kept", by["n/h/kept"], map[string]tables.Cell{"hotplug": "Yes", "bus": "scsi"})
	want(t, "gone", by["n/h/gone"], map[string]tables.Cell{"hotplug": "Yes", "bus": "scsi", "volumeType": "dataVolume", "pvc": "h-gone", "capacity": int64(5 << 30), "node": "node-2"})
	// The instance's report alone flags it, and the VM's own flag alone does when nothing runs.
	onlyStatus := `{"metadata":{"name":"h","namespace":"n"},"status":{"volumeStatus":[{"name":"root","hotplugVolume":{}}]}}`
	plain := `{"metadata":{"name":"h","namespace":"n"},"spec":{"template":{"spec":{"volumes":[{"name":"root","persistentVolumeClaim":{"claimName":"c"}}]}}}}`
	if got := cellsOfTable(t, "disks", snapFrom(t, kindsOf{snapshot.ResVMs: {plain}, snapshot.ResVMIs: {onlyStatus}}))["n/h/root"]["hotplug"]; got != "Yes" {
		t.Errorf("hotplugVolume in the instance's status gave hotplug %v", got)
	}
	stopped := `{"metadata":{"name":"h","namespace":"n"},"spec":{"template":{"spec":{"volumes":[{"name":"root","persistentVolumeClaim":{"claimName":"c","hotpluggable":true}}]}}}}`
	if got := cellsOfTable(t, "disks", snapFrom(t, kindsOf{snapshot.ResVMs: {stopped}}))["n/h/root"]["hotplug"]; got != "Yes" {
		t.Errorf("a stopped VM with a hotpluggable volume gave hotplug %v", got)
	}
}

func TestEveryKindOfVolumeAndDeviceIsNamedAsTheSpecNamesIt(t *testing.T) {
	vm := `{"metadata":{"name":"k","namespace":"n"},"spec":{"template":{"spec":{"domain":{"devices":{"disks":[
	  {"name":"boot","cdrom":{"bus":"sata"},"bootOrder":2},{"name":"raw","lun":{"bus":"scsi"}},{"name":"scratch","disk":{"bus":"virtio"}},{"name":"img","disk":{"bus":"virtio"}}]}},
	 "volumes":[{"name":"boot","containerDisk":{"image":"quay.io/x"}},{"name":"raw","hostDisk":{"path":"/d","type":"Disk"}},
	  {"name":"scratch","emptyDisk":{"capacity":"2Gi"}},{"name":"img","containerDisk":{"image":"quay.io/y"}},
	  {"name":"cfg","configMap":{"name":"c"}},{"name":"sec","secret":{"secretName":"s"}},{"name":"sa","serviceAccount":{"serviceAccountName":"d"}},
	  {"name":"sys","sysprep":{}},{"name":"ci","cloudInitConfigDrive":{}}]}}}}`
	by := cellsOfTable(t, "disks", snapFrom(t, kindsOf{snapshot.ResVMs: {vm}}))
	for name, w := range map[string]map[string]tables.Cell{
		"boot":    {"volumeType": "containerDisk", "device": "CD-ROM", "bus": "sata", "bootOrder": int64(2), "capacity": nil, "pvc": nil},
		"raw":     {"volumeType": "hostDisk", "device": "LUN", "bus": "scsi"},
		"scratch": {"volumeType": "emptyDisk", "device": "Disk", "capacity": int64(2 << 30)},
		"img":     {"volumeType": "containerDisk"},
		"cfg":     {"volumeType": "configMap", "device": nil, "bus": nil, "dedicatedIOThread": nil},
		"sec":     {"volumeType": "secret"},
		"sa":      {"volumeType": "serviceAccount"},
		"sys":     {"volumeType": "sysprep"},
		"ci":      {"volumeType": "cloudInitConfigDrive"},
	} {
		want(t, name, by["n/k/"+name], w)
	}
}

func TestAVolumeWithNoSourceKeyHasNoType(t *testing.T) {
	vm := `{"metadata":{"name":"k","namespace":"n"},"spec":{"template":{"spec":{"volumes":[{"name":"odd"}]}}}}`
	if got := cellsOfTable(t, "disks", snapFrom(t, kindsOf{snapshot.ResVMs: {vm}}))["n/k/odd"]["volumeType"]; got != nil {
		t.Errorf("volumeType = %#v, want not known", got)
	}
}

func TestAVMWithNoVolumesHasNoDiskRows(t *testing.T) {
	vm := `{"metadata":{"name":"none","namespace":"n"},"spec":{"template":{"spec":{"domain":{}}}}}`
	if rows := rowsOf(t, "disks", snapFrom(t, kindsOf{snapshot.ResVMs: {vm}})); len(rows) != 0 {
		t.Errorf("%d rows for a VM with no volumes", len(rows))
	}
}

func TestTheDisksTableIsNotInstalledWithoutVMsAndRefusedWhenTheyCannotBeRead(t *testing.T) {
	tbl := tableOf(t, "disks")
	s := &snapshot.Snapshot{Missing: []string{snapshot.ResVMs}}
	if st := tbl.State(s); st.Kind != tables.StateNotInstalled {
		t.Errorf("state %+v", st)
	}
	s = &snapshot.Snapshot{Scope: snapshot.Scope{Refusals: []snapshot.Refusal{{Resource: snapshot.ResVMs, Verb: "list"}}}}
	if st := tbl.State(s); st.Kind != tables.StateRefused {
		t.Errorf("state %+v", st)
	}
	if rows := tbl.Rows(nil); len(rows) != 0 {
		t.Errorf("rows of a nil snapshot: %v", rows)
	}
}

func TestTheDisksTableIsPartialAndNamesTheRefusalWhenClaimsOrDataVolumesCannotBeRead(t *testing.T) {
	tbl := tableOf(t, "disks")
	s := snapFrom(t, kindsOf{snapshot.ResVMs: {dbVM}, snapshot.ResVMIs: {dbVMI}})
	if st := tbl.State(s); st.Kind != tables.StateOK {
		t.Fatalf("nothing refused, state %+v", st)
	}
	s.Scope.Refusals = []snapshot.Refusal{{Resource: pvcs, Verb: "list", Role: "view"}}
	st := tbl.State(s)
	if st.Kind != "partial" || !strings.Contains(st.Message, pvcs) || !strings.Contains(st.Message, "requested") {
		t.Errorf("state %+v: want partial, naming %s and what is shown instead", st, pvcs)
	}
	if rows := tbl.Rows(s); len(rows) != 3 {
		t.Errorf("a partial table still has its rows, got %d", len(rows))
	}
	s.Scope.Refusals = append(s.Scope.Refusals, snapshot.Refusal{Resource: dvs, Verb: "list"})
	if st := tbl.State(s); st.Kind != "partial" || !strings.Contains(st.Message, pvcs) || !strings.Contains(st.Message, dvs) {
		t.Errorf("state %+v: want both refusals named", st)
	}
	// The VMs themselves refused is a refusal of the table, not a partial one.
	s.Scope.Refusals = append(s.Scope.Refusals, snapshot.Refusal{Resource: snapshot.ResVMs, Verb: "list"})
	if st := tbl.State(s); st.Kind != tables.StateRefused {
		t.Errorf("state %+v", st)
	}
	if c, _ := tbl.Column("capacity"); !strings.Contains(c.Help, "cannot be read") || !strings.Contains(c.Help, "requested") {
		t.Errorf("capacity help %q must say what is shown when claims cannot be read", c.Help)
	}
}
