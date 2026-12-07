package activity_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/activity"
	"github.com/neil1taylor/virtlens/internal/tables"
)

func table(t *testing.T) tables.Table {
	t.Helper()
	tbl, ok := tables.Get("activity")
	if !ok {
		t.Fatal("no activity table is registered")
	}
	return tbl
}

func TestTheActivityTableIsRegisteredWithItsColumns(t *testing.T) {
	tbl, ok := tables.Get("activity")
	if !ok {
		t.Fatal("no activity table is registered")
	}
	var keys []string
	for _, c := range tbl.Columns {
		keys = append(keys, c.Key)
		if c.Help == "" {
			t.Errorf("column %s has no help", c.Key)
		}
	}
	want := []string{"time", "task", "outcome", "vm", "namespace", "initiator", "detail", "took", "basis", "client", "auditId", "source"}
	if !slices.Equal(keys, want) {
		t.Errorf("columns %v, want %v", keys, want)
	}
}

func TestACreatedRowComesFromTheVMAndSaysWhereItCameFrom(t *testing.T) {
	w := world{of: map[string][]string{kVMs: {vm("web", "", ``)}}}
	r := find(t, w.rows(t, "prod", "web"), "Created")
	if r["time"] != "2026-11-10T09:00:00Z" || r["vm"] != "web" || r["namespace"] != "prod" || r["source"] != "VM" {
		t.Errorf("created: %v", r)
	}
	if r["detail"] != "Created" {
		t.Errorf("detail %v: the VM says nothing of where it came from", r["detail"])
	}
}

func TestAVMMTVMadeSaysWhichPlanDidIt(t *testing.T) {
	imported := `{"metadata":{"name":"web","namespace":"prod","creationTimestamp":"2026-11-10T09:00:00Z","labels":{"plan":"uid-1","vmID":"vm-77"}},"spec":{"runStrategy":"Always"}}`
	plan := `{"metadata":{"name":"to-ocp","namespace":"openshift-mtv","uid":"uid-1"}}`
	w := world{of: map[string][]string{kVMs: {imported}, kPlans: {plan}}}
	r := find(t, w.rows(t, "prod", "web"), "Created")
	if !strings.Contains(str(r["detail"]), "to-ocp") || r["initiator"] != "MTV plan to-ocp" {
		t.Errorf("created by a plan: %v", r)
	}
	// With the plan unreadable the row still says MTV did it, and does not name a plan it cannot see.
	w.refused = []string{kPlans}
	r = find(t, w.rows(t, "prod", "web"), "Created")
	if r["initiator"] != "MTV" || !strings.Contains(str(r["basis"]), "plan") {
		t.Errorf("plan unreadable: %v", r)
	}
}

func TestStartedHasATimeToRunningOnlyForTheCurrentRun(t *testing.T) {
	w := world{of: map[string][]string{
		kVMs:  {vm("web", "", ``)},
		kVMIs: {vmi("web", "Running", "Pending", "2026-11-19T11:00:00Z", "Scheduling", "2026-11-19T11:00:00Z", "Scheduled", "2026-11-19T11:00:10Z", "Running", "2026-11-19T11:00:14Z")},
		kEvents: {
			// The start of this run, seen again by the cluster as an event: one row, not two.
			event("e1", "VirtualMachineInstance", "web", "Normal", "Started", "2026-11-19T11:00:15Z", "VirtualMachineInstance started."),
			// An earlier run, still in the event window: shown, with no time to running.
			event("e2", "VirtualMachineInstance", "web", "Normal", "Started", "2026-11-19T06:00:15Z", "VirtualMachineInstance started."),
		},
	}}
	rows := w.rows(t, "prod", "web")
	var started []map[string]tables.Cell
	for _, r := range rows {
		if r.Cells["task"] == "Started" {
			started = append(started, r.Cells)
		}
	}
	if len(started) != 2 {
		t.Fatalf("want two Started rows, the current run and the earlier one: %s", dump(rows))
	}
	cur, old := started[0], started[1]
	if cur["time"] != "2026-11-19T11:00:14Z" || cur["took"] != int64(14) || cur["outcome"] != "Succeeded" {
		t.Errorf("current run: %v", cur)
	}
	if old["time"] != "2026-11-19T06:00:15Z" || old["took"] != nil || old["source"] != "Event" {
		t.Errorf("earlier run must have no time to running: %v", old)
	}
}

func TestAnInstanceThatIsStillStartingIsNotRunningYet(t *testing.T) {
	w := world{of: map[string][]string{
		kVMs:  {vm("web", "", ``)},
		kVMIs: {vmi("web", "Scheduling", "Pending", "2026-11-19T11:59:00Z", "Scheduling", "2026-11-19T11:59:01Z")},
	}}
	r := find(t, w.rows(t, "prod", "web"), "Started")
	if r["outcome"] != "In progress" || r["took"] != nil || !strings.Contains(str(r["detail"]), "Scheduling") {
		t.Errorf("still starting: %v", r)
	}
}

func TestAStoppedVMHasTheTimeItsReadyConditionLastChanged(t *testing.T) {
	stopped := vm("web", `"runStrategy":"Halted"`, `"printableStatus":"Stopped","conditions":[{"type":"Ready","status":"False","reason":"VMINotExists","lastTransitionTime":"2026-11-19T10:00:00Z"}]`)
	w := world{of: map[string][]string{kVMs: {stopped}}}
	r := find(t, w.rows(t, "prod", "web"), "Stopped")
	if r["time"] != "2026-11-19T10:00:00Z" || r["initiator"] != nil || r["source"] != "VM" {
		t.Errorf("stopped: %v", r)
	}
	// With no stop time on the VM the row is kept, with no time: not a guess.
	noTime := vm("web", `"runStrategy":"Halted"`, `"printableStatus":"Stopped"`)
	w = world{of: map[string][]string{kVMs: {noTime}}}
	r = find(t, w.rows(t, "prod", "web"), "Stopped")
	if r["time"] != nil || !strings.Contains(str(r["detail"]), "no stop time") {
		t.Errorf("stopped without a time: %v", r)
	}
}

func TestAWhoIsNotKnownRowSaysWhy(t *testing.T) {
	w := world{of: map[string][]string{kVMs: {vm("web", "", ``)}}}
	r := find(t, w.rows(t, "prod", "web"), "Created")
	if r["initiator"] != nil || !strings.Contains(str(r["basis"]), "audit log") {
		t.Errorf("a name that is not known must say why: %v", r)
	}
}

func migration(name, annotations, state, status string) string {
	return `{"metadata":{"name":"` + name + `","namespace":"prod"` + annotations + `},"spec":{"vmiName":"web"},"status":{` + status + state + `}}`
}

func TestAMigrationIsARowWithItsNodesAndDuration(t *testing.T) {
	m := migration("kubevirt-evacuation-x1", ``,
		`,"migrationState":{"sourceNode":"n1","targetNode":"n2","startTimestamp":"2026-11-19T11:30:00Z","endTimestamp":"2026-11-19T11:30:40Z"}`,
		`"phase":"Succeeded"`)
	w := world{of: map[string][]string{kVMs: {vm("web", "", ``)}, kVMIMs: {m}}}
	r := find(t, w.rows(t, "prod", "web"), "Migration")
	if r["time"] != "2026-11-19T11:30:00Z" || r["outcome"] != "Succeeded" || r["took"] != int64(40) || r["source"] != "Migration" {
		t.Errorf("migration: %v", r)
	}
	if !strings.Contains(str(r["detail"]), "n1 → n2") {
		t.Errorf("detail %q does not say where it moved", r["detail"])
	}
}

func TestAMigrationTheClusterStartedIsNamedAsTheCluster(t *testing.T) {
	for name, tc := range map[string]struct{ migName, annotations, initiator, basis string }{
		"drain":               {"kubevirt-evacuation-a", ``, "The cluster", "evacuation"},
		"drain by annotation": {"anything", `,"annotations":{"kubevirt.io/evacuationMigration":"n1"}`, "The cluster", "evacuation"},
		"upgrade":             {"kubevirt-workload-update-a", ``, "The cluster", "workload update"},
		"console":             {"kubevirt-migrate-vm-a", ``, "", "audit log"},
		"unknown":             {"by-hand", ``, "", "audit log"},
	} {
		m := migration(tc.migName, tc.annotations, `,"migrationState":{"sourceNode":"n1","targetNode":"n2"}`, `"phase":"Running"`)
		w := world{of: map[string][]string{kVMs: {vm("web", "", ``)}, kVMIMs: {m}}}
		r := find(t, w.rows(t, "prod", "web"), "Migration")
		if (tc.initiator == "" && r["initiator"] != nil) || (tc.initiator != "" && r["initiator"] != tc.initiator) {
			t.Errorf("%s: initiator %v, want %q", name, r["initiator"], tc.initiator)
		}
		if !strings.Contains(strings.ToLower(str(r["basis"])), tc.basis) {
			t.Errorf("%s: basis %q should mention %q", name, r["basis"], tc.basis)
		}
	}
}

func TestAFailedMigrationSaysHowFarItGot(t *testing.T) {
	failed := func(stamps, state, reason string) string {
		return migration("kubevirt-migrate-vm-f", ``, state+reason, `"phase":"Failed","phaseTransitionTimestamps":[`+stamps+`]`)
	}
	ph := func(p, at string) string { return `{"phase":"` + p + `","phaseTransitionTimestamp":"` + at + `"}` }
	for name, tc := range map[string]struct {
		migration string
		contains  []string
		not       []string
	}{
		"in preparation": {
			failed(strings.Join([]string{ph("Pending", "2026-11-19T11:40:00Z"), ph("Scheduling", "2026-11-19T11:40:01Z"), ph("Scheduled", "2026-11-19T11:40:05Z"),
				ph("PreparingTarget", "2026-11-19T11:40:09Z"), ph("Failed", "2026-11-19T11:41:00Z")}, ","), ``, `,"migrationState":{"failed":true,"failureReason":"target pod was removed"}`),
			[]string{"Failed after reaching PreparingTarget", "the target node was preparing", "target pod was removed"}, []string{"transfer had started"},
		},
		"during the transfer": {
			failed(strings.Join([]string{ph("Pending", "2026-11-19T11:40:00Z"), ph("Running", "2026-11-19T11:40:20Z"), ph("Failed", "2026-11-19T11:50:00Z")}, ","),
				`,"migrationState":{"sourceNode":"n1","targetNode":"n2","startTimestamp":"2026-11-19T11:40:21Z","endTimestamp":"2026-11-19T11:50:00Z","failed":true}`, ``),
			[]string{"Failed after reaching Running", "the transfer had started"}, nil,
		},
		// The source node stamping the start of the transfer is proof it began, whatever phases were kept.
		"phases stop at Pending but the source began": {
			failed(strings.Join([]string{ph("Pending", "2026-11-19T11:40:00Z"), ph("Failed", "2026-11-19T11:45:00Z")}, ","),
				`,"migrationState":{"sourceNode":"n1","targetNode":"n2","startTimestamp":"2026-11-19T11:40:05Z","failed":true}`, ``),
			[]string{"Failed after reaching Running", "the transfer had started"}, []string{"waiting to be scheduled"},
		},
		"never left the queue": {
			failed(strings.Join([]string{ph("Pending", "2026-11-19T11:40:00Z"), ph("Failed", "2026-11-19T11:45:00Z")}, ","), ``, ``),
			[]string{"Failed after reaching Pending", "waiting to be scheduled"}, nil,
		},
		"no phase changes recorded": {
			failed("", ``, ``),
			[]string{"how far it got is not known"}, []string{"reaching"},
		},
	} {
		w := world{of: map[string][]string{kVMs: {vm("web", "", ``)}, kVMIMs: {tc.migration}}}
		r := find(t, w.rows(t, "prod", "web"), "Migration")
		d := str(r["detail"])
		if r["outcome"] != "Failed" {
			t.Errorf("%s: outcome %v", name, r["outcome"])
		}
		for _, want := range tc.contains {
			if !strings.Contains(d, want) {
				t.Errorf("%s: detail %q lacks %q", name, d, want)
			}
		}
		for _, no := range tc.not {
			if strings.Contains(d, no) {
				t.Errorf("%s: detail %q must not say %q", name, d, no)
			}
		}
	}
	// A migration that never began on a source node has no duration, however long it waited.
	m := failed(ph("Pending", "2026-11-19T11:40:00Z")+","+ph("Failed", "2026-11-19T11:45:00Z"), ``, ``)
	w := world{of: map[string][]string{kVMs: {vm("web", "", ``)}, kVMIMs: {m}}}
	if r := find(t, w.rows(t, "prod", "web"), "Migration"); r["took"] != nil {
		t.Errorf("a migration that never ran has no duration: %v", r)
	}
}

func TestSnapshotsAndRestoresOfTheVMAreRows(t *testing.T) {
	snap := `{"metadata":{"name":"before-upgrade","namespace":"prod","creationTimestamp":"2026-11-19T08:00:00Z"},"spec":{"source":{"apiGroup":"kubevirt.io","kind":"VirtualMachine","name":"web"}},"status":{"phase":"Succeeded","readyToUse":true,"creationTime":"2026-11-19T08:00:05Z"}}`
	broken := `{"metadata":{"name":"bad","namespace":"prod","creationTimestamp":"2026-11-19T09:00:00Z"},"spec":{"source":{"apiGroup":"kubevirt.io","kind":"VirtualMachine","name":"web"}},"status":{"phase":"Failed","error":{"message":"no space"}}}`
	other := `{"metadata":{"name":"theirs","namespace":"prod","creationTimestamp":"2026-11-19T09:00:00Z"},"spec":{"source":{"apiGroup":"kubevirt.io","kind":"VirtualMachine","name":"db"}},"status":{"phase":"Succeeded","readyToUse":true}}`
	restore := `{"metadata":{"name":"r1","namespace":"prod","creationTimestamp":"2026-11-19T10:00:00Z"},"spec":{"virtualMachineSnapshotName":"before-upgrade","target":{"apiGroup":"kubevirt.io","kind":"VirtualMachine","name":"web"}},"status":{"complete":true,"restoreTime":"2026-11-19T10:00:30Z"}}`
	pending := `{"metadata":{"name":"r2","namespace":"prod","creationTimestamp":"2026-11-19T11:00:00Z"},"spec":{"virtualMachineSnapshotName":"before-upgrade","target":{"kind":"VirtualMachine","name":"web"}},"status":{"complete":false}}`
	w := world{of: map[string][]string{kVMs: {vm("web", "", ``)}, kVMSnaps: {snap, broken, other}, kRestores: {restore, pending}}}
	rows := w.rows(t, "prod", "web")
	var snaps, restores []map[string]tables.Cell
	for _, r := range rows {
		switch r.Cells["task"] {
		case "Snapshot":
			snaps = append(snaps, r.Cells)
		case "Restore":
			restores = append(restores, r.Cells)
		}
	}
	if len(snaps) != 2 || len(restores) != 2 {
		t.Fatalf("want two snapshots and two restores of web, not db's: %s", dump(rows))
	}
	if snaps[0]["outcome"] != "Failed" || !strings.Contains(str(snaps[0]["detail"]), "no space") || snaps[1]["outcome"] != "Succeeded" || !strings.Contains(str(snaps[1]["detail"]), "before-upgrade") {
		t.Errorf("snapshots: %v", snaps)
	}
	if restores[0]["outcome"] != "Not complete" || restores[1]["outcome"] != "Succeeded" || restores[1]["time"] != "2026-11-19T10:00:30Z" || !strings.Contains(str(restores[1]["detail"]), "before-upgrade") {
		t.Errorf("restores: %v", restores)
	}
}

func TestAnEvictionTheClusterMadeIsAStopNamedAsTheCluster(t *testing.T) {
	w := world{of: map[string][]string{
		kVMs: {vm("web", "", ``)},
		kEvents: {
			event("e1", "VirtualMachineInstance", "web", "Normal", "SuccessfulEvict", "2026-11-19T11:50:00Z", "Initiated eviction of VMI as part of automated workload update: \\u003cnil\\u003e"),
			event("e2", "VirtualMachineInstance", "web", "Warning", "FailedEvict", "2026-11-19T11:51:00Z", "Error deleting VMI during automated workload update: boom"),
		},
	}}
	rows := w.rows(t, "prod", "web")
	var stop, failed map[string]tables.Cell
	for _, r := range rows {
		switch r.Cells["time"] {
		case "2026-11-19T11:50:00Z":
			stop = r.Cells
		case "2026-11-19T11:51:00Z":
			failed = r.Cells
		}
	}
	if stop["task"] != "Stopped" || stop["initiator"] != "The cluster" || !strings.Contains(strings.ToLower(str(stop["basis"])), "workload update") {
		t.Errorf("eviction: %v\n%s", stop, dump(rows))
	}
	if failed["task"] != "Stopped" || failed["outcome"] != "Failed" || failed["initiator"] != "The cluster" {
		t.Errorf("failed eviction: %v", failed)
	}
}

func TestACrashFollowedByAStartIsARestartTheClusterMadeOnlyUnderAnAutomaticRunStrategy(t *testing.T) {
	for strategy, restarted := range map[string]bool{"Always": true, "RerunOnFailure": true, "Manual": false, "Halted": false, "OnceOnly": false} {
		w := world{of: map[string][]string{
			kVMs:  {vm("web", `"runStrategy":"`+strategy+`"`, ``)},
			kVMIs: {vmi("web", "Running", "Pending", "2026-11-19T11:55:10Z", "Running", "2026-11-19T11:55:20Z")},
			kEvents: {
				event("e1", "VirtualMachineInstance", "web", "Warning", "Stopped", "2026-11-19T11:55:00Z", "The VirtualMachineInstance crashed."),
				event("e0", "VirtualMachineInstance", "web", "Warning", "Stopped", "2026-11-19T06:00:00Z", "The VirtualMachineInstance crashed."),
			},
		}}
		rows := w.rows(t, "prod", "web")
		crash := find2(t, rows, "Crashed", "2026-11-19T11:55:00Z")
		if crash["initiator"] != nil {
			t.Errorf("%s: a crash is nobody's doing: %v", strategy, crash)
		}
		start := find2(t, rows, "", "2026-11-19T11:55:20Z")
		if restarted {
			if start["task"] != "Restarted" || start["initiator"] != "The cluster" || !strings.Contains(str(start["basis"]), strategy) || start["took"] != int64(10) {
				t.Errorf("%s: want a restart by the cluster: %v", strategy, start)
			}
		} else if start["task"] != "Started" || start["initiator"] != nil {
			t.Errorf("%s: want a plain start: %v", strategy, start)
		}
		// The earlier crash had no start after it that the data holds, so it is only a crash.
		if r := find2(t, rows, "Crashed", "2026-11-19T06:00:00Z"); r["task"] != "Crashed" {
			t.Errorf("%s: %v", strategy, r)
		}
	}
}

// find2 is the row at the time, whose task is the task when one is given.
func find2(t *testing.T, rows []tables.Row, task, at string) map[string]tables.Cell {
	t.Helper()
	for _, r := range rows {
		if r.Cells["time"] == at && (task == "" || r.Cells["task"] == task) {
			return r.Cells
		}
	}
	t.Fatalf("no %q row at %s: %s", task, at, dump(rows))
	return nil
}

func TestAnEventNamesARefusalOnlyWhereTheClusterSaysItRefused(t *testing.T) {
	w := world{of: map[string][]string{
		kVMs: {vm("web", "", ``)},
		kEvents: {
			event("e1", "VirtualMachine", "web", "Warning", "UnauthorizedDataVolumeCreate", "2026-11-19T11:20:00Z", "Not authorized to create DataVolume web-root: forbidden"),
			event("e2", "VirtualMachine", "web", "Warning", "FailedCreate", "2026-11-19T11:21:00Z", "Error creating virtual machine instance: denied by webhook"),
			event("e3", "VirtualMachineInstance", "web", "Warning", "Migrated", "2026-11-19T11:22:00Z", "EvictionStrategy is set but vmi is not migratable; not live migratable"),
		},
	}}
	rows := w.rows(t, "prod", "web")
	a, b, c := find2(t, rows, "", "2026-11-19T11:20:00Z"), find2(t, rows, "", "2026-11-19T11:21:00Z"), find2(t, rows, "", "2026-11-19T11:22:00Z")
	if a["outcome"] != "Refused" || b["outcome"] != "Failed" || b["task"] != "Started" || c["outcome"] != "Refused" || c["task"] != "Migration" {
		t.Errorf("refusals:\n%s", dump(rows))
	}
	if !strings.Contains(str(c["detail"]), "not migratable") {
		t.Errorf("a refusal keeps what the cluster said: %v", c)
	}
}

func TestEventsAboutOtherVMsAreLeftOutAndALauncherPodIsItsVMs(t *testing.T) {
	w := world{of: map[string][]string{
		kVMs: {vm("web", "", ``), vm("db", "", ``)},
		kEvents: {
			event("e1", "Pod", "virt-launcher-web-abcde", "Warning", "Unhealthy", "2026-11-19T11:00:00Z", "probe failed"),
			event("e2", "Pod", "virt-launcher-db-abcde", "Warning", "Unhealthy", "2026-11-19T11:01:00Z", "probe failed"),
			event("e3", "DataVolume", "web-root", "Normal", "Bound", "2026-11-19T11:02:00Z", "bound"),
		},
	}}
	rows := w.rows(t, "prod", "web")
	r := find(t, rows, "Event")
	if r["detail"] != "Unhealthy: probe failed" || r["outcome"] != "Warning" || r["source"] != "Event" {
		t.Errorf("an event the table has no word for is shown as the cluster said it: %v", r)
	}
	if len(tasks(rows)) != 2 { // Created and the pod's event
		t.Errorf("rows %v: db's event and the data volume's must not be here", tasks(rows))
	}
}

func TestAMigrationEventIsMergedWithItsMigrationObjectAndKeptWhenTheObjectIsGone(t *testing.T) {
	m := migration("kubevirt-evacuation-x1", ``, `,"migrationState":{"sourceNode":"n1","targetNode":"n2","startTimestamp":"2026-11-19T11:30:00Z","endTimestamp":"2026-11-19T11:30:40Z"}`, `"phase":"Succeeded"`)
	w := world{of: map[string][]string{
		kVMs: {vm("web", "", ``)}, kVMIMs: {m},
		kEvents: {
			event("e1", "VirtualMachineInstanceMigration", "kubevirt-evacuation-x1", "Normal", "SuccessfulCreate", "2026-11-19T11:30:01Z", "Created migration target pod p"),
			// A migration whose object the cluster has since removed: the event is the only record.
			event("e2", "VirtualMachineInstance", "web", "Warning", "FailedMigration", "2026-11-19T05:00:00Z", "VirtualMachineInstance migration uid u failed. reason: Target pod is down"),
		},
	}}
	rows := w.rows(t, "prod", "web")
	var n int
	for _, r := range rows {
		if r.Cells["task"] == "Migration" {
			n++
		}
	}
	if n != 2 {
		t.Fatalf("want the migration and the one the object no longer shows: %s", dump(rows))
	}
	old := find2(t, rows, "Migration", "2026-11-19T05:00:00Z")
	if old["outcome"] != "Failed" || old["source"] != "Event" || old["took"] != nil {
		t.Errorf("event-only migration: %v", old)
	}
}

func TestAClusterNameSurvivesTheMergeOfAnEventWithTheObjectRow(t *testing.T) {
	stopped := vm("web", `"runStrategy":"Halted"`, `"printableStatus":"Stopped","conditions":[{"type":"Ready","status":"False","lastTransitionTime":"2026-11-19T11:50:30Z"}]`)
	w := world{of: map[string][]string{
		kVMs:    {stopped},
		kEvents: {event("e1", "VirtualMachineInstance", "web", "Normal", "SuccessfulEvict", "2026-11-19T11:50:00Z", "Initiated eviction of VMI as part of automated workload update: x")},
	}}
	rows := w.rows(t, "prod", "web")
	r := find(t, rows, "Stopped")
	if r["initiator"] != "The cluster" || r["source"] != "VM and Event" {
		t.Errorf("merged row: %v\n%s", r, dump(rows))
	}
}

func TestRowsAreNewestFirstWithNoTimeLastAndStableIDs(t *testing.T) {
	noTime := vm("web", `"runStrategy":"Halted"`, `"printableStatus":"Stopped"`)
	m := migration("kubevirt-migrate-vm-1", ``, `,"migrationState":{"startTimestamp":"2026-11-19T11:30:00Z","endTimestamp":"2026-11-19T11:30:40Z","sourceNode":"a","targetNode":"b"}`, `"phase":"Succeeded"`)
	w := world{of: map[string][]string{kVMs: {noTime}, kVMIMs: {m}}}
	rows := w.rows(t, "prod", "web")
	if got := tasks(rows); !slices.Equal(got, []string{"Migration", "Created", "Stopped"}) {
		t.Errorf("order %v", got)
	}
	again := w.rows(t, "prod", "web")
	for i := range rows {
		if rows[i].ID != again[i].ID || rows[i].ID == "" {
			t.Errorf("ids differ between reads: %q %q", rows[i].ID, again[i].ID)
		}
	}
	seen := map[string]bool{}
	for _, r := range rows {
		if seen[r.ID] {
			t.Errorf("duplicate id %s", r.ID)
		}
		seen[r.ID] = true
	}
}

func TestTheTableHoldsEveryVMsRowsAndLinksThemToTheVM(t *testing.T) {
	w := world{of: map[string][]string{kVMs: {vm("web", "", ``), vm("db", "", ``)}}}
	tbl := table(t)
	var vms []string
	for _, r := range tbl.Rows(w.snapshot(t)) {
		vms = append(vms, str(r.Cells["vm"]))
	}
	slices.Sort(vms)
	if !slices.Equal(vms, []string{"db", "web"}) {
		t.Errorf("rows by VM: %v", vms)
	}
	col, _ := tbl.Column("vm")
	if col.Type != tables.TypeLink || col.LinkTable != "vms" {
		t.Errorf("vm column %+v", col)
	}
}

func TestWhatCouldNotBeReadIsSaidAndNotShownAsNothingHappening(t *testing.T) {
	tbl := table(t)
	w := world{of: map[string][]string{kVMs: {vm("web", "", ``)}}, refused: []string{kEvents}}
	st := tbl.State(w.snapshot(t))
	if st.Kind != tables.StateOK || !strings.Contains(st.Message, "events") {
		t.Errorf("events refused: %+v", st)
	}
	for _, want := range []string{"audit log", "about an hour"} {
		if !strings.Contains(st.Message, want) {
			t.Errorf("the table note must say %q: %s", want, st.Message)
		}
	}
	w = world{of: map[string][]string{kVMs: {vm("web", "", ``)}}, missing: []string{kVMIMs, kEvents, kVMSnaps, kRestores, kPlans}}
	if st := tbl.State(w.snapshot(t)); st.Kind != tables.StateOK || !strings.Contains(st.Message, "not installed") {
		t.Errorf("kinds the cluster lacks: %+v", st)
	}
	w = world{missing: []string{kVMs}}
	if st := tbl.State(w.snapshot(t)); st.Kind != tables.StateNotInstalled {
		t.Errorf("no KubeVirt: %+v", st)
	}
}

func TestHowFarBackEventsGoIsTheOldestEventRead(t *testing.T) {
	w := world{of: map[string][]string{
		kVMs: {vm("web", "", ``)},
		kEvents: {
			event("e1", "VirtualMachineInstance", "web", "Normal", "Started", "2026-11-19T11:00:00Z", "x"),
			event("e2", "VirtualMachine", "db", "Normal", "SuccessfulCreate", "2026-11-19T10:30:00Z", "x"),
		},
	}}
	cov := activity.CoverageOf(w.snapshot(t))
	if cov.EventsSince == nil || !cov.EventsSince.Equal(now.Add(-90*60*1e9)) || cov.Events != 2 {
		t.Errorf("coverage %+v: the oldest event read is the oldest of any VM's, since that is how far the cluster still keeps them", cov)
	}
	none := activity.CoverageOf(world{of: map[string][]string{kVMs: {vm("web", "", ``)}}}.snapshot(t))
	if none.EventsSince != nil || none.Events != 0 {
		t.Errorf("no events: %+v", none)
	}
}

func TestAnOldVMWithRunningTrueIsAlwaysRestarted(t *testing.T) {
	w := world{of: map[string][]string{
		kVMs:    {vm("web", `"running":true`, ``)},
		kVMIs:   {vmi("web", "Running", "Pending", "2026-11-19T11:55:10Z", "Running", "2026-11-19T11:55:20Z")},
		kEvents: {event("e1", "VirtualMachineInstance", "web", "Warning", "Stopped", "2026-11-19T11:55:00Z", "The VirtualMachineInstance crashed.")},
	}}
	start := find2(t, w.rows(t, "prod", "web"), "", "2026-11-19T11:55:20Z")
	if start["task"] != "Restarted" || !strings.Contains(str(start["basis"]), "Always") {
		t.Errorf("running: true is the run strategy Always: %v", start)
	}
}

func TestAVolumeSnapshotMadeByHandIsARowAndOneAVMSnapshotMadeIsNot(t *testing.T) {
	withClaim := `{"metadata":{"name":"web","namespace":"prod","creationTimestamp":"2026-11-10T09:00:00Z"},"spec":{"runStrategy":"Always","template":{"spec":{"volumes":[{"name":"root","persistentVolumeClaim":{"claimName":"web-root"}}]}}}}`
	byHand := `{"metadata":{"name":"hand","namespace":"prod","creationTimestamp":"2026-11-19T07:00:00Z"},"spec":{"source":{"persistentVolumeClaimName":"web-root"}},"status":{"readyToUse":true}}`
	managed := `{"metadata":{"name":"vs-managed","namespace":"prod","creationTimestamp":"2026-11-19T08:00:01Z"},"spec":{"source":{"persistentVolumeClaimName":"web-root"}},"status":{"readyToUse":true}}`
	vmSnap := `{"metadata":{"name":"snap","namespace":"prod","creationTimestamp":"2026-11-19T08:00:00Z"},"spec":{"source":{"kind":"VirtualMachine","name":"web"}},"status":{"phase":"Succeeded","readyToUse":true,"virtualMachineSnapshotContentName":"snap-content"}}`
	content := `{"metadata":{"name":"snap-content","namespace":"prod"},"spec":{"virtualMachineSnapshotName":"snap","volumeBackups":[{"volumeName":"root","volumeSnapshotName":"vs-managed","persistentVolumeClaim":{"metadata":{"name":"web-root"}}}]}}`
	w := world{of: map[string][]string{kVMs: {withClaim}, kVolSnaps: {byHand, managed}, kVMSnaps: {vmSnap}, "virtualmachinesnapshotcontents.snapshot.kubevirt.io": {content}}}
	var details []string
	for _, r := range w.rows(t, "prod", "web") {
		if r.Cells["task"] == "Snapshot" {
			details = append(details, str(r.Cells["detail"]))
		}
	}
	if !slices.Equal(details, []string{"Snapshot snap", "Volume snapshot hand"}) {
		t.Errorf("snapshot rows %q: the hand-made volume snapshot is a row, the one the VM snapshot made is part of it", details)
	}
}

func TestASnapshotWithAnErrorFailedWhateverItsPhase(t *testing.T) {
	snap := `{"metadata":{"name":"s","namespace":"prod","creationTimestamp":"2026-11-19T08:00:00Z"},"spec":{"source":{"kind":"VirtualMachine","name":"web"}},"status":{"phase":"InProgress","error":{"message":"quota exceeded"}}}`
	w := world{of: map[string][]string{kVMs: {vm("web", "", ``)}, kVMSnaps: {snap}}}
	if r := find(t, w.rows(t, "prod", "web"), "Snapshot"); r["outcome"] != "Failed" || !strings.Contains(str(r["detail"]), "quota exceeded") {
		t.Errorf("%v", r)
	}
}

func TestAVMWithOnlyOneOfMTVsLabelsWasNotMadeByMTV(t *testing.T) {
	for _, labels := range []string{`"plan":"uid-1"`, `"vmID":"vm-77"`} {
		one := `{"metadata":{"name":"web","namespace":"prod","creationTimestamp":"2026-11-10T09:00:00Z","labels":{` + labels + `}},"spec":{"runStrategy":"Always"}}`
		w := world{of: map[string][]string{kVMs: {one}}}
		if r := find(t, w.rows(t, "prod", "web"), "Created"); r["initiator"] != nil || strings.Contains(str(r["detail"]), "MTV") {
			t.Errorf("%s: %v", labels, r)
		}
	}
}

func TestAnInstanceThatEndedWithoutRunningNeverStarted(t *testing.T) {
	for _, phase := range []string{"Failed", "Succeeded"} {
		w := world{of: map[string][]string{kVMs: {vm("web", "", ``)}, kVMIs: {vmi("web", phase, "Pending", "2026-11-19T11:00:00Z", phase, "2026-11-19T11:01:00Z")}}}
		r := find(t, w.rows(t, "prod", "web"), "Started")
		if r["outcome"] != "Failed" || !strings.Contains(str(r["detail"]), "never reached Running") || r["took"] != nil {
			t.Errorf("%s: %v", phase, r)
		}
	}
}

func TestAnEventLongAfterTheStartIsALaterStartAndNotTheSameOne(t *testing.T) {
	w := world{of: map[string][]string{
		kVMs:    {vm("web", "", ``)},
		kVMIs:   {vmi("web", "Running", "Pending", "2026-11-19T11:00:00Z", "Running", "2026-11-19T11:00:14Z")},
		kEvents: {event("e1", "VirtualMachineInstance", "web", "Normal", "Started", "2026-11-19T11:10:00Z", "VirtualMachineInstance started.")},
	}}
	var n int
	for _, r := range w.rows(t, "prod", "web") {
		if r.Cells["task"] == "Started" {
			n++
		}
	}
	if n != 2 {
		t.Errorf("a start ten minutes after the current run began is a different start: %s", dump(w.rows(t, "prod", "web")))
	}
}

func TestTwoEventsOfTheSameKindAreTwoRowsEvenWhenCloseTogether(t *testing.T) {
	w := world{of: map[string][]string{
		kVMs: {vm("web", "", ``)},
		kEvents: {
			event("e1", "VirtualMachineInstance", "web", "Normal", "Started", "2026-11-19T06:00:00Z", "VirtualMachineInstance started."),
			event("e2", "VirtualMachineInstance", "web", "Normal", "Started", "2026-11-19T06:01:00Z", "VirtualMachineInstance started."),
		},
	}}
	var n int
	for _, r := range w.rows(t, "prod", "web") {
		if r.Cells["task"] == "Started" {
			n++
		}
	}
	if n != 2 {
		t.Errorf("events are merged into objects, not into each other: %s", dump(w.rows(t, "prod", "web")))
	}
}

func TestOnlyTheFirstStartAfterACrashIsTheRestart(t *testing.T) {
	w := world{of: map[string][]string{
		kVMs: {vm("web", "", ``)},
		kEvents: {
			event("e1", "VirtualMachineInstance", "web", "Warning", "Stopped", "2026-11-19T06:00:00Z", "The VirtualMachineInstance crashed."),
			event("e2", "VirtualMachineInstance", "web", "Normal", "Started", "2026-11-19T06:00:20Z", "VirtualMachineInstance started."),
			event("e3", "VirtualMachineInstance", "web", "Normal", "Started", "2026-11-19T06:05:00Z", "VirtualMachineInstance started."),
		},
	}}
	rows := w.rows(t, "prod", "web")
	if a, b := find2(t, rows, "", "2026-11-19T06:00:20Z"), find2(t, rows, "", "2026-11-19T06:05:00Z"); a["task"] != "Restarted" || b["task"] != "Started" {
		t.Errorf("%s", dump(rows))
	}
}

func TestVolumeSnapshotsThatCannotBeListedAreNamedAsLeftOut(t *testing.T) {
	w := world{of: map[string][]string{kVMs: {vm("web", "", ``)}}, refused: []string{kVolSnaps}}
	if st := table(t).State(w.snapshot(t)); !strings.Contains(st.Message, "volume snapshots") {
		t.Errorf("a user who may not list volume snapshots must be told they are left out: %q", st.Message)
	}
	w = world{of: map[string][]string{kVMs: {vm("web", "", ``)}}, missing: []string{kVolSnaps}}
	if st := table(t).State(w.snapshot(t)); !strings.Contains(st.Message, "volume snapshots are not installed") {
		t.Errorf("%q", st.Message)
	}
}

func TestAStartTenMinutesAfterACrashIsItsRestartAndOneLaterIsNot(t *testing.T) {
	for at, restarted := range map[string]bool{"2026-11-19T06:10:00Z": true, "2026-11-19T06:10:01Z": false} {
		w := world{of: map[string][]string{
			kVMs: {vm("web", "", ``)},
			kEvents: {
				event("e1", "VirtualMachineInstance", "web", "Warning", "Stopped", "2026-11-19T06:00:00Z", "The VirtualMachineInstance crashed."),
				event("e2", "VirtualMachineInstance", "web", "Normal", "Started", at, "VirtualMachineInstance started."),
			},
		}}
		if got := find2(t, w.rows(t, "prod", "web"), "", at)["task"] == "Restarted"; got != restarted {
			t.Errorf("a start at %s: restarted %v, want %v", at, got, restarted)
		}
	}
}
