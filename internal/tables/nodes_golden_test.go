package tables_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

// loadEdge reads a hand-written bundle kept as plain JSON files in
// fixtures/edge/<name>: meta.json and one <group>_<version>_<plural>.json
// Kubernetes List per kind, the same names a tar.gz bundle uses.
func loadEdge(t *testing.T, name string) *fixtures.Bundle {
	t.Helper()
	dir := filepath.Join("..", "..", "fixtures", "edge", name)
	b := &fixtures.Bundle{}
	raw, err := os.ReadFile(filepath.Join(dir, "meta.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &b.Meta); err != nil {
		t.Fatal(err)
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*_*_*.json"))
	for _, f := range files {
		parts := strings.SplitN(strings.TrimSuffix(filepath.Base(f), ".json"), "_", 3)
		group := parts[0]
		if group == "core" {
			group = ""
		}
		var list struct {
			Items []snapshot.Object `json:"items"`
		}
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(raw, &list); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		b.Lists = append(b.Lists, fixtures.List{Group: group, Version: parts[1], Resource: parts[2], Items: list.Items})
	}
	return b
}

// nodesGolden is the whole Nodes table, rows and state, for one bundle.
func nodesGolden(t *testing.T, s *snapshot.Snapshot) []byte {
	t.Helper()
	tbl := nodesTable(t)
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

func TestTheNodesTableMatchesItsGoldenFileOnEveryBundle(t *testing.T) {
	lab, err := fixtures.ReadFile("../../fixtures/lab-2026-11-21.tar.gz")
	if err != nil {
		t.Fatal(err)
	}
	demoBundle, err := fixtures.ReadFile("../../fixtures/demo/demo.tar.gz")
	if err != nil {
		t.Fatal(err)
	}
	for name, s := range map[string]*snapshot.Snapshot{
		"demo": demoBundle.Snapshot(), "lab": lab.Snapshot(), "edge": loadEdge(t, "nodes").Snapshot(),
	} {
		path := filepath.Join("testdata", "golden", "nodes-"+name+".json")
		got := nodesGolden(t, s)
		if os.Getenv("UPDATE_GOLDEN") != "" {
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, got, 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		want, err := os.ReadFile(path)
		if err != nil {
			t.Errorf("%s: %v (run UPDATE_GOLDEN=1 go test ./internal/tables, and review the file)", name, err)
			continue
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s: the Nodes table differs from %s; if the change is intended run UPDATE_GOLDEN=1 go test ./internal/tables and review the diff", name, path)
		}
	}
}

// The edge bundle's numbers are worked out by hand in fixtures/edge/nodes/README.md.
func TestOvercommitOnTheEdgeBundleEqualsTheHandCalculation(t *testing.T) {
	rows := nodesTable(t).Rows(loadEdge(t, "nodes").Snapshot())
	got := map[string]map[string]tables.Cell{}
	for _, r := range rows {
		got[r.ID] = r.Cells
	}
	check := func(node string, want map[string]tables.Cell) {
		t.Helper()
		for k, w := range want {
			if got[node][k] != w {
				t.Errorf("%s %s = %#v, want %#v", node, k, got[node][k], w)
			}
		}
	}
	// 24 running vCPUs / 7.5 allocatable cores = 3.2; 14 GiB / 30 GiB = 0.4667.
	check("edge-a", map[string]tables.Cell{"vmCount": int64(3), "vcpuAllocated": int64(24), "cpuOvercommit": int64(320), "memAllocated": int64(14) << 30, "memOvercommit": int64(47), "virtHandler": "Ready", "status": "Ready", "schedulableForVMs": "Yes"})
	// 10 / 3 = 3.33; 4 GiB / 12 GiB = 0.33.
	check("edge-b", map[string]tables.Cell{"vmCount": int64(1), "vcpuAllocated": int64(10), "cpuOvercommit": int64(333), "memOvercommit": int64(33), "virtHandler": "Missing",
		"status": "Not ready, cordoned", "schedulableForVMs": "No", "conditions": "DiskPressure",
		"taints": "maintenance:NoExecute, node.kubernetes.io/unreachable:NoSchedule, team=data:NoSchedule"})
	// The running topology (2 x 2 = 4 vCPUs, 6 GiB) counts, not the spec (8 vCPUs, 8 GiB): 4 / 40 = 0.1; 6 / 15 = 0.4.
	check("edge-d", map[string]tables.Cell{"vcpuAllocated": int64(4), "cpuOvercommit": int64(10), "memOvercommit": int64(40), "virtHandler": "Not ready",
		"status": "Unknown", "roles": "control-plane, master, worker", "cores": int64(24), "sockets": nil})
	for _, k := range []string{"cpuCapacity", "cpuAllocatable", "memCapacity", "memAllocatable", "cpuOvercommit", "memOvercommit", "status", "zone", "kubeletVersion", "conditions"} {
		if got["edge-c"][k] != nil {
			t.Errorf("edge-c %s = %#v, want not known", k, got["edge-c"][k])
		}
	}
	if got["edge-c"]["roles"] != "none" || got["edge-c"]["taints"] != "none" {
		t.Errorf("edge-c roles %v taints %v: no labels and no taints are known facts", got["edge-c"]["roles"], got["edge-c"]["taints"])
	}
	if got["edge-c"]["vmCount"] != int64(0) || got["edge-c"]["virtHandler"] != "Missing" {
		t.Errorf("edge-c: %v", got["edge-c"])
	}
}

func TestTheDemoBundleHasNodesThatFillTheTable(t *testing.T) {
	s := demo.Generate(demo.DefaultSeed)
	rows := nodesTable(t).Rows(s)
	if len(rows) != 6 {
		t.Fatalf("%d nodes", len(rows))
	}
	for _, r := range rows {
		for _, k := range []string{"roles", "status", "cpuCapacity", "cpuAllocatable", "memCapacity", "vmCount", "vcpuAllocated", "cpuOvercommit", "memOvercommit", "zone", "instanceType", "virtHandler", "kubeletVersion", "cores"} {
			if r.Cells[k] == nil {
				t.Errorf("%s: %s is not known in the demo", r.ID, k)
			}
		}
	}
}

// Hand count from the raw lab objects (the 21 November 2026 recapture, version 24). The 44
// instances run on two of the three workers: 35 on worker 1 (32 of 1 vCPU and 128 MiB, two of 1 vCPU
// and 4 GiB, the Windows VM vm-044 of 4 vCPU and 16 GiB), 9 on worker 2 (vm-001 of 1 vCPU and 128 MiB
// and eight of 1 vCPU and 4 GiB), none on worker 3. The sanitiser numbers nodes differently on each capture.
func TestTheLabNodesCountTheVMsTheyRun(t *testing.T) {
	const gib = int64(1) << 30
	got := map[string]map[string]tables.Cell{}
	for _, r := range nodesTable(t).Rows(loadSnap(t, labBundle)) {
		got[r.ID] = r.Cells
	}
	for id, w := range map[string]map[string]tables.Cell{
		"ibm-worker-001": {"vmCount": int64(35), "vcpuAllocated": int64(38), "memAllocated": 32*128*(gib>>10) + 2*4*gib + 16*gib, "cpuCapacity": int64(64000), "cpuAllocatable": int64(63760), "status": "Ready", "virtHandler": "Ready"},
		"ibm-worker-002": {"vmCount": int64(9), "vcpuAllocated": int64(9), "memAllocated": 128*(gib>>10) + 8*4*gib, "status": "Ready", "virtHandler": "Ready"},
		"ibm-worker-003": {"vmCount": int64(0), "vcpuAllocated": int64(0), "memAllocated": int64(0), "status": "Ready", "virtHandler": "Ready"},
	} {
		if len(got[id]) == 0 {
			t.Fatalf("no row for %s in %v", id, got)
		}
		for k, v := range w {
			if got[id][k] != v {
				t.Errorf("%s %s = %#v, want %#v", id, k, got[id][k], v)
			}
		}
	}
	// Sockets and cores are not known on any node: no source gives them (docs/data-model.md).
	for id, c := range got {
		if c["sockets"] != nil || c["cores"] != nil {
			t.Errorf("%s: sockets %v cores %v, want not known", id, c["sockets"], c["cores"])
		}
	}
}
