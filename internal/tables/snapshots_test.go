package tables_test

import (
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

// Kind ids written out, so a test does not depend on the constants it tests.
const (
	idVS      = "volumesnapshots.snapshot.storage.k8s.io"
	idVSC     = "volumesnapshotcontents.snapshot.storage.k8s.io"
	idVSClass = "volumesnapshotclasses.snapshot.storage.k8s.io"
	idVMSnap  = "virtualmachinesnapshots.snapshot.kubevirt.io"
	idVMSC    = "virtualmachinesnapshotcontents.snapshot.kubevirt.io"
	idVGC     = "volumegroupsnapshotcontents.groupsnapshot.storage.k8s.io"
	idVGCOS   = "volumegroupsnapshotcontents.groupsnapshot.storage.openshift.io"
)

type snapSnap struct {
	vs, vsc, classes, vmSnaps, vmContents, vms []string
	groupContents, groupContentsOS             []string
	scope                                      snapshot.Scope
	missing                                    []string
	takenAt                                    time.Time
}

func (n snapSnap) snapshot(t *testing.T) *snapshot.Snapshot {
	t.Helper()
	sc := n.scope
	if sc.Namespaces == nil && !sc.FullRead && len(sc.Refusals) == 0 {
		sc.FullRead = true
	}
	return &snapshot.Snapshot{Scope: sc, Missing: n.missing, TakenAt: n.takenAt, Objects: map[string][]snapshot.Object{
		idVS: objs(t, n.vs...), idVSC: objs(t, n.vsc...), idVSClass: objs(t, n.classes...),
		idVMSnap: objs(t, n.vmSnaps...), idVMSC: objs(t, n.vmContents...), idVMs: objs(t, n.vms...),
		idVGC: objs(t, n.groupContents...), idVGCOS: objs(t, n.groupContentsOS...),
	}}
}

func (n snapSnap) rows(t *testing.T, table string) map[string]map[string]tables.Cell {
	t.Helper()
	out := map[string]map[string]tables.Cell{}
	for _, r := range netTable(t, table).Rows(n.snapshot(t)) {
		out[r.ID] = r.Cells
	}
	return out
}

func vsObj(ns, name, extraMeta, spec, status string) string {
	return `{"metadata":{"name":"` + name + `","namespace":"` + ns + `","creationTimestamp":"2026-11-18T01:00:00Z"` + extraMeta + `},"spec":` + spec + `,"status":` + status + `}`
}

func vscObj(name, spec, status string) string {
	return `{"metadata":{"name":"` + name + `","creationTimestamp":"2026-11-10T01:00:00Z"},"spec":` + spec + `,"status":` + status + `}`
}

func TestAVolumeSnapshotIsARowWithItsReadinessSizeSourceClassAndPolicy(t *testing.T) {
	rows := snapSnap{
		takenAt: time.Date(2026, 11, 19, 1, 0, 0, 0, time.UTC),
		vs: []string{vsObj("team", "db-snap", "", `{"source":{"persistentVolumeClaimName":"db-data"},"volumeSnapshotClassName":"rbd"}`,
			`{"boundVolumeSnapshotContentName":"snapcontent-1","readyToUse":true,"restoreSize":"80Gi"}`)},
		vsc: []string{vscObj("snapcontent-1", `{"deletionPolicy":"Retain","driver":"rbd.csi","volumeSnapshotClassName":"rbd","volumeSnapshotRef":{"name":"db-snap","namespace":"team"}}`, `{"snapshotHandle":"h-1"}`)},
	}.rows(t, "snapshots")
	got := rows["VolumeSnapshot/team/db-snap"]
	for k, want := range map[string]tables.Cell{
		"name": "db-snap", "namespace": "team", "kind": "VolumeSnapshot", "ready": "Ready", "size": int64(80 << 30), "sourcePVC": "db-data",
		"snapshotClass": "rbd", "deletionPolicy": "Retain", "content": "snapcontent-1", "age": int64(86400 + 0), "created": "2026-11-18T01:00:00Z",
		"error": nil, "indications": nil, "vmSnapshot": nil,
	} {
		if got[k] != want {
			t.Errorf("%s = %#v, want %#v", k, got[k], want)
		}
	}
}

func TestAMissingStateIsNotKnownNotNotReadyNorZero(t *testing.T) {
	rows := snapSnap{vs: []string{
		vsObj("team", "pending", "", `{"source":{"persistentVolumeClaimName":"x"}}`, `{}`),
		vsObj("team", "unsized", "", `{"source":{"persistentVolumeClaimName":"x"}}`, `{"readyToUse":false,"restoreSize":"0"}`),
	}}.rows(t, "snapshots")
	if c := rows["VolumeSnapshot/team/pending"]; c["ready"] != nil || c["size"] != nil || c["snapshotClass"] != nil || c["deletionPolicy"] != nil || c["age"] != nil {
		t.Errorf("a snapshot with nothing known: %v", c)
	}
	if c := rows["VolumeSnapshot/team/unsized"]; c["ready"] != "Not ready" || c["size"] != nil {
		t.Errorf("readyToUse false is Not ready and a size of 0 is not known: %v", c)
	}
}

func TestTheClassAndPolicyAreFoundFromTheContentOrTheClassWhenTheSpecDoesNotSayThem(t *testing.T) {
	rows := snapSnap{
		vs: []string{
			vsObj("team", "defaulted", "", `{"source":{"persistentVolumeClaimName":"x"}}`, `{"boundVolumeSnapshotContentName":"snapcontent-d","readyToUse":true}`),
			vsObj("team", "by-class", "", `{"source":{"persistentVolumeClaimName":"x"},"volumeSnapshotClassName":"keep-class"}`, `{}`),
			vsObj("team", "no-class-known", "", `{"source":{"persistentVolumeClaimName":"x"},"volumeSnapshotClassName":"gone-class"}`, `{}`),
		},
		vsc:     []string{vscObj("snapcontent-d", `{"deletionPolicy":"Delete","driver":"d","volumeSnapshotClassName":"default-class","volumeSnapshotRef":{"name":"defaulted","namespace":"team"}}`, `{"restoreSize":1073741824}`)},
		classes: []string{`{"metadata":{"name":"keep-class"},"driver":"d","deletionPolicy":"Retain"}`},
	}.rows(t, "snapshots")
	if c := rows["VolumeSnapshot/team/defaulted"]; c["snapshotClass"] != "default-class" || c["deletionPolicy"] != "Delete" || c["size"] != int64(1<<30) {
		t.Errorf("from the content: class %v, policy %v, size %v", c["snapshotClass"], c["deletionPolicy"], c["size"])
	}
	if c := rows["VolumeSnapshot/team/by-class"]; c["snapshotClass"] != "keep-class" || c["deletionPolicy"] != "Retain" {
		t.Errorf("from the class: %v, %v", c["snapshotClass"], c["deletionPolicy"])
	}
	if c := rows["VolumeSnapshot/team/no-class-known"]; c["snapshotClass"] != "gone-class" || c["deletionPolicy"] != nil {
		t.Errorf("a class that is not in the cluster gives no policy: %v, %v", c["snapshotClass"], c["deletionPolicy"])
	}
}

const (
	vmSnapJSON = `{"metadata":{"name":"nightly","namespace":"team","creationTimestamp":"2026-11-18T01:00:00Z"},
	 "spec":{"source":{"apiGroup":"kubevirt.io","kind":"VirtualMachine","name":"db-01"},"deletionPolicy":"retain"},
	 "status":{"phase":"Succeeded","readyToUse":true,"indications":["Online","NoGuestAgent"],"virtualMachineSnapshotContentName":"vmsnapshot-content-1"}}`
	vmContentJSON = `{"metadata":{"name":"vmsnapshot-content-1","namespace":"team"},"spec":{"virtualMachineSnapshotName":"nightly",
	 "volumeBackups":[{"volumeName":"rootdisk","persistentVolumeClaim":{"metadata":{"name":"db-root"}},"volumeSnapshotName":"vmsnapshot-1-volume-rootdisk"},
	                  {"volumeName":"data","persistentVolumeClaim":{"metadata":{"name":"db-data"}},"volumeSnapshotName":"vmsnapshot-1-volume-data"}]}}`
	ownedBy = `,"ownerReferences":[{"kind":"VirtualMachineSnapshotContent","name":"vmsnapshot-content-1"}]`
)

func managedPair() snapSnap {
	return snapSnap{
		vmSnaps: []string{vmSnapJSON}, vmContents: []string{vmContentJSON},
		vs: []string{
			vsObj("team", "vmsnapshot-1-volume-rootdisk", ownedBy, `{"source":{"persistentVolumeClaimName":"db-root"},"volumeSnapshotClassName":"rbd"}`,
				`{"boundVolumeSnapshotContentName":"snapcontent-r","readyToUse":true,"restoreSize":"50Gi"}`),
			vsObj("team", "vmsnapshot-1-volume-data", ownedBy, `{"source":{"persistentVolumeClaimName":"db-data"},"volumeSnapshotClassName":"rbd"}`,
				`{"boundVolumeSnapshotContentName":"snapcontent-d","readyToUse":true,"restoreSize":"30Gi"}`),
			vsObj("team", "by-hand", "", `{"source":{"persistentVolumeClaimName":"db-data"},"volumeSnapshotClassName":"rbd"}`, `{"readyToUse":true,"restoreSize":"30Gi"}`),
		},
		vms: []string{`{"metadata":{"name":"db-01","namespace":"team"},"spec":{"template":{"spec":{"volumes":[
		  {"name":"rootdisk","persistentVolumeClaim":{"claimName":"db-root"}},{"name":"data","dataVolume":{"name":"db-data"}}]}}}}`},
	}
}

func TestAVMSnapshotIsARowWithItsVMReadinessIndicationsAndTheClaimsItCopies(t *testing.T) {
	got := managedPair().rows(t, "snapshots")["VMSnapshot/team/nightly"]
	for k, want := range map[string]tables.Cell{
		"kind": "VMSnapshot", "vm": "db-01", "ready": "Ready", "phase": "Succeeded", "indications": "Online, NoGuestAgent", "deletionPolicy": "Retain",
		"sourcePVC": "db-data, db-root", "snapshotClass": "rbd", "size": int64(80 << 30), "vmSnapshot": nil, "error": nil,
	} {
		if got[k] != want {
			t.Errorf("%s = %#v, want %#v", k, got[k], want)
		}
	}
}

func TestAVMSnapshotsSizeIsNotKnownWhenOneOfItsVolumeSnapshotsHasNoSize(t *testing.T) {
	s := managedPair()
	s.vs[1] = vsObj("team", "vmsnapshot-1-volume-data", ownedBy, `{"source":{"persistentVolumeClaimName":"db-data"}}`, `{"readyToUse":false}`)
	if got := s.rows(t, "snapshots")["VMSnapshot/team/nightly"]["size"]; got != nil {
		t.Errorf("size %v: half of 80 GiB is not the VM snapshot's size", got)
	}
}

func TestAVolumeSnapshotAVMSnapshotManagesLinksToItAndTakesItsVM(t *testing.T) {
	rows := managedPair().rows(t, "snapshots")
	for _, id := range []string{"VolumeSnapshot/team/vmsnapshot-1-volume-rootdisk", "VolumeSnapshot/team/vmsnapshot-1-volume-data"} {
		if c := rows[id]; c["vmSnapshot"] != "nightly" || c["vm"] != "db-01" {
			t.Errorf("%s: vmSnapshot %v, vm %v", id, c["vmSnapshot"], c["vm"])
		}
	}
	// By hand: nothing manages it, so the VM is the one that uses the claim it was taken of.
	if c := rows["VolumeSnapshot/team/by-hand"]; c["vmSnapshot"] != nil || c["vm"] != "db-01" {
		t.Errorf("by-hand: vmSnapshot %v, vm %v", c["vmSnapshot"], c["vm"])
	}
	tbl := netTable(t, "snapshots")
	if c, _ := tbl.Column("vmSnapshot"); c.Type != tables.TypeLink || c.LinkTable != "snapshots" || c.LinkColumn != "name" {
		t.Errorf("the vmSnapshot column %+v must link to the snapshots table by name", c)
	}
	if c, _ := tbl.Column("vm"); c.Type != tables.TypeLink || c.LinkTable != "vms" {
		t.Errorf("the vm column %+v must link to the VMs table", c)
	}
}

func TestTheManagingVMSnapshotIsFoundFromTheContentsVolumeBackupsWhenThereIsNoOwnerReference(t *testing.T) {
	s := managedPair()
	s.vs[0] = vsObj("team", "vmsnapshot-1-volume-rootdisk", "", `{"source":{"persistentVolumeClaimName":"db-root"}}`, `{"readyToUse":true}`)
	if got := s.rows(t, "snapshots")["VolumeSnapshot/team/vmsnapshot-1-volume-rootdisk"]["vmSnapshot"]; got != "nightly" {
		t.Errorf("vmSnapshot %v", got)
	}
}

func TestTheOwningVMOfAnUnmanagedSnapshotIsNotKnownWhenTheVMsCannotAllBeReadOrTwoUseTheClaim(t *testing.T) {
	limited := managedPair()
	limited.scope = snapshot.Scope{Namespaces: []string{"team"}}
	if got := limited.rows(t, "snapshots")["VolumeSnapshot/team/by-hand"]["vm"]; got != nil {
		t.Errorf("a limited user's view of the VMs gave %v", got)
	}
	shared := managedPair()
	shared.vms = append(shared.vms, `{"metadata":{"name":"db-02","namespace":"team"},"spec":{"template":{"spec":{"volumes":[{"name":"d","persistentVolumeClaim":{"claimName":"db-data"}}]}}}}`)
	if got := shared.rows(t, "snapshots")["VolumeSnapshot/team/by-hand"]["vm"]; got != nil {
		t.Errorf("two VMs use the claim, so no one is the owner; got %v", got)
	}
}

func TestAnErrorIsShownForBothKinds(t *testing.T) {
	rows := snapSnap{
		vmSnaps: []string{`{"metadata":{"name":"bad","namespace":"team"},"spec":{"source":{"kind":"VirtualMachine","name":"v"}},"status":{"phase":"Failed","readyToUse":false,"error":{"time":"2026-11-18T01:00:00Z","message":"volume snapshot class not found"}}}`},
		vs:      []string{vsObj("team", "bad-vs", "", `{"source":{"persistentVolumeClaimName":"x"}}`, `{"readyToUse":false,"error":{"message":"rpc error: snapshot failed"}}`)},
	}.rows(t, "snapshots")
	if got := rows["VMSnapshot/team/bad"]["error"]; got != "volume snapshot class not found" {
		t.Errorf("VM snapshot error %v", got)
	}
	if got := rows["VolumeSnapshot/team/bad-vs"]["error"]; got != "rpc error: snapshot failed" {
		t.Errorf("volume snapshot error %v", got)
	}
}

func TestTheSnapshotsTableReadsBothKindsAndSaysWhichIsMissing(t *testing.T) {
	tbl := netTable(t, "snapshots")
	both := snapSnap{missing: []string{idVS, idVMSnap}}.snapshot(t)
	if st := tbl.State(both); st.Kind != tables.StateNotInstalled {
		t.Errorf("neither kind served: %+v", st)
	}
	one := snapSnap{missing: []string{idVMSnap}}.snapshot(t)
	if st := tbl.State(one); st.Kind != tables.StateOK || !strings.Contains(st.Message, idVMSnap) {
		t.Errorf("one kind served: %+v", st)
	}
	refused := snapSnap{scope: snapshot.Scope{Refusals: []snapshot.Refusal{{Resource: idVS}, {Resource: idVMSnap}}}}.snapshot(t)
	if st := tbl.State(refused); st.Kind != tables.StateRefused {
		t.Errorf("both refused: %+v", st)
	}
}

// ---- snapshotContents -------------------------------------------------------

func orphanSnap() snapSnap {
	return snapSnap{
		takenAt: time.Date(2026, 11, 19, 1, 0, 0, 0, time.UTC),
		vs: []string{
			vsObj("team", "alive", "", `{"source":{"persistentVolumeClaimName":"x"}}`, `{"boundVolumeSnapshotContentName":"snapcontent-alive","readyToUse":true}`),
			vsObj("team", "other", "", `{"source":{"persistentVolumeClaimName":"x"}}`, `{"boundVolumeSnapshotContentName":"snapcontent-actual","readyToUse":true}`),
			vsObj("team", "unbound", "", `{"source":{"volumeSnapshotContentName":"snapcontent-unbound"}}`, `{}`),
		},
		vsc: []string{
			vscObj("snapcontent-alive", `{"deletionPolicy":"Delete","driver":"d","volumeSnapshotRef":{"name":"alive","namespace":"team"}}`, `{}`),
			vscObj("snapcontent-actual", `{"deletionPolicy":"Delete","driver":"d","volumeSnapshotRef":{"name":"other","namespace":"team"}}`, `{}`),
			vscObj("snapcontent-gone", `{"deletionPolicy":"Retain","driver":"rbd.csi","volumeSnapshotClassName":"rbd","volumeSnapshotRef":{"name":"deleted-snap","namespace":"retired"}}`,
				`{"snapshotHandle":"0001-handle","restoreSize":107374182400,"readyToUse":true}`),
			vscObj("snapcontent-stale", `{"deletionPolicy":"Delete","driver":"d","volumeSnapshotRef":{"name":"other","namespace":"team"}}`, `{}`),
			vscObj("snapcontent-unbound", `{"deletionPolicy":"Delete","driver":"d","volumeSnapshotRef":{"name":"unbound","namespace":"team"}}`, `{}`),
		},
	}
}

func TestOnlyAContentNoVolumeSnapshotIsBoundToIsOrphaned(t *testing.T) {
	rows := orphanSnap().rows(t, "snapshotContents")
	if len(rows) != 2 {
		t.Fatalf("%d rows: %v", len(rows), keys(rows))
	}
	if c := rows["snapcontent-gone"]; c == nil || !strings.Contains(c["reason"].(string), "retired/deleted-snap") {
		t.Errorf("a content whose VolumeSnapshot is gone: %v", c)
	}
	if c := rows["snapcontent-stale"]; c == nil || !strings.Contains(c["reason"].(string), "snapcontent-actual") {
		t.Errorf("a content its VolumeSnapshot is bound away from: %v", c)
	}
	for _, not := range []string{"snapcontent-alive", "snapcontent-actual", "snapcontent-unbound"} {
		if rows[not] != nil {
			t.Errorf("%s is bound, or about to be, and is not an orphan", not)
		}
	}
}

func TestRetainDoesNotFreeSpaceWhenTheContentIsDeletedAndDeleteDoes(t *testing.T) {
	rows := orphanSnap().rows(t, "snapshotContents")
	if got := rows["snapcontent-gone"]["freesSpace"]; got != "No" {
		t.Errorf("Retain frees space %v", got)
	}
	if got := rows["snapcontent-stale"]["freesSpace"]; got != "Yes" {
		t.Errorf("Delete frees space %v", got)
	}
	s := snapSnap{vsc: []string{vscObj("c", `{"driver":"d","volumeSnapshotRef":{"name":"s","namespace":"n"}}`, `{}`),
		vscObj("e", `{"deletionPolicy":"Erase","driver":"d","volumeSnapshotRef":{"name":"s","namespace":"n"}}`, `{}`)}}
	for id, c := range s.rows(t, "snapshotContents") {
		if c["freesSpace"] != nil {
			t.Errorf("%s: a policy that is absent or not Delete or Retain is not known to free space; got %v", id, c["freesSpace"])
		}
	}
}

func TestAnOrphanedContentShowsItsDriverHandleSizeNamespaceClassAndAge(t *testing.T) {
	got := orphanSnap().rows(t, "snapshotContents")["snapcontent-gone"]
	for k, want := range map[string]tables.Cell{
		"name": "snapcontent-gone", "driver": "rbd.csi", "snapshotHandle": "0001-handle", "size": int64(100 << 30), "deletionPolicy": "Retain",
		"sourceNamespace": "retired", "class": "rbd", "snapshot": "retired/deleted-snap", "age": int64(9 * 86400), "ready": "Ready",
	} {
		if got[k] != want {
			t.Errorf("%s = %#v, want %#v", k, got[k], want)
		}
	}
	stale := orphanSnap().rows(t, "snapshotContents")["snapcontent-stale"]
	if stale["size"] != nil || stale["snapshotHandle"] != nil || stale["class"] != nil {
		t.Errorf("nothing known is not shown as a value: %v", stale)
	}
}

func TestAPreProvisionedContentShowsItsSourceHandle(t *testing.T) {
	s := snapSnap{vsc: []string{vscObj("c", `{"deletionPolicy":"Retain","driver":"d","source":{"snapshotHandle":"pre-1"},"volumeSnapshotRef":{"name":"s","namespace":"n"}}`, `{}`)}}
	if got := s.rows(t, "snapshotContents")["c"]["snapshotHandle"]; got != "pre-1" {
		t.Errorf("handle %v", got)
	}
}

// A content is orphaned only if no VolumeSnapshot of any namespace is bound to it.
// A user who cannot read every namespace's VolumeSnapshots cannot say that.
func TestOrphansAreNotJudgedFromAViewThatMissesSomeVolumeSnapshots(t *testing.T) {
	tbl := netTable(t, "snapshotContents")
	for name, s := range map[string]snapSnap{
		"limited user":   {scope: snapshot.Scope{Namespaces: []string{"team"}}},
		"refused":        {scope: snapshot.Scope{FullRead: true, Refusals: []snapshot.Refusal{{Resource: idVS}}}},
		"snapshots gone": {missing: []string{idVS}},
		"one namespace":  {scope: snapshot.Scope{FullRead: true, Refusals: []snapshot.Refusal{{Resource: idVS, Namespace: "team"}}}},
	} {
		s.vsc = orphanSnap().vsc
		snap := s.snapshot(t)
		if rows := tbl.Rows(snap); len(rows) != 0 {
			t.Errorf("%s: %d rows from a view that cannot say which contents are orphaned", name, len(rows))
		}
		st := tbl.State(snap)
		if st.Kind != tables.StateRefused || !strings.Contains(st.Message, "VolumeSnapshots") {
			t.Errorf("%s: state %+v, want refused with a message that names the VolumeSnapshots", name, st)
		}
	}
	ok := orphanSnap().snapshot(t)
	if st := tbl.State(ok); st.Kind != tables.StateOK {
		t.Errorf("a full-read user: %+v", st)
	}
}

// ---- totals -----------------------------------------------------------------

func totalsSnap() snapSnap {
	c := func(name, policy, driver, class, ns string, size int64) string {
		spec := `{"deletionPolicy":"` + policy + `","driver":"` + driver + `","volumeSnapshotRef":{"name":"gone-` + name + `","namespace":"` + ns + `"}`
		if class != "" {
			spec += `,"volumeSnapshotClassName":"` + class + `"`
		}
		status := `{}`
		if size > 0 {
			status = `{"restoreSize":` + strconv.FormatInt(size, 10) + `}`
		}
		return vscObj(name, spec+"}", status)
	}
	return snapSnap{vsc: []string{
		c("a", "Delete", "rbd", "rbd-class", "team", 10<<30),
		c("b", "Retain", "rbd", "rbd-class", "team", 20<<30),
		c("c", "Delete", "vpc", "vpc-class", "dev", 40<<30),
		c("d", "Retain", "vpc", "", "dev", 0),
		c("e", "Delete", "rbd", "rbd-class", "dev", 0),
	}}
}

func totalOf(res tables.Result, key, value string) (tables.GroupTotal, bool) {
	for _, t := range res.Totals {
		if t.Key != key {
			continue
		}
		for _, g := range t.Groups {
			if (g.Value == nil && value == "") || (g.Value != nil && *g.Value == value) {
				return g, true
			}
		}
	}
	return tables.GroupTotal{}, false
}

func runContents(t *testing.T, s snapSnap, query string) tables.Result {
	t.Helper()
	tbl := netTable(t, "snapshotContents")
	v, err := url.ParseQuery(query)
	if err != nil {
		t.Fatal(err)
	}
	q, err := tables.ParseQuery(tbl, v)
	if err != nil {
		t.Fatal(err)
	}
	return tbl.Run(s.snapshot(t), q)
}

func TestTotalsGroupByClassDriverAndNamespace(t *testing.T) {
	res := runContents(t, totalsSnap(), "")
	if len(res.Totals) != 3 || res.Totals[0].Key != "class" || res.Totals[1].Key != "driver" || res.Totals[2].Key != "sourceNamespace" {
		t.Fatalf("totals %+v", res.Totals)
	}
	rbd, ok := totalOf(res, "class", "rbd-class")
	if !ok || rbd.Rows != 3 || rbd.Bytes == nil || *rbd.Bytes != 30<<30 || rbd.UnknownSize != 1 {
		t.Errorf("rbd-class %+v: three contents, 30 GiB known, one with no size", rbd)
	}
	if rbd.FreesBytes == nil || *rbd.FreesBytes != 10<<30 {
		t.Errorf("rbd-class frees %v: of the known sizes only the Delete one (10 GiB) is freed by deleting", rbd.FreesBytes)
	}
	none, ok := totalOf(res, "class", "")
	if !ok || none.Rows != 1 || none.Bytes != nil || none.UnknownSize != 1 || none.FreesBytes == nil || *none.FreesBytes != 0 {
		t.Errorf("a content with no class and no size: %+v; its bytes are not known, not 0, but the only row is Retain, so 0 is freed", none)
	}
	dev, ok := totalOf(res, "sourceNamespace", "dev")
	if !ok || dev.Rows != 3 || *dev.Bytes != 40<<30 || *dev.FreesBytes != 40<<30 {
		t.Errorf("dev %+v", dev)
	}
	if vpc, _ := totalOf(res, "driver", "vpc"); vpc.Rows != 2 || *vpc.Bytes != 40<<30 {
		t.Errorf("vpc %+v", vpc)
	}
}

func TestTotalsFollowTheSearchAndTheFilters(t *testing.T) {
	for query, wantRows := range map[string]int{
		"filter=driver:eq:vpc":                                   2,
		"filter=freesSpace:eq:Yes":                               3,
		"filter=sourceNamespace:eq:dev&filter=freesSpace:eq:Yes": 2,
		"q=rbd":                    3,
		"filter=driver:eq:nothing": 0,
	} {
		res := runContents(t, totalsSnap(), query)
		sum := 0
		for _, g := range res.Totals[1].Groups { // by driver
			sum += g.Rows
		}
		if sum != wantRows || res.Total != wantRows {
			t.Errorf("%s: totals add up to %d rows and the table says %d, want %d", query, sum, res.Total, wantRows)
		}
	}
	res := runContents(t, totalsSnap(), "filter=driver:eq:vpc")
	if _, ok := totalOf(res, "class", "rbd-class"); ok {
		t.Error("a class with no matching content is still in the totals")
	}
	if g, _ := totalOf(res, "driver", "vpc"); g.Bytes == nil || *g.Bytes != 40<<30 {
		t.Errorf("filtered vpc total %+v", g)
	}
}

func TestTotalsCountEveryMatchingRowNotJustThePage(t *testing.T) {
	res := runContents(t, totalsSnap(), "pageSize=1")
	if len(res.Rows) != 1 || res.Total != 5 {
		t.Fatalf("page %d rows of %d", len(res.Rows), res.Total)
	}
	if g, _ := totalOf(res, "driver", "rbd"); g.Rows != 3 {
		t.Errorf("rbd rows %d: the totals must cover every matching row", g.Rows)
	}
}

func TestOtherTablesHaveNoTotals(t *testing.T) {
	tbl := netTable(t, "snapshots")
	res := tbl.Run(snapSnap{}.snapshot(t), tables.Query{Page: 1, PageSize: 25})
	if res.Totals != nil {
		t.Errorf("totals %+v", res.Totals)
	}
}
