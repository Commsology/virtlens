package tables_test

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

func TestTheCheckupsTableMatchesItsGoldenFilesOnTheDemoAndTheLab(t *testing.T) {
	for name, path := range map[string]string{"demo": "../../fixtures/demo/demo.tar.gz", "lab": "../../fixtures/lab-2026-11-21.tar.gz"} {
		b, err := fixtures.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		golden := filepath.Join("testdata", "golden", "checkups-"+name+".json")
		got := catGolden(t, "checkups", b.Snapshot())
		if os.Getenv("UPDATE_GOLDEN") != "" {
			if err := os.WriteFile(golden, got, 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		want, err := os.ReadFile(golden)
		if err != nil {
			t.Errorf("%s: %v (run UPDATE_GOLDEN=1 go test ./internal/tables, and review the file)", golden, err)
			continue
		}
		if !bytes.Equal(got, want) {
			t.Errorf("checkups on %s differs from %s; if the change is intended run UPDATE_GOLDEN=1 go test ./internal/tables and review the diff", name, golden)
		}
	}
}

func checkupStates(s *snapshot.Snapshot) map[string]int {
	out := map[string]int{}
	for _, r := range catTable2("checkups").Rows(s) {
		out[r.Cells["state"].(string)]++
	}
	return out
}

// Hand count from the demo's own comment (internal/demo/checkups.go): seven results in four namespaces. Two
// Succeeded (the VirtLens latency and storage runs of prod), one Failed (the latency run whose pings were lost),
// one Running, one Not started, one Timed out and one Not known (a result whose Job was cleaned up and that never
// completed).
func TestTheDemoCheckupsAreCountedByHand(t *testing.T) {
	b, err := fixtures.ReadFile("../../fixtures/demo/demo.tar.gz")
	if err != nil {
		t.Fatal(err)
	}
	got := checkupStates(b.Snapshot())
	want := map[string]int{"Succeeded": 2, "Failed": 1, "Running": 1, "Not started": 1, "Timed out": 1, "Not known": 1}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: %d, want %d (all: %v)", k, got[k], v, got)
		}
	}
	if len(got) != len(want) {
		t.Errorf("states %v", got)
	}
}

// The lab (21 November 2026) was read with ConfigMaps and Jobs listed and holds no checkup result (the lab runs
// without --enable-checkups): the table is empty and says nothing is unread, because none was.
func TestTheLabHasNoCheckupRowsAndItsConfigMapsAndJobsWereRead(t *testing.T) {
	b, err := fixtures.ReadFile("../../fixtures/lab-2026-11-21.tar.gz")
	if err != nil {
		t.Fatal(err)
	}
	s := b.Snapshot()
	if rows := catTable2("checkups").Rows(s); len(rows) != 0 {
		t.Errorf("%d rows", len(rows))
	}
	if s.IsUnread(snapshot.ResConfigMaps) {
		t.Errorf("the lab bundle lists configmaps as read, so an empty list is none, not unread")
	}
}
