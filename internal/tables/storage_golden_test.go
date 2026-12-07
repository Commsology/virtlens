package tables_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

var storageTables = []string{"storageClasses", "pvcs", "dataVolumes", "images"}

func storageBundles(t *testing.T) map[string]*snapshot.Snapshot {
	t.Helper()
	read := func(path string) *snapshot.Snapshot {
		b, err := fixtures.ReadFile(path)
		if err != nil {
			t.Fatalf("%s: %v (run UPDATE_GOLDEN=1 go test ./internal/demo to create the bundle)", path, err)
		}
		return b.Snapshot()
	}
	return map[string]*snapshot.Snapshot{
		"demo":             read("../../fixtures/demo/demo.tar.gz"),
		"lab":              read("../../fixtures/lab-2026-11-21.tar.gz"),
		"edge-shared-pool": read("../../fixtures/edge/storage-shared-pool.tar.gz"),
		"edge-mtv-orphan":  read("../../fixtures/edge/mtv-orphan.tar.gz"),
	}
}

func tableGolden(t *testing.T, tbl tables.Table, s *snapshot.Snapshot) []byte {
	t.Helper()
	st := tbl.State(s)
	out := struct {
		State, Message string
		Rows           []tables.Row
	}{st.Kind, st.Message, tbl.Rows(s)}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	if err := enc.Encode(out); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestTheStorageTablesMatchTheirGoldenFilesOnEveryBundle(t *testing.T) {
	for name, s := range storageBundles(t) {
		for _, id := range storageTables {
			path := filepath.Join("testdata", "golden", id+"-"+name+".json")
			got := tableGolden(t, storTable(t, id), s)
			if os.Getenv("UPDATE_GOLDEN") != "" {
				if err := os.WriteFile(path, got, 0o644); err != nil {
					t.Fatal(err)
				}
				continue
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Errorf("%s %s: %v (run UPDATE_GOLDEN=1 go test ./internal/tables, and review the file)", id, name, err)
				continue
			}
			if !bytes.Equal(got, want) {
				t.Errorf("%s on %s differs from %s; if the change is intended run UPDATE_GOLDEN=1 go test ./internal/tables and review the diff", id, name, path)
			}
		}
	}
}

// Hand count from the raw lab objects: 30 storage classes, 146 claims, 50 data
// volumes, 15 data sources. Claims by class: 82 on the virtualization class
// (794 568 949 760 bytes requested), 11 on the default block class
// (258 771 779 584), 12 on the one local-storage class that has claims
// (12 GiB), and 41 with no class at all (statically bound file shares).
func TestTheLabBundleStorageTablesMatchTheRawObjects(t *testing.T) {
	s := storageBundles(t)["lab"]
	for id, n := range map[string]int{"storageClasses": 30, "pvcs": 146, "dataVolumes": 50, "images": 15} {
		tbl := storTable(t, id)
		if st := tbl.State(s); st.Kind != tables.StateOK || len(tbl.Rows(s)) != n {
			t.Errorf("%s: state %+v rows %d, want ok and %d", id, st, len(tbl.Rows(s)), n)
		}
	}
	classes := storeRows(t, "storageClasses", s)
	wantCells(t, "virt", classes["ocs-storagecluster-ceph-rbd-virtualization"], map[string]tables.Cell{
		"pvcCount": int64(82), "requested": int64(794568949760), "virtDefault": "Yes", "default": "No",
		"sharedPoolWith": "ocs-storagecluster-ceph-rbd"})
	wantCells(t, "plain", classes["ocs-storagecluster-ceph-rbd"], map[string]tables.Cell{
		"pvcCount": int64(11), "requested": int64(258771779584), "default": "Yes", "virtDefault": "No",
		"sharedPoolWith": "ocs-storagecluster-ceph-rbd-virtualization"})
	wantCells(t, "cephfs", classes["ocs-storagecluster-cephfs"], map[string]tables.Cell{"pvcCount": int64(0), "sharedPoolWith": "none"})
	wantCells(t, "local", classes["sc-02"], map[string]tables.Cell{"pvcCount": int64(12), "requested": int64(12) << 30, "volumeMode": "Block"})

	var byCategory = map[string]int{}
	var byOrphan = map[string]int{}
	for id, c := range storeRows(t, "pvcs", s) {
		byCategory[c["category"].(string)]++
		byOrphan[c["orphan"].(string)]++
		if c["orphan"] == "Yes" {
			t.Errorf("%s: orphan Yes, but every lab claim is used by a VM, a pod, a data source or is a platform file share for review: %v", id, c["orphanReason"])
		}
	}
	// 79 VM disks, 2 golden images (the two blank data volumes ns-02/obj-2114 and ns-30/obj-2113 that data sources point at), 1 clone source
	// (ns-24/obj-800, copied by 33 data volumes), 64 other claims.
	if byCategory["VM disk"] != 79 || byCategory["Golden image"] != 2 || byCategory["App data"] != 64 || byCategory["Clone source (33 disks cloned from it)"] != 1 {
		t.Errorf("categories %v, want 79 VM disk, 2 Golden image, 1 Clone source (33 disks cloned from it), 64 App data", byCategory)
	}
	// 35 file shares in kube-system that no running or pending pod mounts (the pods that did have Succeeded) are for review; the rest are in use.
	if byOrphan["Review"] != 35 || byOrphan["No"] != 111 {
		t.Errorf("orphan verdicts %v, want 35 Review and 111 No", byOrphan)
	}

	images := storeRows(t, "images", s)
	ready := 0
	for _, c := range images {
		if c["ready"] == "Ready" {
			ready++
		}
	}
	if ready != 8 {
		t.Errorf("%d images ready, want 8 (7 are not: rhel7 and the six Windows ones)", ready)
	}
	wantCells(t, "fedora", images["openshift-virtualization-os-images/fedora"], map[string]tables.Cell{"usedBy": int64(10), "ready": "Ready", "sourceKind": "snapshot"})
	wantCells(t, "rhel7", images["openshift-virtualization-os-images/rhel7"], map[string]tables.Cell{"ready": "Not ready", "usedBy": int64(0)})
}

// Hand calculation, fixtures/edge/storage-shared-pool: two classes draw on the
// one Ceph block pool, so a pool's usage counted against either class includes
// the other's data and the two classes' percentages add up to over 100 %.
func TestTwoClassesOnOneCephPoolInTheEdgeBundleNameEachOther(t *testing.T) {
	s := storageBundles(t)["edge-shared-pool"]
	rows := storeRows(t, "storageClasses", s)
	// virt: 100 GiB + 200 GiB over 2 claims; plain: 20 GiB + 30 GiB over 2 claims.
	wantCells(t, "virt", rows["ocs-storagecluster-ceph-rbd-virtualization"], map[string]tables.Cell{
		"pvcCount": int64(2), "requested": int64(300) << 30, "sharedPoolWith": "ocs-storagecluster-ceph-rbd", "default": "No", "virtDefault": "Yes",
		"pool": "openshift-storage/ocs-storagecluster-cephblockpool"})
	wantCells(t, "plain", rows["ocs-storagecluster-ceph-rbd"], map[string]tables.Cell{
		"pvcCount": int64(2), "requested": int64(50) << 30, "sharedPoolWith": "ocs-storagecluster-ceph-rbd-virtualization", "default": "Yes", "virtDefault": "No"})
	wantCells(t, "cephfs", rows["ocs-storagecluster-cephfs"], map[string]tables.Cell{"sharedPoolWith": "none", "pvcCount": int64(1)})
	if rows["ibmc-vpc-block-10iops-tier"]["sharedPoolWith"] != nil {
		t.Errorf("block storage: %v", rows["ibmc-vpc-block-10iops-tier"]["sharedPoolWith"])
	}
	if rows["ocs-storagecluster-ceph-rbd"]["capacity"] != nil {
		t.Error("capacity is not read yet")
	}
}

// Hand calculation, fixtures/edge/mtv-orphan.
func TestAnOrphanDuringAnMTVMigrationIsForReviewInTheEdgeBundle(t *testing.T) {
	s := storageBundles(t)["edge-mtv-orphan"]
	rows := storeRows(t, "pvcs", s)
	want := map[string]tables.Cell{
		"migrated/inflight-disk-0":  "Review", // its plan is Executing and its migration Running; its data volume was deleted on completion
		"migrated/failed-disk-0":    "Review", // a failed plan can be resumed
		"migrated/done-disk-0":      "Yes",    // plan and migration succeeded, no VM uses the claim
		"migrated/gone-disk-0":      "Yes",    // the plan is deleted
		"migrated/scratch-leftover": "Yes",
		"migrated/app-data":         "Review",
		"migrated/in-use-disk":      "No",
	}
	for row, w := range want {
		if rows[row]["orphan"] != w {
			t.Errorf("%s: orphan %v, want %v (%v)", row, rows[row]["orphan"], w, rows[row]["orphanReason"])
		}
	}
	for row, cat := range map[string]tables.Cell{"migrated/inflight-disk-0": "VM disk", "migrated/app-data": "App data", "migrated/in-use-disk": "VM disk"} {
		if rows[row]["category"] != cat {
			t.Errorf("%s: category %v, want %v", row, rows[row]["category"], cat)
		}
	}
}

func TestTheDemoBundleShowsEveryCategoryAndEveryOrphanVerdictAGoldenImageAndASharedPool(t *testing.T) {
	s := demo.Generate(demo.DefaultSeed)
	cats, orphans := map[string]bool{}, map[string]bool{}
	for _, r := range storTable(t, "pvcs").Rows(s) {
		if c, ok := r.Cells["category"].(string); ok {
			cats[c] = true
		}
		if o, ok := r.Cells["orphan"].(string); ok {
			orphans[o] = true
		} else {
			orphans["not known"] = true
		}
	}
	for _, c := range []string{"VM disk", "Golden image", "VM state", "Hotplug", "Export", "App data"} {
		if !cats[c] {
			t.Errorf("no %q claim in the demo", c)
		}
	}
	for _, o := range []string{"Yes", "No", "Review"} {
		if !orphans[o] {
			t.Errorf("no claim with orphan %q in the demo", o)
		}
	}
	shared := false
	for _, r := range storTable(t, "storageClasses").Rows(s) {
		if v, _ := r.Cells["sharedPoolWith"].(string); v != "" && v != "none" {
			shared = true
		}
	}
	if !shared {
		t.Error("the demo has no two classes on one pool")
	}
	if len(storTable(t, "images").Rows(s)) < 3 || len(storTable(t, "dataVolumes").Rows(s)) == 0 {
		t.Error("the demo has too few golden images or data volumes")
	}
	phases := map[string]bool{}
	for _, r := range storTable(t, "dataVolumes").Rows(s) {
		if p, ok := r.Cells["phase"].(string); ok {
			phases[p] = true
		}
	}
	for _, p := range []string{"Succeeded", "Failed", "WaitForFirstConsumer"} {
		if !phases[p] {
			t.Errorf("no %s data volume in the demo", p)
		}
	}
}
