package health

import (
	"testing"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

func TestTheFleetLineCountsOnlyTheVMsInTheSnapshot(t *testing.T) {
	win := func(vm, vmi map[string]any) {
		set(vmi, M{"id": "mswindows", "name": "Microsoft Windows"}, "status", "guestOSInfo")
	}
	w := healthy()
	win(w.vm, w.vmi)
	w.addVM(w.clone("other", "win2", win))
	w.addVM(w.clone("other", "win3", win))
	count := func(s *snapshot.Snapshot) int {
		for _, f := range Run(s).Findings {
			if f.CheckID == "VM011" {
				return len(f.Related)
			}
		}
		return 0
	}
	if got := count(w.snap()); got != 3 {
		t.Fatalf("full snapshot: %d VMs on the line, want 3", got)
	}
	limited := w.snap()
	var keep []snapshot.Object
	for _, o := range limited.Objects[snapshot.ResVMs] {
		if o.Str("metadata", "namespace") == "prod" {
			keep = append(keep, o)
		}
	}
	limited.Objects[snapshot.ResVMs] = keep
	if got := count(limited); got != 1 {
		t.Errorf("limited snapshot: %d VMs on the line, want 1", got)
	}
}

func TestFindingsComeWorstFirstAndNoDataIsNeverHealthy(t *testing.T) {
	w := healthy()
	w.nosamp = true
	del(w.vmi, "spec", "domain", "resources")
	del(w.vm, "spec", "template", "spec", "domain", "resources")
	set(w.vm, "ErrImagePull", "status", "printableStatus")
	res := Run(w.snap())
	if len(res.Findings) < 2 || res.Findings[0].Severity != SevError {
		t.Fatalf("findings are not worst first: %+v", res.Findings)
	}
	if len(res.Notices) == 0 {
		t.Error("a snapshot with no metrics gave no notice")
	}
}

func TestAHealthyClusterGivesNoFindingsAndOnlyTheStandingCertificateNotice(t *testing.T) {
	res := Run(healthy().snap())
	// CT001 always says which certificates it did not read (they are in Secrets), so there is exactly that notice.
	if len(res.Findings) != 0 || len(res.Notices) != 1 || res.Notices[0] != StandingCT001Notice {
		t.Fatalf("findings %+v, notices %v", res.Findings, res.Notices)
	}
}

func TestANilSnapshotGivesNothing(t *testing.T) {
	if res := Run(nil); len(res.Findings) != 0 || len(res.Notices) != 0 {
		t.Fatalf("%+v", res)
	}
}
