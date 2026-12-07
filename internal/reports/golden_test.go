package reports_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/reports"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

// The demo and lab bundles hold no usage over days (their Prometheus answers are
// instant ones), so the golden files are made with a usage sample built from the
// bundle's own VMs by a fixed rule: the i-th VM, in table order, has a 95th
// percentile of 5 % x (1 + i mod 6) of its vCPUs, an average memory use of
// 10 % x (1 + i mod 7) of its memory, and 7 days of data, except every ninth, which has 2.
func syntheticUsage(t *testing.T, s *snapshot.Snapshot) *snapshot.Snapshot {
	t.Helper()
	vms, _ := tables.Get("vms")
	var figs []figure
	for i, r := range vms.Rows(s) {
		vcpus, _ := r.Cells["vcpus"].(int64)
		mem, _ := r.Cells["memory"].(int64)
		f := figure{ns: r.Cells["namespace"].(string), name: r.Cells["name"].(string), ageDays: 7}
		f.cpuP95 = fmt.Sprintf("%.4f", float64(vcpus)*0.05*float64(1+i%6))
		if mem > 0 {
			f.memAvg = fmt.Sprintf("%d", mem/10*int64(1+i%7))
		}
		if i%9 == 8 {
			f.ageDays = 2
		}
		figs = append(figs, f)
	}
	return s.WithUsage(usageOf(figs, 30))
}

func TestGoldenReportsOfTheDemoAndLabBundles(t *testing.T) {
	type row struct {
		ID    string         `json:"id"`
		Cells map[string]any `json:"cells"`
	}
	out := func(name, bundle string) {
		b, err := fixtures.ReadFile(filepath.Join("..", "..", "fixtures", bundle))
		if err != nil {
			t.Fatal(err)
		}
		s := syntheticUsage(t, b.Snapshot())
		doc := map[string]any{}
		for _, id := range []string{reports.Rightsize, reports.Licence, reports.Showback} {
			tbl, _ := tables.Get(id)
			var rows []row
			for _, r := range tbl.Rows(s) {
				rows = append(rows, row{r.ID, r.Cells})
			}
			rep, _ := reports.Build(s, id, reports.Rates{Currency: "USD", VCPUMonth: f(10), MemoryGiBMonth: f(2), StorageGiBMonth: f(0.5)})
			doc[id] = map[string]any{"rows": rows, "report": rep}
		}
		got, err := json.MarshalIndent(doc, "", "  ")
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
			t.Fatalf("%v (run UPDATE_GOLDEN=1 go test ./internal/reports to create it)", err)
		}
		if string(want) != string(got) {
			t.Errorf("%s differs from the reports; if the change is intended run UPDATE_GOLDEN=1 go test ./internal/reports and review the diff", path)
		}
	}
	out("reports-demo", "demo/demo.tar.gz")
	out("reports-lab", "lab-2026-11-21.tar.gz")
}

// What the lab's 44 VMs must give, worked out from the raw objects: all 44 run,
// so nothing is stopped, and the lab has no usage over days of its own.
func TestTheLabBundleWithNoUsageAssessesNothingAndInventsNoStoppedVM(t *testing.T) {
	b, err := fixtures.ReadFile(filepath.Join("..", "..", "fixtures", "lab-2026-11-21.tar.gz"))
	if err != nil {
		t.Fatal(err)
	}
	s := b.Snapshot()
	rep, _ := reports.Build(s, reports.Rightsize, reports.Rates{})
	wantUnknownCard(t, rep, "fewer-vcpus", "was not read")
	wantCard(t, rep, "stopped-long", 0)
	wantCard(t, rep, "never-started", 0)
	tbl, _ := tables.Get(reports.Rightsize)
	rows := tbl.Rows(s)
	if len(rows) != 44 {
		t.Fatalf("%d rows, want 44", len(rows))
	}
	for _, r := range rows {
		if r.Cells["vcpuSuggestion"] != nil || r.Cells["cpuP95"] != nil || r.Cells["lifecycle"] != "Not stopped" {
			t.Errorf("%s: %v", r.ID, r.Cells)
		}
	}
	lic, _ := reports.Build(s, reports.Licence, reports.Rates{})
	wantCard(t, lic, "nodes", 3)
	wantUnknownCard(t, lic, "sockets", "no source")
}
