package reports_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/reports"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

// Kind ids written out, so a test does not depend on the constants it tests.
const (
	idVRG    = "volumereplicationgroups.ramendr.openshift.io"
	idVR     = "volumereplications.replication.storage.openshift.io"
	idVRC    = "volumereplicationclasses.replication.storage.openshift.io"
	idPolicy = "policies.config.kio.kasten.io"
	idRP     = "restorepoints.apps.kio.kasten.io"
	idPVC    = "persistentvolumeclaims"
	idSC     = "storageclasses.storage.k8s.io"
	idPods   = "pods"
)

const (
	seenNothing = "No DR or backup VirtLens can see"
	notKnown    = "Not known"
)

func drVM(ns, name string, claims ...string) string {
	var vols []string
	for _, c := range claims {
		vols = append(vols, fmt.Sprintf(`{"name":%q,"persistentVolumeClaim":{"claimName":%q}}`, c, c))
	}
	return fmt.Sprintf(`{"metadata":{"name":%q,"namespace":%q,"creationTimestamp":"2026-01-01T00:00:00Z"},"spec":{"runStrategy":"Always","template":{"spec":{"volumes":[%s]}}},"status":{"printableStatus":"Running"}}`,
		name, ns, strings.Join(vols, ","))
}

func drVRG(ns string, syncAgo time.Duration, protected string, claims ...string) string {
	var pvcs []string
	for _, c := range claims {
		pvcs = append(pvcs, fmt.Sprintf(`{"namespace":%q,"name":%q,"lastSyncTime":%q,"conditions":[{"type":"DataProtected","status":%q,"reason":"Replicated"}]}`, ns, c, now.Add(-syncAgo).Format(time.RFC3339), protected))
	}
	return fmt.Sprintf(`{"metadata":{"name":"g","namespace":%q},"spec":{"replicationState":"primary","async":{"schedulingInterval":"5m"}},"status":{"state":"Primary","protectedPVCs":[%s]}}`, ns, strings.Join(pvcs, ","))
}

type drWorld struct {
	objs    map[string][]string
	missing []string
	unread  []string
	scope   snapshot.Scope
}

func newDR(vms ...string) *drWorld {
	return &drWorld{objs: map[string][]string{snapshot.ResVMs: vms}, scope: snapshot.Scope{FullRead: true}}
}

func (w *drWorld) add(id string, items ...string) *drWorld {
	w.objs[id] = append(w.objs[id], items...)
	return w
}

func (w *drWorld) snap(t *testing.T) *snapshot.Snapshot {
	t.Helper()
	s := &snapshot.Snapshot{TakenAt: now, Scope: w.scope, Missing: w.missing, Unread: w.unread, Objects: map[string][]snapshot.Object{}}
	for id, items := range w.objs {
		s.Objects[id] = parse(t, items...)
	}
	return s
}

func (w *drWorld) rows(t *testing.T) map[string]map[string]tables.Cell {
	t.Helper()
	tbl, ok := tables.Get("drStatus")
	if !ok {
		t.Fatal("no drStatus table is registered")
	}
	out := map[string]map[string]tables.Cell{}
	for _, r := range tbl.Rows(w.snap(t)) {
		out[r.ID] = r.Cells
	}
	return out
}

func (w *drWorld) report(t *testing.T) reports.Report {
	t.Helper()
	r, ok := reports.Build(w.snap(t), "drStatus", reports.Rates{})
	if !ok {
		t.Fatal("no drStatus report")
	}
	return r
}

func TestTheDRStatusTableHasTheColumnsTheDataModelNames(t *testing.T) {
	tbl, ok := tables.Get("drStatus")
	if !ok {
		t.Fatal("no drStatus table")
	}
	for _, k := range []string{"vm", "namespace", "status", "seen", "regional", "role", "group", "interval", "lastSync", "protected", "cloneDisks",
		"kasten", "kastenPolicies", "kastenRestorePoint", "kastenExport", "brs", "oadp", "oadpLast", "reason"} {
		if _, ok := tbl.Column(k); !ok {
			t.Errorf("no column %q", k)
		}
	}
	if len(tbl.Optional) < 8 {
		t.Errorf("only %d optional kinds are named, so a missing kind has nothing to say", len(tbl.Optional))
	}
}

// A VM that no DR or backup VirtLens can read covers is "No DR or backup VirtLens can see", never "not protected".
func TestAVMNothingWasFoundForReadsNoDROrBackupVirtLensCanSeeWithWhatIsAndIsNotRead(t *testing.T) {
	w := newDR(drVM("prod", "web", "web-disk")).add(idVRG, drVRG("other", time.Minute, "True", "x")).add(idPolicy, `{"metadata":{"name":"p","namespace":"kasten-io"},"spec":{"selector":{"matchLabels":{"k10.kasten.io/appNamespace":"dev"}},"actions":[{"action":"backup"}]},"status":{"validation":"Success"}}`).
		add(idPods, `{"metadata":{"name":"p","namespace":"prod"}}`).add("dataprotectionapplications.oadp.openshift.io", `{"metadata":{"name":"d","namespace":"openshift-adp"}}`)
	row := w.rows(t)["prod/web"]
	if row["seen"] != seenNothing {
		t.Errorf("seen %v", row["seen"])
	}
	rep := w.report(t)
	all := strings.ToLower(strings.Join(append(append(rep.Sentences, rep.Notes...), fmt.Sprint(row)), " "))
	for _, bad := range []string{"not protected", "unprotected", "not backed up", "no backup"} {
		if strings.Contains(strings.ReplaceAll(all, "no dr or backup virtlens can see", ""), bad) {
			t.Errorf("the page says %q", bad)
		}
	}
	text := strings.Join(rep.Notes, " ")
	for _, want := range []string{"volume replication groups", "Kasten", "snapshots", "OADP", "does not read", "DRPlacementControl", "IBM Cloud Backup and Recovery", "Veeam", "Cohesity", "Trilio", "RackWare"} {
		if !strings.Contains(text, want) {
			t.Errorf("the notes do not say %q: %s", want, text)
		}
	}
}

func TestARegionalDRRowShowsStateRoleScheduleLastSyncAndHealthWithoutAnyRecoveryClaim(t *testing.T) {
	w := newDR(drVM("prod", "web", "web-disk")).add(idVRG, drVRG("prod", 3*time.Minute, "True", "web-disk"))
	row := w.rows(t)["prod/web"]
	for k, want := range map[string]any{"regional": "In a replication group", "role": "Primary", "group": "g", "interval": "5m", "protected": "True"} {
		if row[k] != want {
			t.Errorf("%s = %v, want %v", k, row[k], want)
		}
	}
	if row["lastSync"] != now.Add(-3*time.Minute).Format(time.RFC3339) {
		t.Errorf("lastSync %v", row["lastSync"])
	}
	if !strings.Contains(fmt.Sprint(row["seen"]), "Regional DR") {
		t.Errorf("seen %v", row["seen"])
	}
	tbl, _ := tables.Get("drStatus")
	for _, k := range []string{"regional", "lastSync", "protected"} {
		c, _ := tbl.Column(k)
		low := strings.ToLower(c.Help)
		if strings.Contains(low, "rpo") || strings.Contains(low, "recovery point objective") && !strings.Contains(low, "never states a recovery point objective") {
			t.Errorf("%s help claims a recovery point objective: %s", k, c.Help)
		}
	}
	c, _ := tbl.Column("regional")
	if !strings.Contains(c.Help, "not proof") {
		t.Errorf("the regional column does not say a listed disk is not proof of recovery: %s", c.Help)
	}
}

func TestMissingFactsAreNotZeroOrHealthy(t *testing.T) {
	g := `{"metadata":{"name":"g","namespace":"prod"},"spec":{},"status":{"protectedPVCs":[{"namespace":"prod","name":"web-disk"}]}}`
	row := newDR(drVM("prod", "web", "web-disk")).add(idVRG, g).rows(t)["prod/web"]
	for _, k := range []string{"role", "interval", "lastSync", "protected"} {
		if row[k] != nil {
			t.Errorf("%s = %v, want nothing (not known)", k, row[k])
		}
	}
}

func TestACloneDiskWithoutForcedFlatteningIsNamedInTheRow(t *testing.T) {
	w := newDR(drVM("prod", "web", "web-disk")).add(idVRG, drVRG("prod", time.Minute, "False", "web-disk")).
		add(idSC, `{"metadata":{"name":"rbd"},"provisioner":"openshift-storage.rbd.csi.ceph.com"}`).
		add(idPVC, `{"metadata":{"name":"web-disk","namespace":"prod"},"spec":{"storageClassName":"rbd","dataSourceRef":{"kind":"VolumeSnapshot","name":"gold"}}}`).
		add(idVR, `{"metadata":{"name":"web-disk","namespace":"prod"},"spec":{"volumeReplicationClass":"c","dataSource":{"kind":"PersistentVolumeClaim","name":"web-disk"}}}`).
		add(idVRC, `{"metadata":{"name":"c"},"spec":{"provisioner":"openshift-storage.rbd.csi.ceph.com","parameters":{}}}`)
	got, _ := w.rows(t)["prod/web"]["cloneDisks"].(string)
	if !strings.Contains(got, "web-disk") || !strings.Contains(got, "flattenMode") {
		t.Errorf("cloneDisks %q", got)
	}
}

func TestAKastenRowShowsItsPoliciesLatestRestorePointAndExport(t *testing.T) {
	w := newDR(drVM("prod", "web")).
		add(idPolicy, `{"metadata":{"name":"daily","namespace":"kasten-io"},"spec":{"selector":{"matchLabels":{"k10.kasten.io/appNamespace":"prod"}},"actions":[{"action":"backup"},{"action":"export","exportParameters":{"profile":{"name":"cos"}}}]},"status":{"validation":"Success"}}`).
		add(idRP, fmt.Sprintf(`{"metadata":{"name":"r","namespace":"prod","labels":{"k10.kasten.io/appName":"web","k10.kasten.io/appNamespace":"prod","k10.kasten.io/appType":"virtualMachine"}},"status":{"state":"Bound","actionTime":%q}}`, now.Add(-2*time.Hour).Format(time.RFC3339)))
	row := w.rows(t)["prod/web"]
	if row["kasten"] != "A policy selects it" || row["kastenPolicies"] != "daily" || row["kastenExport"] != "cos" || row["kastenRestorePoint"] != now.Add(-2*time.Hour).Format(time.RFC3339) {
		t.Errorf("%v", row)
	}
	if !strings.Contains(fmt.Sprint(row["seen"]), "Kasten") {
		t.Errorf("seen %v", row["seen"])
	}
}

func TestIBMCloudBackupAndRecoveryIsNeverACoverage(t *testing.T) {
	row := newDR(drVM("prod", "web")).add(idPods, `{"metadata":{"name":"p","namespace":"ibm-brs-data-source-connector"}}`).rows(t)["prod/web"]
	if row["brs"] != "Not visible from the cluster" || row["seen"] != seenNothing {
		t.Errorf("%v", row)
	}
}

func TestAKindTheClusterDoesNotServeOrABundleNeverCapturedIsNotInstalledOrNotKnown(t *testing.T) {
	w := newDR(drVM("prod", "web", "web-disk"))
	w.missing = []string{idVRG, idPolicy, idRP}
	row := w.rows(t)["prod/web"]
	if row["regional"] != "Not installed" || row["kasten"] != "Not installed" {
		t.Errorf("%v", row)
	}
	w.missing, w.unread = nil, []string{idVRG, idPolicy}
	row = w.rows(t)["prod/web"]
	if row["regional"] != notKnown || row["kasten"] != notKnown || row["seen"] != notKnown {
		t.Errorf("%v", row)
	}
	if got, _ := row["reason"].(string); !strings.Contains(got, "not captured") {
		t.Errorf("reason %q", got)
	}
}

func TestTheDRStatusReportCountsWhatIsReadAndSaysWhatIsNot(t *testing.T) {
	w := newDR(drVM("prod", "web", "web-disk"), drVM("prod", "db", "db-disk"), drVM("dev", "x")).
		add(idVRG, drVRG("prod", time.Minute, "True", "web-disk")).
		add(idPolicy, `{"metadata":{"name":"daily","namespace":"kasten-io"},"spec":{"selector":{"matchLabels":{"k10.kasten.io/appNamespace":"dev"}},"actions":[{"action":"backup"}]},"status":{"validation":"Success"}}`)
	rep := w.report(t)
	counts := map[string]*int64{}
	for _, c := range rep.Summary.Cards {
		counts[c.ID] = c.Value
	}
	want := map[string]int64{"vms": 3, "regional": 1, "kasten": 1}
	for id, n := range want {
		if counts[id] == nil || *counts[id] != n {
			t.Errorf("card %s = %v, want %d", id, counts[id], n)
		}
	}
	if len(rep.Sentences) == 0 {
		t.Fatal("no summary")
	}
	joined := strings.Join(rep.Sentences, " ")
	for _, want := range []string{"Regional DR", "Kasten", "IBM Cloud Backup and Recovery", "does not read"} {
		if !strings.Contains(joined, want) {
			t.Errorf("the summary does not say %q: %s", want, joined)
		}
	}
}

func TestACardForAProductThatCouldNotBeReadIsNotKnownNotZero(t *testing.T) {
	w := newDR(drVM("prod", "web", "web-disk"))
	w.unread = []string{idVRG, idPolicy}
	for _, c := range w.report(t).Summary.Cards {
		if (c.ID == "regional" || c.ID == "kasten") && (c.Value != nil || c.Reason == "") {
			t.Errorf("card %s = %v (%q)", c.ID, c.Value, c.Reason)
		}
	}
}

func TestAProductThatIsNotInstalledCountsZeroAsAKnownFact(t *testing.T) {
	w := newDR(drVM("prod", "web", "web-disk"))
	w.missing = []string{idVRG, idPolicy, idRP}
	for _, c := range w.report(t).Summary.Cards {
		if (c.ID == "regional" || c.ID == "kasten") && (c.Value == nil || *c.Value != 0) {
			t.Errorf("card %s = %v", c.ID, c.Value)
		}
	}
	joined := strings.Join(w.report(t).Sentences, " ")
	if !strings.Contains(joined, "Regional DR is not installed") || !strings.Contains(joined, "Kasten is not installed") {
		t.Errorf("%s", joined)
	}
}

func TestALimitedUsersReportSaysItCoversTheirNamespaces(t *testing.T) {
	w := newDR(drVM("prod", "web"))
	w.scope = snapshot.Scope{Namespaces: []string{"prod"}}
	if got := w.report(t).Scope; got == "" {
		t.Error("no scope sentence")
	}
}

func TestTheDRStatusReportIsOneOfTheReportsTheAPIServes(t *testing.T) {
	if r, ok := reports.Build(newDR().snap(t), "drStatus", reports.Rates{}); !ok || r.ID != "drStatus" || r.Title == "" {
		t.Errorf("%+v %v", r, ok)
	}
}

func TestAPausedOrOnDemandKastenPolicyIsNotCountedAsSelectingTheVMAndTheNotesSayHotPlugIsNotRead(t *testing.T) {
	w := newDR(drVM("prod", "web"), drVM("dev", "x")).
		add(idPolicy, `{"metadata":{"name":"p","namespace":"kasten-io"},"spec":{"paused":true,"frequency":"@daily","selector":{"matchLabels":{"k10.kasten.io/appNamespace":"prod"}},"actions":[{"action":"backup"}]},"status":{"validation":"Success"}}`,
			`{"metadata":{"name":"q","namespace":"kasten-io"},"spec":{"frequency":"@daily","selector":{"matchLabels":{"k10.kasten.io/appNamespace":"dev"}},"actions":[{"action":"backup"}]},"status":{"validation":"Success"}}`)
	if row := w.rows(t)["prod/web"]; row["kasten"] != "A policy selects it, but it takes no scheduled backups" || row["seen"] != seenNothing {
		t.Errorf("%v", row)
	}
	for _, c := range w.report(t).Summary.Cards {
		if c.ID == "kasten" && (c.Value == nil || *c.Value != 1) {
			t.Errorf("the Kasten card counts %v, want 1 (the active policy only)", c.Value)
		}
	}
	if text := strings.Join(w.report(t).Notes, " "); !strings.Contains(text, "hot-plugged") {
		t.Errorf("the notes do not say hot-plugged volumes are not read: %s", text)
	}
}

func TestACloneDiskTheGroupReportsInSyncIsNotNamedInTheRow(t *testing.T) {
	w := newDR(drVM("prod", "web", "web-disk")).add(idVRG, drVRG("prod", time.Minute, "True", "web-disk")).
		add(idSC, `{"metadata":{"name":"rbd"},"provisioner":"openshift-storage.rbd.csi.ceph.com"}`).
		add(idPVC, `{"metadata":{"name":"web-disk","namespace":"prod"},"spec":{"storageClassName":"rbd","dataSourceRef":{"kind":"VolumeSnapshot","name":"gold"}}}`).
		add(idVR, `{"metadata":{"name":"web-disk","namespace":"prod"},"spec":{"volumeReplicationClass":"c","dataSource":{"kind":"PersistentVolumeClaim","name":"web-disk"}}}`).
		add(idVRC, `{"metadata":{"name":"c"},"spec":{"provisioner":"openshift-storage.rbd.csi.ceph.com","parameters":{}}}`)
	if got := w.rows(t)["prod/web"]["cloneDisks"]; got != nil {
		t.Errorf("cloneDisks %v", got)
	}
}
