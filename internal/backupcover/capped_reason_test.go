package backupcover_test

import (
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/backupcover"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

func TestBackupCoverageSaysTheSnapshotsWereCappedNotThatRightsAreMissing(t *testing.T) {
	s := &snapshot.Snapshot{Scope: snapshot.Scope{FullRead: true, Refusals: []snapshot.Refusal{
		{Resource: snapshot.ResVMSnapshots, Verb: "list", Capped: 50000},
		{Resource: snapshot.ResVeleroBackups, Verb: "list", Capped: 50000},
	}}}
	a := backupcover.Assess(s)
	for name, why := range map[string]string{"snapshots": a.SnapshotsWhy, "velero": a.VeleroWhy} {
		if !strings.Contains(why, "more than 50000 objects, so VirtLens stopped reading it") || strings.Contains(why, "ights do not allow") {
			t.Errorf("%s: %q", name, why)
		}
	}
}
