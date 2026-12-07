package health

import (
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// BK001 once VirtLens reads Velero. The kind ids are written out, so a test does
// not depend on the constants it tests.
const (
	idVeleroBackups = "backups.velero.io"
	idDPA           = "dataprotectionapplications.oadp.openshift.io"
)

func noSnapshots(w *world) { delete(w.extra, snapshot.ResVMSnapshots) }

func dpa(w *world) {
	w.extra[idDPA] = []snapshot.Object{{"metadata": M{"namespace": "openshift-adp", "name": "dpa"}}}
}

func backup(phase string, age time.Duration, spec M) func(w *world) {
	return func(w *world) {
		w.extra[idVeleroBackups] = append(w.extra[idVeleroBackups], snapshot.Object{
			"metadata": M{"namespace": "openshift-adp", "name": "b"},
			"spec":     spec,
			"status":   M{"phase": phase, "startTimestamp": ago(age)},
		})
	}
}

var bk001Cases = []tcase{
	{name: "a recent completed Velero backup that selects the VM protects it", id: "BK001",
		edit: both(noSnapshots, backup("Completed", 5*time.Hour, M{"includedNamespaces": L{"prod"}})), findings: 0},
	{name: "a Velero backup 60 hours old does not", id: "BK001",
		edit: both(noSnapshots, backup("Completed", 60*time.Hour, M{"includedNamespaces": L{"prod"}})), findings: 1,
		in: said("no ready KubeVirt snapshot and no completed Velero backup", "48 hours", "prod/web", "does not read may protect it")},
	{name: "a Velero backup that failed does not", id: "BK001",
		edit: both(noSnapshots, backup("Failed", time.Hour, M{"includedNamespaces": L{"prod"}})), findings: 1},
	{name: "a Velero backup of another namespace does not", id: "BK001",
		edit: both(noSnapshots, backup("Completed", time.Hour, M{"includedNamespaces": L{"dev"}})), findings: 1},
	{name: "a Velero backup that leaves out VMs does not", id: "BK001",
		edit: both(noSnapshots, backup("Completed", time.Hour, M{"includedResources": L{"persistentvolumeclaims"}})), findings: 1},
	{name: "OADP installed and no backup made is a finding, not a notice", id: "BK001",
		edit: both(noSnapshots, dpa), findings: 1, in: said("no completed Velero backup")},
	{name: "a snapshot still protects a VM when backups are not read", id: "BK001",
		edit: both(dpa, func(w *world) { w.missing = []string{idVeleroBackups} }), findings: 0},
	{name: "cannot tell: OADP is installed and the cluster does not serve its backups", id: "BK001",
		edit: both(noSnapshots, dpa, func(w *world) { w.missing = []string{idVeleroBackups} }), findings: 0, notice: true},
	{name: "cannot tell: backups not readable", id: "BK001", edit: both(noSnapshots, refuse(idVeleroBackups)), findings: 0, notice: true},
	{name: "cannot tell: a limited user cannot read the namespace OADP runs in", id: "BK001",
		edit: both(noSnapshots, func(w *world) { w.scope = snapshot.Scope{Namespaces: []string{"prod"}} }), findings: 0, notice: true},
	{name: "cannot tell: a backup VirtLens cannot read the selection of", id: "BK001",
		edit: both(noSnapshots, backup("Completed", time.Hour, M{"includedNamespaces": L{"{prod,dev}"}})), findings: 0, notice: true},
}

func TestBK001ReadsVeleroBackups(t *testing.T) { runT22(t, bk001Cases) }

func TestBK001IsNotFoundForAKindTheBundleNeverCaptured(t *testing.T) {
	w := healthy()
	noSnapshots(w)
	dpa(w)
	s := w.snap()
	s.Unread = []string{idVeleroBackups}
	res := Run(s)
	for _, f := range res.Findings {
		if f.CheckID == "BK001" {
			t.Fatalf("a finding from a list that was never read: %s", f.Message)
		}
	}
	found := false
	for _, n := range res.Notices {
		if contains(n, "BK001") && contains(n, "not captured in this bundle") {
			found = true
		}
	}
	if !found {
		t.Errorf("no notice says the backups were not captured: %v", res.Notices)
	}
}

func TestBK001CarriesTheCaveatThatABackupMayNotHoldTheDisks(t *testing.T) {
	w := healthy()
	noSnapshots(w)
	findings, _ := w.run(t, "BK001")
	if len(findings) != 1 || !contains(findings[0].Fix, "may not hold its disks") {
		t.Errorf("%+v", findings)
	}
}

// The 48 hour window is pinned here too, not only in the report: the edge counts.
func TestBK001WindowEdgeForASnapshotAndForABackup(t *testing.T) {
	for _, c := range []struct {
		age      time.Duration
		findings int
	}{{47*time.Hour + 54*time.Minute, 0}, {48 * time.Hour, 0}, {48*time.Hour + 6*time.Minute, 1}} {
		snap := healthy()
		snap.extra[snapshot.ResVMSnapshots] = []snapshot.Object{{"metadata": M{"namespace": "prod", "name": "s"}, "spec": M{"source": M{"kind": "VirtualMachine", "name": "web"}},
			"status": M{"readyToUse": true, "creationTime": ago(c.age)}}}
		if f, _ := snap.run(t, "BK001"); len(f) != c.findings {
			t.Errorf("a snapshot %s old: %d findings, want %d", c.age, len(f), c.findings)
		}
		bk := healthy()
		both(noSnapshots, backup("Completed", c.age, M{"includedNamespaces": L{"prod"}}))(bk)
		if f, _ := bk.run(t, "BK001"); len(f) != c.findings {
			t.Errorf("a backup %s old: %d findings, want %d", c.age, len(f), c.findings)
		}
	}
}
