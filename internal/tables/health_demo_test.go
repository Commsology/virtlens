package tables_test

import (
	"testing"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/health"
)

// The demo shows only what a real cluster can show, with the real checks. These
// T22 checks fire on it at least once; the generator (internal/demo/health.go)
// puts the condition in. ND001, ND004, ST001, ST006, ST009, PL001 and PL004
// do not yet: each would change many goldens (a node that is not ready, a pending
// claim, events, the operators) and is recorded as open in the ledger. BK001 does, since
// the demo has Velero backups and VMs that none of them selects.
func TestTheDemoClusterShowsTheT22ChecksItCan(t *testing.T) {
	got := map[string]int{}
	for _, f := range health.Run(demo.Snapshot()).Findings {
		got[f.CheckID]++
	}
	for _, id := range []string{"ND002", "ND003", "ND005", "ND006", "ST002", "ST003", "ST004", "ST005", "ST007", "ST008", "PL002", "PL003", "BK001"} {
		if got[id] == 0 {
			t.Errorf("%s never fires on the demo cluster", id)
		}
	}
}

// The lab's old volume snapshots of openshift-virtualization-os-images are boot
// sources a DataImportCron keeps; ST005 must not tell a person to delete them.
func TestTheLabsBootSourceSnapshotsAreNotOldSnapshots(t *testing.T) {
	b, err := fixtures.ReadFile("../../fixtures/lab-2026-11-21.tar.gz")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range health.Run(b.Snapshot()).Findings {
		if f.CheckID == "ST005" {
			t.Errorf("ST005 on the lab: %s", f.Message)
		}
	}
}
