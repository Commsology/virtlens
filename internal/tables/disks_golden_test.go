package tables_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// bundlePaths is every bundle the golden tests of the disks, CPU and memory
// tables read: the demo, the lab and each hand-written edge case.
func bundlePaths(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{"demo": demoBundle, "lab": labBundle}
	files, err := filepath.Glob(edgePrefix + "*.tar.gz")
	if err != nil || len(files) == 0 {
		t.Fatalf("no edge bundles under %s: %v", edgePrefix, err)
	}
	for _, f := range files {
		out["edge-"+strings.TrimSuffix(filepath.Base(f), ".tar.gz")] = f
	}
	return out
}

// goldenTable compares a whole table, state and rows, of one bundle with
// testdata/golden/<table>-<name>.json. UPDATE_GOLDEN=1 go test ./internal/tables
// rewrites it; review the diff before committing it.
func goldenTable(t *testing.T, id, name string, s *snapshot.Snapshot) {
	t.Helper()
	tbl := tableOf(t, id)
	st := tbl.State(s)
	out := struct {
		State, Message string
		Rows           any
	}{st.Kind, st.Message, tbl.Rows(s)}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	if err := enc.Encode(out); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join("testdata", "golden", id+"-"+name+".json")
	if os.Getenv("UPDATE_GOLDEN") != "" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run UPDATE_GOLDEN=1 go test ./internal/tables to create it)", err)
	}
	if string(want) != buf.String() {
		t.Errorf("%s differs from the table's rows; if the change is intended run UPDATE_GOLDEN=1 go test ./internal/tables and review the diff", path)
	}
}

func TestTheDisksCPUAndMemoryTablesMatchTheirGoldenFilesOnTheDemoLabAndEveryEdgeBundle(t *testing.T) {
	paths := bundlePaths(t)
	var names []string
	for n := range paths {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, id := range []string{"disks", "cpu", "memory"} {
		for _, n := range names {
			goldenTable(t, id, n, loadSnap(t, paths[n]))
		}
	}
}

// What the real lab cluster's 44 VMs must show, worked out from the raw objects
// (the VMs' volumes, the instances' volume status and the claims' status), not
// from the code under test. Hand count of the VMs' volumes in the bundle: 89
// disks, of which 47 are data volumes, 32 are claims and 10 are cloud-init.
func TestTheLabBundleShowsEveryVolumeOfEveryLabVM(t *testing.T) {
	s := loadSnap(t, labBundle)
	by := cellsOfTable(t, "disks", s)
	if len(by) != 89 {
		t.Fatalf("%d disk rows, want 89 (the VMs table counts 89 disks)", len(by))
	}
	claimSize := map[string]string{}
	for _, o := range s.Of("persistentvolumeclaims") {
		claimSize[o.Str("metadata", "namespace")+"/"+o.Str("metadata", "name")] = o.Str("status", "capacity", "storage")
	}
	var types = map[string]int{}
	var sized, hot, nodes int
	for id, c := range by {
		types[c["volumeType"].(string)]++
		if c["capacity"] != nil {
			sized++
		}
		if c["hotplug"] != "No" {
			hot++
		}
		if c["node"] != nil {
			nodes++
		}
		if c["bus"] != "virtio" {
			t.Errorf("%s: bus %v, every lab disk is virtio", id, c["bus"])
		}
		if n, ok := c["capacity"].(int64); ok && n <= 0 {
			t.Errorf("%s: capacity %d", id, n)
		}
		if c["pvc"] == nil && c["volumeType"] != "cloudInitNoCloud" {
			t.Errorf("%s: %v has no claim name", id, c["volumeType"])
		}
		if c["pvc"] != nil {
			// The size on the screen is the size the claim reports: every claim is Gi, so the two agree to the byte.
			raw := claimSize[c["namespace"].(string)+"/"+c["pvc"].(string)]
			n, ok := strings.CutSuffix(raw, "Gi")
			g, err := strconv.ParseInt(n, 10, 64)
			if !ok || err != nil || c["capacity"] != g<<30 {
				t.Errorf("%s: capacity %v, the claim %s reports %q", id, c["capacity"], c["pvc"], raw)
			}
			if c["storageClass"] != "ocs-storagecluster-ceph-rbd-virtualization" || c["volumeMode"] != "Block" || c["accessModes"] != "ReadWriteMany" {
				t.Errorf("%s: class %v mode %v access %v, every lab VM claim is on the virtualization class, Block, ReadWriteMany", id, c["storageClass"], c["volumeMode"], c["accessModes"])
			}
		}
	}
	if types["dataVolume"] != 47 || types["persistentVolumeClaim"] != 32 || types["cloudInitNoCloud"] != 10 {
		t.Errorf("volume types %v, want 47 dataVolume, 32 persistentVolumeClaim, 10 cloudInitNoCloud", types)
	}
	// 79 claims, each sized by its running instance, and the 10 cloud-init disks (1 MiB each).
	if sized != 89 || hot != 0 || nodes != 89 {
		t.Errorf("sized %d hot-plug %d on a node %d, want 89 0 89", sized, hot, nodes)
	}
	for id, c := range cellsOfTable(t, "cpu", s) {
		if c["vcpus"] == nil || c["model"] != "host-model" || c["dedicatedCPUs"] != "No" {
			t.Errorf("%s: %v", id, c)
		}
	}
	for id, c := range cellsOfTable(t, "memory", s) {
		if c["guest"] == nil || c["guestRequested"] == nil || c["guestConfigured"] == nil {
			t.Errorf("%s: %v", id, c)
		}
		// The HyperConverged object sets higherWorkloadDensity.memoryOvercommitPercentage to 100.
		if c["overcommitPercent"] != int64(100) {
			t.Errorf("%s: overcommit %v, the lab's HyperConverged object holds 100", id, c["overcommitPercent"])
		}
	}
}
