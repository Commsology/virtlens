package tables_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/tables"
)

const (
	labBundle  = "../../fixtures/lab-2026-11-21.tar.gz"
	demoBundle = "../../fixtures/demo/demo.tar.gz"
)

// golden compares every row of the vms table of a bundle, every column, with
// testdata/golden/<name>.json. UPDATE_GOLDEN=1 go test ./internal/tables
// rewrites it; review the diff before committing it.
func golden(t *testing.T, name, bundle string) {
	t.Helper()
	tbl, _ := tables.Get("vms")
	type row struct {
		ID    string         `json:"id"`
		Cells map[string]any `json:"cells"`
	}
	var rows []row
	for _, r := range tbl.Rows(loadSnap(t, bundle)) {
		rows = append(rows, row{r.ID, r.Cells})
	}
	got, err := json.MarshalIndent(rows, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	got = append(got, '\n')
	path := filepath.Join("testdata", "golden", name+".json")
	if os.Getenv("UPDATE_GOLDEN") != "" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run UPDATE_GOLDEN=1 go test ./internal/tables to create it)", err)
	}
	if string(want) != string(got) {
		t.Errorf("%s differs from the table's rows; if the change is intended run UPDATE_GOLDEN=1 go test ./internal/tables and review the diff", path)
	}
}

func TestGoldenVMsOfTheDemoLabAndEdgeBundles(t *testing.T) {
	golden(t, "vms-demo", demoBundle)
	golden(t, "vms-lab", labBundle)
	for _, name := range []string{"instancetype-only", "stopped-spec-running", "cpu-hotplug", "secondary-network-only", "windows"} {
		golden(t, "vms-edge-"+name, edgePrefix+name+".tar.gz")
	}
}

// What the real lab cluster's 44 VMs must show, worked out from the raw objects
// (docs/data-model.md ✓ paths), not from the code under test.
func TestTheLabBundleShowsWhatTheRealClusterHolds(t *testing.T) {
	tbl, _ := tables.Get("vms")
	rows := tbl.Rows(loadSnap(t, labBundle))
	if len(rows) != 44 {
		t.Fatalf("%d VMs, want 44", len(rows))
	}
	var disks, nics, instancetypes, agents, clones, fromSource, plain, rootClones int64
	for _, r := range rows {
		c := r.Cells
		for _, k := range []string{"vcpus", "memory", "vcpusConfigured", "memoryConfigured", "storage", "disks", "nics", "node", "ip", "ips",
			"machineType", "firmware", "tpm", "source", "created", "started", "uptime", "runStrategy", "evictionStrategy", "liveMigratable",
			"storageLiveMigratable", "restartRequired", "uid", "hostname", "osConfigured"} {
			if c[k] == nil && k != "osConfigured" {
				t.Errorf("%s: %s is not known on a running lab VM", r.ID, k)
			}
		}
		if n, _ := c["vcpus"].(int64); n < 1 {
			t.Errorf("%s: vcpus %v", r.ID, c["vcpus"])
		}
		if c["status"] != "Running" || c["runStrategy"] != "Always" || c["liveMigratable"] != "Yes" || c["restartRequired"] != "No" {
			t.Errorf("%s: status %v runStrategy %v liveMigratable %v restartRequired %v", r.ID, c["status"], c["runStrategy"], c["liveMigratable"], c["restartRequired"])
		}
		if !strings.HasSuffix(c["evictionStrategy"].(string), " (cluster default)") {
			t.Errorf("%s: evictionStrategy %v: no lab VM sets its own", r.ID, c["evictionStrategy"])
		}
		wantConsole := "https://host-060.example.test/k8s/ns/" + c["namespace"].(string) + "/kubevirt.io~v1~VirtualMachine/" + c["name"].(string)
		if c["console"] != wantConsole {
			t.Errorf("%s: the lab bundle holds the cluster's Console object, so the link must be %s, got %v", r.ID, wantConsole, c["console"])
		}
		disks += c["disks"].(int64)
		nics += c["nics"].(int64)
		if c["instancetype"] != nil {
			instancetypes++
		}
		if c["agent"] == "Connected" {
			agents++
		}
		switch s := c["source"].(string); {
		case strings.HasPrefix(s, "Cloned from ") && r.ID != "ns-23/vm-044":
			clones++
		case strings.HasPrefix(s, "Created: from "):
			fromSource++
		case strings.HasPrefix(s, "Cloned from "):
			rootClones++
		case s == "Created":
			plain++
		}
	}
	if disks != 89 || nics != 44 || instancetypes != 11 || agents != 11 || clones != 33 || fromSource != 10 || plain != 0 || rootClones != 1 {
		t.Errorf("disks %d nics %d instancetypes %d agents %d clones %d fromSource %d plain %d rootClones %d; want 89 44 11 11 33 10 0 1", disks, nics, instancetypes, agents, clones, fromSource, plain, rootClones)
	}
}
