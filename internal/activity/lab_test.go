package activity_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/activity"
	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/tables"
)

// The lab bundle (recaptured 21 November 2026, 44 running VMs) holds no snapshots or
// restores, no migration object and no event (the cluster keeps events for an hour and none
// were live). So for every VM it proves only the part that reads the VM and its instance: the
// creation time and the instance's phase changes, both seen on a real cluster. A migration
// row reaching the table from an event is proved on the demo bundle, not here.
func TestEachLabVMHasItsCreationAndItsCurrentStartAndNothingElse(t *testing.T) {
	b, err := fixtures.ReadFile(filepath.Join("..", "..", "fixtures", "lab-2026-11-21.tar.gz"))
	if err != nil {
		t.Fatal(err)
	}
	s := b.Snapshot()
	if n := len(s.VMs()); n != 44 {
		t.Fatalf("the lab bundle has %d VMs, the test was written for 44", n)
	}
	for _, v := range s.VMs() {
		rows := activity.Of(s, v.Str("metadata", "namespace"), v.Str("metadata", "name"))
		want := []string{"Started", "Created"}
		if got := tasks(rows); strings.Join(got, ",") != strings.Join(want, ",") {
			t.Errorf("%s: tasks %v, want %v", v.Str("metadata", "name"), got, want)
		}
		for _, r := range rows {
			if r.Cells["initiator"] != nil || r.Cells["basis"] == nil {
				t.Errorf("a name appeared with no audit log, or a missing name has no reason: %v", r.Cells)
			}
		}
	}
	// vm-036: created 22:45:59, its instance Pending 22:46:18 and Running 22:46:27, read from the objects by hand.
	rows := activity.Of(s, "ns-23", "vm-036")
	created, started := find(t, rows, "Created"), find(t, rows, "Started")
	if created["time"] != "2026-11-16T22:45:59Z" || started["time"] != "2026-11-16T22:46:27Z" || started["took"] != int64(9) || started["outcome"] != "Succeeded" {
		t.Errorf("vm-036: %v %v", created, started)
	}
	all, _ := tables.Get("activity")
	if n := len(all.Rows(s)); n != 88 {
		t.Errorf("the activity table has %d rows, want 88 (a Created and a Started row for each of 44 VMs)", n)
	}
}
