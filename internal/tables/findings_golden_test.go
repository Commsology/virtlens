package tables_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// The findings of every bundle, as golden files: the demo, the lab capture and
// each edge bundle. The lab file records which checks fire on a real cluster's
// objects and which could not tell; research/2026-11-20-t21-lab-findings.md says
// why, checked by hand against the raw objects.
func TestTheFindingsMatchTheirGoldenFilesOnEveryBundle(t *testing.T) {
	type tc struct {
		name string
		s    *snapshot.Snapshot
	}
	var cases []tc
	for name, path := range map[string]string{"demo": "../../fixtures/demo/demo.tar.gz", "lab": "../../fixtures/lab-2026-11-21.tar.gz"} {
		b, err := fixtures.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		cases = append(cases, tc{name, b.Snapshot()})
	}
	edges, err := filepath.Glob("../../fixtures/edge/*.tar.gz")
	if err != nil || len(edges) == 0 {
		t.Fatalf("no edge bundles: %v", err)
	}
	for _, e := range edges {
		b, err := fixtures.ReadFile(e)
		if err != nil {
			t.Fatal(err)
		}
		cases = append(cases, tc{"edge-" + strings.TrimSuffix(filepath.Base(e), ".tar.gz"), b.Snapshot()})
	}
	for _, c := range cases {
		path := filepath.Join("testdata", "golden", "findings-"+c.name+".json")
		got := catGolden(t, "findings", c.s)
		if os.Getenv("UPDATE_GOLDEN") != "" {
			if err := os.WriteFile(path, got, 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		want, err := os.ReadFile(path)
		if err != nil {
			t.Errorf("%s: %v (run UPDATE_GOLDEN=1 go test ./internal/tables, and review the file)", path, err)
			continue
		}
		if !bytes.Equal(got, want) {
			t.Errorf("findings of %s differ from %s; if the change is intended run UPDATE_GOLDEN=1 go test ./internal/tables and review the diff", c.name, path)
		}
	}
}
