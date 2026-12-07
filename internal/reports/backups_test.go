package reports_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/reports"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

// Kind ids written out, so a test does not depend on the constants it tests.
const (
	idBackups   = "backups.velero.io"
	idSchedules = "schedules.velero.io"
	idVMSnaps   = "virtualmachinesnapshots.snapshot.kubevirt.io"
	idDPA       = "dataprotectionapplications.oadp.openshift.io"
)

// The wording a person sees. A VM nothing was found for is "no backup VirtLens can
// see", never "not backed up": it may be protected by a tool VirtLens does not read.
const (
	covBoth     = "Snapshot and backup"
	covSnapshot = "Snapshot"
	covBackup   = "Backup"
	covNone     = "No recent backup VirtLens can see"
	covUnknown  = "Not known"
)

func hoursAgo(h float64) string {
	return now.Add(-time.Duration(h * float64(time.Hour))).Format(time.RFC3339)
}

func vmObj(ns, name, labels, status string) string {
	return fmt.Sprintf(`{"metadata":{"name":%q,"namespace":%q,"labels":{%s},"creationTimestamp":"2026-01-01T00:00:00Z"},"spec":{"runStrategy":"Always"},"status":{"printableStatus":%q}}`, name, ns, labels, status)
}

func vmSnapObj(ns, name, vm string, ready bool, hours float64) string {
	return fmt.Sprintf(`{"metadata":{"namespace":%q,"name":%q},"spec":{"source":{"kind":"VirtualMachine","name":%q}},"status":{"readyToUse":%t,"creationTime":%q}}`, ns, name, vm, ready, hoursAgo(hours))
}

// backupObj is a Velero Backup in openshift-adp. spec is the inside of its "spec" object.
func backupObj(name, phase string, startHours float64, schedule, location, spec string) string {
	labels := ""
	if schedule != "" {
		labels += fmt.Sprintf(`"velero.io/schedule-name":%q,`, schedule)
	}
	labels += fmt.Sprintf(`"velero.io/storage-location":%q`, location)
	done := ""
	if phase == "Completed" || phase == "PartiallyFailed" || phase == "Failed" {
		done = fmt.Sprintf(`,"completionTimestamp":%q`, hoursAgo(startHours-0.5))
	}
	return fmt.Sprintf(`{"metadata":{"name":%q,"namespace":"openshift-adp","creationTimestamp":%q,"labels":{%s}},"spec":{"storageLocation":%q%s},"status":{"phase":%q,"startTimestamp":%q%s}}`,
		name, hoursAgo(startHours), labels, location, spec, phase, hoursAgo(startHours), done)
}

func scheduleObj(name string, paused bool, template string) string {
	return fmt.Sprintf(`{"metadata":{"name":%q,"namespace":"openshift-adp","creationTimestamp":"2026-10-01T00:00:00Z"},"spec":{"schedule":"0 2 * * *","paused":%t,"template":{%s}},"status":{"phase":"Enabled"}}`, name, paused, template)
}

type bkWorld struct {
	vms, snaps, backups, schedules, dpa []string
	missing                             []string
	scope                               snapshot.Scope
	takenAt                             time.Time
}

func (w bkWorld) snap(t *testing.T) *snapshot.Snapshot {
	t.Helper()
	sc := w.scope
	if !sc.FullRead && sc.Namespaces == nil && len(sc.Refusals) == 0 {
		sc.FullRead = true
	}
	at := w.takenAt
	if at.IsZero() {
		at = now
	}
	return &snapshot.Snapshot{TakenAt: at, Scope: sc, Missing: w.missing, Objects: map[string][]snapshot.Object{
		snapshot.ResVMs: parse(t, w.vms...), idVMSnaps: parse(t, w.snaps...), idBackups: parse(t, w.backups...),
		idSchedules: parse(t, w.schedules...), idDPA: parse(t, w.dpa...),
	}}
}

func (w bkWorld) rows(t *testing.T) map[string]map[string]tables.Cell {
	t.Helper()
	tbl, ok := tables.Get("backups")
	if !ok {
		t.Fatal("no backups table is registered")
	}
	out := map[string]map[string]tables.Cell{}
	for _, r := range tbl.Rows(w.snap(t)) {
		out[r.ID] = r.Cells
	}
	return out
}

func (w bkWorld) coverage(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{}
	for id, c := range w.rows(t) {
		s, _ := c["coverage"].(string)
		out[id] = s
	}
	return out
}

func wantCoverage(t *testing.T, got map[string]string, want map[string]string) {
	t.Helper()
	for id, w := range want {
		if got[id] != w {
			t.Errorf("%s: coverage %q, want %q", id, got[id], w)
		}
	}
	if len(got) != len(want) {
		t.Errorf("%d rows, want %d: %v", len(got), len(want), got)
	}
}

const (
	nightlySpec = `,"includedNamespaces":["prod"],"labelSelector":{"matchExpressions":[{"key":"app","operator":"In","values":["web"]}]}`
	goldSpec    = `,"includedNamespaces":["prod"],"labelSelector":{"matchLabels":{"tier":"gold"}}`
)

// Worked out by hand. The snapshot was taken at 12:00 on 20 November; the window is 48 hours.
//
//	VM        newest ready snapshot   Velero backups that select it (Completed, hours old)   coverage
//	prod/web  10 h                    nightly 20 h (prod, app In web)                        Snapshot and backup
//	prod/db   none                    gold 30 h (prod, tier=gold); gold-failed 5 h is Failed Backup
//	dev/build 60 h                    stale-dev 70 h (dev)                                   No recent backup VirtLens can see
//	dev/test  none                    no-vms 1 h (dev) lists only claims, so not VMs         No recent backup VirtLens can see
//	data/wh   none                    none                                                   No recent backup VirtLens can see
//	edge/kiosk 3 h                    none                                                   Snapshot
func richWorld() bkWorld {
	return bkWorld{
		vms: []string{
			vmObj("prod", "web", `"app":"web"`, "Running"), vmObj("prod", "db", `"app":"db","tier":"gold"`, "Running"),
			vmObj("dev", "build", ``, "Running"), vmObj("dev", "test", ``, "Stopped"),
			vmObj("data", "wh", ``, "Running"), vmObj("edge", "kiosk", ``, "Running"),
		},
		snaps: []string{
			vmSnapObj("prod", "web-snap", "web", true, 10), vmSnapObj("dev", "build-snap", "build", true, 60), vmSnapObj("edge", "kiosk-snap", "kiosk", true, 3),
		},
		backups: []string{
			backupObj("nightly-1", "Completed", 20, "nightly", "default", nightlySpec),
			backupObj("gold-1", "Completed", 30, "", "default", goldSpec),
			backupObj("gold-failed", "Failed", 5, "", "default", goldSpec),
			backupObj("stale-dev", "Completed", 70, "", "default", `,"includedNamespaces":["dev"]`),
			backupObj("no-vms", "Completed", 1, "", "default", `,"includedNamespaces":["dev"],"includedResources":["persistentvolumeclaims"]`),
		},
		schedules: []string{
			scheduleObj("nightly", false, `"includedNamespaces":["prod"],"labelSelector":{"matchExpressions":[{"key":"app","operator":"In","values":["web"]}]}`),
			scheduleObj("dev-weekly", true, `"includedNamespaces":["dev"]`),
		},
		dpa: []string{`{"metadata":{"namespace":"openshift-adp","name":"dpa"}}`},
	}
}

func TestBackupCoverageOfTheHandCalculatedWorld(t *testing.T) {
	wantCoverage(t, richWorld().coverage(t), map[string]string{
		"prod/web": covBoth, "prod/db": covBackup, "dev/build": covNone, "dev/test": covNone, "data/wh": covNone, "edge/kiosk": covSnapshot,
	})
}

func TestTheLatestBackupIsShownWithItsPhaseAndOnlyACompletedOneCovers(t *testing.T) {
	rows := richWorld().rows(t)
	db := rows["prod/db"]
	// gold-failed started 5 h ago and Failed: it is the latest, and it does not cover. gold-1 does.
	if db["backup"] != "gold-failed" || db["backupPhase"] != "Failed" {
		t.Errorf("latest backup of prod/db = %v (%v), want gold-failed Failed", db["backup"], db["backupPhase"])
	}
	if db["lastCompleted"] != hoursAgo(30) {
		t.Errorf("last completed backup of prod/db = %v, want %s", db["lastCompleted"], hoursAgo(30))
	}
	if db["location"] != "default" {
		t.Errorf("storage location = %v", db["location"])
	}
	web := rows["prod/web"]
	if web["backup"] != "nightly-1" || web["backupPhase"] != "Completed" || web["schedule"] != "nightly" {
		t.Errorf("prod/web backup %v %v schedule %v", web["backup"], web["backupPhase"], web["schedule"])
	}
	if web["snapshot"] != hoursAgo(10) || web["snapshotAge"] != int64(10*3600) {
		t.Errorf("prod/web snapshot %v age %v", web["snapshot"], web["snapshotAge"])
	}
	wh := rows["data/wh"]
	for _, k := range []string{"backup", "backupPhase", "lastCompleted", "location", "schedule", "snapshot"} {
		if wh[k] != nil {
			t.Errorf("data/wh %s = %v, want empty: nothing was found", k, wh[k])
		}
	}
}

func TestAScheduleCoversTheVMsItsTemplateSelectsAndAPausedOneSaysSo(t *testing.T) {
	rows := richWorld().rows(t)
	if rows["prod/web"]["schedule"] != "nightly" {
		t.Errorf("prod/web schedule = %v", rows["prod/web"]["schedule"])
	}
	if rows["prod/db"]["schedule"] != nil {
		t.Errorf("prod/db is not selected by the nightly template (app In web): %v", rows["prod/db"]["schedule"])
	}
	for _, id := range []string{"dev/build", "dev/test"} {
		if rows[id]["schedule"] != "dev-weekly (paused)" {
			t.Errorf("%s schedule = %v, want the paused schedule named as paused", id, rows[id]["schedule"])
		}
	}
}

func TestAnythingExceptACompletedBackupInsideTheWindowIsNotCoverage(t *testing.T) {
	for _, phase := range []string{"New", "FailedValidation", "InProgress", "WaitingForPluginOperations", "Finalizing", "PartiallyFailed", "Failed", "Deleting"} {
		w := bkWorld{vms: []string{vmObj("prod", "web", ``, "Running")},
			backups: []string{backupObj("b", phase, 2, "", "default", `,"includedNamespaces":["prod"]`)}}
		if got := w.coverage(t)["prod/web"]; got != covNone {
			t.Errorf("phase %s: coverage %q, want %q", phase, got, covNone)
		}
	}
	w := bkWorld{vms: []string{vmObj("prod", "web", ``, "Running")},
		backups: []string{backupObj("b", "Completed", 2, "", "default", `,"includedNamespaces":["prod"]`)}}
	if got := w.coverage(t)["prod/web"]; got != covBackup {
		t.Errorf("a completed backup: coverage %q, want %q", got, covBackup)
	}
}

func TestTheWindowIs48HoursAndItsEdgeCounts(t *testing.T) {
	for _, c := range []struct {
		hours float64
		want  string
	}{{47.9, covBoth}, {48, covBoth}, {48.1, covNone}} {
		w := bkWorld{vms: []string{vmObj("prod", "web", ``, "Running")},
			snaps:   []string{vmSnapObj("prod", "s", "web", true, c.hours)},
			backups: []string{backupObj("b", "Completed", c.hours, "", "default", `,"includedNamespaces":["prod"]`)}}
		got := w.coverage(t)["prod/web"]
		if got != c.want {
			t.Errorf("%.1f hours old: %q, want %q", c.hours, got, c.want)
		}
	}
}

func TestASnapshotThatIsNotReadyDoesNotCover(t *testing.T) {
	w := bkWorld{vms: []string{vmObj("prod", "web", ``, "Running")}, snaps: []string{vmSnapObj("prod", "s", "web", false, 1)}}
	if got := w.coverage(t)["prod/web"]; got != covNone {
		t.Errorf("coverage %q", got)
	}
	// A volume snapshot (source kind is not a VirtualMachine) is not a VM snapshot.
	other := `{"metadata":{"namespace":"prod","name":"o"},"spec":{"source":{"kind":"Other","name":"web"}},"status":{"readyToUse":true,"creationTime":"` + hoursAgo(1) + `"}}`
	w.snaps = []string{other}
	if got := w.coverage(t)["prod/web"]; got != covNone {
		t.Errorf("a snapshot of another kind covered the VM: %q", got)
	}
}

// What a Velero backup or schedule selects: Velero's own rules for namespaces, labels and resources.
func TestWhichVMsABackupSelects(t *testing.T) {
	web := vmObj("prod", "web", `"app":"web","tier":"gold"`, "Running")
	cases := []struct {
		name, spec, want string
	}{
		{"no namespaces listed means every namespace", ``, covBackup},
		{"the namespace is listed", `,"includedNamespaces":["prod"]`, covBackup},
		{"another namespace is listed", `,"includedNamespaces":["dev"]`, covNone},
		{"star is every namespace", `,"includedNamespaces":["*"]`, covBackup},
		{"the namespace is excluded", `,"excludedNamespaces":["prod"]`, covNone},
		{"excluded wins over included", `,"includedNamespaces":["prod"],"excludedNamespaces":["prod"]`, covNone},
		{"a pattern that matches", `,"includedNamespaces":["pr*"]`, covBackup},
		{"a pattern that does not match", `,"includedNamespaces":["data-*"]`, covNone},
		{"a question mark pattern", `,"includedNamespaces":["pro?"]`, covBackup},
		{"a pattern VirtLens cannot read", `,"includedNamespaces":["{prod,dev}"]`, covUnknown},
		{"labels match", `,"labelSelector":{"matchLabels":{"app":"web"}}`, covBackup},
		{"labels do not match", `,"labelSelector":{"matchLabels":{"app":"db"}}`, covNone},
		{"every label must match", `,"labelSelector":{"matchLabels":{"app":"web","tier":"silver"}}`, covNone},
		{"In", `,"labelSelector":{"matchExpressions":[{"key":"app","operator":"In","values":["db","web"]}]}`, covBackup},
		{"In without the value", `,"labelSelector":{"matchExpressions":[{"key":"app","operator":"In","values":["db"]}]}`, covNone},
		{"NotIn", `,"labelSelector":{"matchExpressions":[{"key":"app","operator":"NotIn","values":["db"]}]}`, covBackup},
		{"NotIn the value", `,"labelSelector":{"matchExpressions":[{"key":"app","operator":"NotIn","values":["web"]}]}`, covNone},
		{"Exists", `,"labelSelector":{"matchExpressions":[{"key":"tier","operator":"Exists"}]}`, covBackup},
		{"Exists without the key", `,"labelSelector":{"matchExpressions":[{"key":"zone","operator":"Exists"}]}`, covNone},
		{"DoesNotExist", `,"labelSelector":{"matchExpressions":[{"key":"zone","operator":"DoesNotExist"}]}`, covBackup},
		{"DoesNotExist but it does", `,"labelSelector":{"matchExpressions":[{"key":"tier","operator":"DoesNotExist"}]}`, covNone},
		{"an operator VirtLens does not know", `,"labelSelector":{"matchExpressions":[{"key":"tier","operator":"Gt","values":["1"]}]}`, covUnknown},
		{"any one of the or-selectors", `,"orLabelSelectors":[{"matchLabels":{"app":"db"}},{"matchLabels":{"app":"web"}}]`, covBackup},
		{"none of the or-selectors", `,"orLabelSelectors":[{"matchLabels":{"app":"db"}},{"matchLabels":{"app":"cache"}}]`, covNone},
		{"resources unset means all", ``, covBackup},
		{"VMs listed by name", `,"includedResources":["virtualmachines.kubevirt.io","persistentvolumeclaims"]`, covBackup},
		{"VMs listed by short plural", `,"includedResources":["virtualmachines"]`, covBackup},
		{"star resources", `,"includedResources":["*"]`, covBackup},
		{"VMs listed by their short name", `,"includedResources":["vm"]`, covBackup},
		{"VMs listed by the plural short name", `,"includedResources":["vms"]`, covBackup},
		{"a namespace pattern that is not a pattern", `,"includedNamespaces":["pr["]`, covUnknown},
		{"VMs not among the listed resources", `,"includedResources":["persistentvolumeclaims","configmaps"]`, covNone},
		{"VMs excluded", `,"excludedResources":["virtualmachines.kubevirt.io"]`, covNone},
		{"namespace-scoped list without VMs", `,"includedNamespaceScopedResources":["secrets"]`, covNone},
		{"namespace-scoped list with VMs", `,"includedNamespaceScopedResources":["virtualmachines.kubevirt.io"]`, covBackup},
		{"namespace-scoped exclusion of VMs", `,"excludedNamespaceScopedResources":["virtualmachines.kubevirt.io"]`, covNone},
		{"a resource pattern VirtLens cannot read", `,"includedResources":["*.kubevirt.io"]`, covUnknown},
	}
	for _, c := range cases {
		w := bkWorld{vms: []string{web}, backups: []string{backupObj("b", "Completed", 2, "", "default", c.spec)}}
		if got := w.coverage(t)["prod/web"]; got != c.want {
			t.Errorf("%s: coverage %q, want %q", c.name, got, c.want)
		}
	}
}

func TestABackupVirtLensCannotDecideNeverMakesAVMCoveredOrUncovered(t *testing.T) {
	// The brace pattern might select either VM. Neither is "No recent backup": it is not known.
	w := bkWorld{
		vms:     []string{vmObj("prod", "web", ``, "Running"), vmObj("dev", "build", ``, "Running")},
		backups: []string{backupObj("b", "Completed", 2, "", "default", `,"includedNamespaces":["{prod,dev}"]`)},
	}
	for id, got := range w.coverage(t) {
		if got != covUnknown {
			t.Errorf("%s: %q, want %q", id, got, covUnknown)
		}
	}
	rows := w.rows(t)
	if reason, _ := rows["prod/web"]["reason"].(string); !strings.Contains(reason, "b") || reason == "" {
		t.Errorf("a not known row gives its reason: %q", reason)
	}
	// With a recent snapshot the VM is still shown as covered by it.
	w.snaps = []string{vmSnapObj("prod", "s", "web", true, 1)}
	if got := w.coverage(t)["prod/web"]; got != covSnapshot {
		t.Errorf("snapshot plus an undecidable backup: %q, want %q", got, covSnapshot)
	}
	// A backup that decidedly selects the VM still covers it.
	w.backups = append(w.backups, backupObj("c", "Completed", 2, "", "default", `,"includedNamespaces":["prod"]`))
	if got := w.coverage(t)["prod/web"]; got != covBoth {
		t.Errorf("snapshot plus a decided backup: %q, want %q", got, covBoth)
	}
}

func TestWithoutOADPTheReportSaysSoAndUsesSnapshotsOnly(t *testing.T) {
	w := bkWorld{
		vms:     []string{vmObj("prod", "web", ``, "Running"), vmObj("prod", "db", ``, "Running")},
		snaps:   []string{vmSnapObj("prod", "s", "web", true, 1)},
		missing: []string{idBackups, idSchedules},
	}
	wantCoverage(t, w.coverage(t), map[string]string{"prod/web": covSnapshot, "prod/db": covNone})
	r := reportOf(t, w.snap(t))
	notes := strings.Join(r.Notes, " ")
	for _, want := range []string{"OADP", "not installed", "KubeVirt snapshots only"} {
		if !strings.Contains(notes, want) {
			t.Errorf("the notes %q do not say %q", notes, want)
		}
	}
	for _, c := range r.Summary.Cards {
		if c.ID == "backup" || c.ID == "both" {
			if c.Value == nil || *c.Value != 0 {
				t.Errorf("card %s = %v: without OADP no VM is covered by a backup, and that is known", c.ID, c.Value)
			}
		}
	}
}

func TestTheReportNamesTheToolsItReadsAndSaysWhatNoBackupMeans(t *testing.T) {
	r := reportOf(t, richWorld().snap(t))
	notes := strings.Join(r.Notes, " ")
	for _, want := range []string{"KubeVirt snapshots", "OADP", "Velero", "Veeam", "Cohesity", "does not read"} {
		if !strings.Contains(notes, want) {
			t.Errorf("the notes do not name %q: %s", want, notes)
		}
	}
	words := strings.Join(r.Sentences, " ") + notes
	if strings.Contains(strings.ToLower(words), "not backed up") || strings.Contains(strings.ToLower(words), "unprotected") {
		t.Errorf("the report states as fact what it cannot know: %s", words)
	}
	if !strings.Contains(strings.Join(r.Sentences, " "), "no recent backup VirtLens can see") {
		t.Errorf("the summary does not use the honest wording: %q", r.Sentences)
	}
}

func TestTheReportCardsCountTheCoverageOfEveryVM(t *testing.T) {
	r := reportOf(t, richWorld().snap(t))
	for id, want := range map[string]int64{"vms": 6, "both": 1, "snapshot": 1, "backup": 1, "none": 3, "notknown": 0} {
		wantCard(t, r, id, want)
	}
}

func TestALimitedUserDoesNotReadVelero(t *testing.T) {
	// Velero keeps its objects in the namespace OADP runs in, outside a limited user's namespaces: an empty
	// list there is not the absence of backups.
	w := richWorld()
	w.scope = snapshot.Scope{FullRead: false, Namespaces: []string{"prod"}}
	got := w.coverage(t)
	if got["prod/web"] != covSnapshot {
		t.Errorf("prod/web has a recent snapshot: %q", got["prod/web"])
	}
	if got["prod/db"] != covUnknown {
		t.Errorf("prod/db has no snapshot and the backups are not readable: %q, want %q", got["prod/db"], covUnknown)
	}
	if r := strings.Join(reportOf(t, w.snap(t)).Notes, " "); !strings.Contains(r, "OADP") || !strings.Contains(r, "outside your namespaces") {
		t.Errorf("the notes do not say why backups are not known: %s", r)
	}
}

func TestARefusedKindIsNotKnownNotNone(t *testing.T) {
	refuse := func(id string) snapshot.Scope {
		return snapshot.Scope{FullRead: true, Refusals: []snapshot.Refusal{{Resource: id, Verb: "list", Role: "role"}}}
	}
	w := richWorld()
	w.scope = refuse(idBackups)
	got := w.coverage(t)
	if got["data/wh"] != covUnknown || got["prod/web"] != covSnapshot {
		t.Errorf("backups refused: data/wh %q, prod/web %q", got["data/wh"], got["prod/web"])
	}
	w = richWorld()
	w.scope = refuse(idVMSnaps)
	got = w.coverage(t)
	// Without snapshots readable, the backup alone still covers prod/web; data/wh is not known.
	if got["prod/web"] != covBackup || got["data/wh"] != covUnknown || got["edge/kiosk"] != covUnknown {
		t.Errorf("snapshots refused: %v", got)
	}
}

func TestASnapshotWithNoTimeCannotTellAnAge(t *testing.T) {
	w := richWorld()
	w.takenAt = time.Time{}
	w.vms = w.vms[:1]
	s := w.snap(t)
	s.TakenAt = time.Time{}
	tbl, _ := tables.Get("backups")
	for _, r := range tbl.Rows(s) {
		if r.Cells["coverage"] != covUnknown {
			t.Errorf("%s: %v, want %q: no time, no age", r.ID, r.Cells["coverage"], covUnknown)
		}
	}
}

func TestAStoppedVMIsListedWithItsStatus(t *testing.T) {
	rows := richWorld().rows(t)
	if rows["dev/test"]["status"] != "Stopped" || rows["prod/web"]["status"] != "Running" {
		t.Errorf("status: %v, %v", rows["dev/test"]["status"], rows["prod/web"]["status"])
	}
}

func TestNoVMsMeansNoRowsAndNoCoverageClaim(t *testing.T) {
	w := bkWorld{backups: []string{backupObj("b", "Completed", 2, "", "default", ``)}}
	if rows := w.rows(t); len(rows) != 0 {
		t.Errorf("rows %v", rows)
	}
}

func TestTheBackupsTableIsInTheRegistryWithTheColumnsTheReportShows(t *testing.T) {
	tbl, ok := tables.Get("backups")
	if !ok {
		t.Fatal("no backups table")
	}
	for _, k := range []string{"vm", "namespace", "status", "coverage", "snapshot", "snapshotAge", "backup", "backupPhase", "lastCompleted", "location", "schedule", "reason"} {
		if _, ok := tbl.Column(k); !ok {
			t.Errorf("no column %q", k)
		}
	}
	if c, _ := tbl.Column("vm"); c.LinkTable != "vms" {
		t.Errorf("the VM column opens %q", c.LinkTable)
	}
	if c, _ := tbl.Column("coverage"); !strings.Contains(c.Help, "Veeam") || !strings.Contains(c.Help, "KubeVirt snapshots") {
		t.Errorf("the coverage column's help does not say what is read and what is not: %q", c.Help)
	}
}

func reportOf(t *testing.T, s *snapshot.Snapshot) reports.Report {
	t.Helper()
	r, ok := reports.Build(s, "backups", reports.Rates{})
	if !ok {
		t.Fatal("no backups report")
	}
	return r
}

func TestACompletedBackupWithNoTimeCannotBeAgedSoItMakesTheVMNotKnown(t *testing.T) {
	timeless := `{"metadata":{"name":"b","namespace":"openshift-adp"},"spec":{"includedNamespaces":["prod"]},"status":{"phase":"Completed"}}`
	w := bkWorld{vms: []string{vmObj("prod", "web", ``, "Running")}, backups: []string{timeless}}
	if got := w.coverage(t)["prod/web"]; got != covUnknown {
		t.Errorf("coverage %q, want %q", got, covUnknown)
	}
	if reason, _ := w.rows(t)["prod/web"]["reason"].(string); !strings.Contains(reason, "b") {
		t.Errorf("reason %q does not name the backup", reason)
	}
}

func TestACountThatRestsOnSomethingUnreadIsNotKnownNotZero(t *testing.T) {
	limited := richWorld()
	limited.scope = snapshot.Scope{Namespaces: []string{"prod"}}
	r := reportOf(t, limited.snap(t))
	for _, id := range []string{"both", "backup"} {
		wantUnknownCard(t, r, id, "outside your namespaces")
	}
	// The snapshots were read: their count stands, and the note says only the backups are not known.
	if c := cardOf(t, r, "snapshot"); c.Value == nil || !contains(c.Note, "outside your namespaces") {
		t.Errorf("card snapshot = %v note %q, want a count whose note names the backups' reason", c.Value, c.Note)
	}
	refused := richWorld()
	refused.scope = snapshot.Scope{FullRead: true, Refusals: []snapshot.Refusal{{Resource: idVMSnaps, Verb: "list", Role: "role"}}}
	r = reportOf(t, refused.snap(t))
	for _, id := range []string{"both", "snapshot", "backup"} {
		wantUnknownCard(t, r, id, "VM snapshots")
	}
}

func TestAKindTheBundleNeverCapturedIsNotKnownNotNone(t *testing.T) {
	w := richWorld()
	s := w.snap(t)
	s.Unread = []string{idBackups}
	tbl, _ := tables.Get("backups")
	for _, r := range tbl.Rows(s) {
		if r.ID == "prod/web" || r.ID == "edge/kiosk" {
			continue // these have a recent snapshot
		}
		if r.Cells["coverage"] != covUnknown {
			t.Errorf("%s: %v, want %q", r.ID, r.Cells["coverage"], covUnknown)
		}
		if reason, _ := r.Cells["reason"].(string); !strings.Contains(reason, "not captured in this bundle") {
			t.Errorf("%s: reason %q", r.ID, reason)
		}
	}
	rep, _ := reports.Build(s, "backups", reports.Rates{})
	wantUnknownCard(t, rep, "backup", "not captured in this bundle")
	if !strings.Contains(strings.Join(rep.Notes, " "), "not captured in this bundle") {
		t.Errorf("the notes do not say so: %v", rep.Notes)
	}
}

// The lab has the OADP DataProtectionApplication and does not serve backups.velero.io (20 November 2026
// recapture, which lists the kinds it read), so each of its 44 VMs says why.
func TestEveryRowOfTheLabBundleIsNotKnownBecauseTheLabDoesNotServeVelero(t *testing.T) {
	lab, err := fixtures.ReadFile(filepath.Join("..", "..", "fixtures", "lab-2026-11-21.tar.gz"))
	if err != nil {
		t.Fatal(err)
	}
	tbl, _ := tables.Get("backups")
	n := 0
	for _, r := range tbl.Rows(lab.Snapshot()) {
		n++
		if r.Cells["coverage"] != covUnknown {
			t.Errorf("%s: %v, want %q", r.ID, r.Cells["coverage"], covUnknown)
		}
		if reason, _ := r.Cells["reason"].(string); !strings.Contains(reason, "OADP is installed") || !strings.Contains(reason, "does not serve backups.velero.io") {
			t.Errorf("%s: reason %q", r.ID, r.Cells["reason"])
		}
	}
	if n != 44 {
		t.Errorf("%d rows", n)
	}
	rep, _ := reports.Build(lab.Snapshot(), "backups", reports.Rates{})
	wantUnknownCard(t, rep, "none", "does not serve backups.velero.io")
	wantCard(t, rep, "notknown", 44)
}

// The caveat that a backup which selects a VM may not hold its disks goes wherever Backup coverage is claimed.
const disksCaveat = "may not hold its disks"

func TestTheCaveatThatABackupMayNotHoldTheDisksIsWhereverBackupCoverageIsAsserted(t *testing.T) {
	tbl, _ := tables.Get("backups")
	if c, _ := tbl.Column("coverage"); !strings.Contains(c.Help, disksCaveat) {
		t.Errorf("the coverage column's help lacks the caveat: %q", c.Help)
	}
	s := richWorld().snap(t)
	rep, _ := reports.Build(s, "backups", reports.Rates{})
	if !strings.Contains(strings.Join(rep.Notes, " "), disksCaveat) {
		t.Errorf("the notes lack the caveat: %v", rep.Notes)
	}
	for _, id := range []string{"both", "backup"} {
		if c := cardOf(t, rep, id); !strings.Contains(c.Note, disksCaveat) {
			t.Errorf("card %s lacks the caveat: %q", id, c.Note)
		}
	}
	if !strings.Contains(strings.Join(rep.Sentences, " "), disksCaveat) {
		t.Errorf("the summary lacks the caveat: %v", rep.Sentences)
	}
}

func TestWithoutOADPAndForAUserWhoCannotReadOpenshiftADPTheReportDoesNotSayNotInstalled(t *testing.T) {
	w := bkWorld{vms: []string{vmObj("prod", "web", ``, "Running")}, missing: []string{idBackups, idSchedules},
		scope: snapshot.Scope{Namespaces: []string{"prod"}}}
	notes := strings.Join(reportOf(t, w.snap(t)).Notes, " ")
	if strings.Contains(notes, "OADP is not installed") {
		t.Errorf("a user who cannot read openshift-adp was told OADP is not installed: %s", notes)
	}
	if !strings.Contains(notes, "OADP was not found; a user who cannot read openshift-adp cannot tell") {
		t.Errorf("the notes lack the honest sentence: %s", notes)
	}
	if got := w.coverage(t)["prod/web"]; got != covUnknown {
		t.Errorf("coverage %q, want %q", got, covUnknown)
	}
}

// A snapshot dated after the inventory was taken (a clock that runs ahead) counts as recent, and the row says so.
func TestATimeAfterTheInventoryCountsAsRecentAndTheRowSaysSo(t *testing.T) {
	w := bkWorld{vms: []string{vmObj("prod", "web", ``, "Running"), vmObj("prod", "db", ``, "Running")},
		snaps:   []string{vmSnapObj("prod", "s", "web", true, -3)},
		backups: []string{backupObj("b", "Completed", -2, "", "default", `,"includedNamespaces":["prod"],"labelSelector":{"matchLabels":{"x":"y"}}`)}}
	rows := w.rows(t)
	if rows["prod/web"]["coverage"] != covSnapshot {
		t.Errorf("coverage %v, want %q", rows["prod/web"]["coverage"], covSnapshot)
	}
	if reason, _ := rows["prod/web"]["reason"].(string); !strings.Contains(reason, "after the inventory was taken") {
		t.Errorf("reason %q lacks the clock note", reason)
	}
	if rows["prod/db"]["reason"] != nil {
		t.Errorf("a row with nothing odd carries a note: %v", rows["prod/db"]["reason"])
	}
	w.backups = []string{backupObj("b", "Completed", -2, "", "default", `,"includedNamespaces":["prod"]`)}
	rows = w.rows(t)
	if reason, _ := rows["prod/db"]["reason"].(string); rows["prod/db"]["coverage"] != covBackup || !strings.Contains(reason, "after the inventory was taken") {
		t.Errorf("a backup dated ahead: %v, %q", rows["prod/db"]["coverage"], reason)
	}
}
