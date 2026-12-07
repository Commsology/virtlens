package reports_test

import (
	"strings"
	"testing"
)

// The lab as captured on 21 November 2026: the KubeVirt snapshot list was read and holds none, the cluster does not
// serve backups.velero.io and a DataProtectionApplication exists. The count of VMs with a snapshot only rests on what was
// read, so it is 0, and only the Velero part is not known; the card says why.
func TestTheSnapshotOnlyCardCountsWhatWasReadWhenVeleroIsNotServed(t *testing.T) {
	w := bkWorld{
		vms:     []string{vmObj("prod", "web", ``, "Running"), vmObj("prod", "db", ``, "Running")},
		dpa:     []string{`{"metadata":{"namespace":"openshift-adp","name":"dpa"}}`},
		missing: []string{idBackups, idSchedules},
	}
	r := reportOf(t, w.snap(t))
	wantCard(t, r, "snapshot", 0)
	if c := cardOf(t, r, "snapshot"); !strings.Contains(c.Note, "does not serve backups.velero.io") {
		t.Errorf("the card does not say why backups are not known: %q", c.Note)
	}
	wantUnknownCard(t, r, "both", "does not serve backups.velero.io")
	wantUnknownCard(t, r, "backup", "does not serve backups.velero.io")
}

func TestTheSnapshotOnlyCardCountsTheSnapshotsReadWhenVeleroIsNotServed(t *testing.T) {
	w := bkWorld{
		vms:     []string{vmObj("prod", "web", ``, "Running"), vmObj("prod", "db", ``, "Running")},
		snaps:   []string{vmSnapObj("prod", "s", "web", true, -3)},
		dpa:     []string{`{"metadata":{"namespace":"openshift-adp","name":"dpa"}}`},
		missing: []string{idBackups, idSchedules},
	}
	r := reportOf(t, w.snap(t))
	wantCard(t, r, "snapshot", 1)
	if c := cardOf(t, r, "snapshot"); !strings.Contains(c.Note, "may also have a backup") {
		t.Errorf("the card does not say a counted VM may have a backup: %q", c.Note)
	}
}
