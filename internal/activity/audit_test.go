package activity_test

import (
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/activity"
	"github.com/neil1taylor/virtlens/internal/auditlog"
	"github.com/neil1taylor/virtlens/internal/tables"
)

// entry is a request about the VM web, at a time, with the verb and subresource of KubeVirt's own calls.
func entry(at, user, verb, resource, subresource, name string, code int) auditlog.Entry {
	t, err := time.Parse(time.RFC3339, at)
	if err != nil {
		panic(err)
	}
	return auditlog.Entry{At: t, ID: "aud-" + at, User: user, Verb: verb, Resource: resource, Subresource: subresource, Name: name,
		Namespace: "prod", Client: "Command line", Code: code}
}

func read(entries ...auditlog.Entry) *auditlog.Result {
	return &auditlog.Result{State: auditlog.Read, Entries: entries}
}

func (w world) audited(t *testing.T, a *auditlog.Result) []tables.Row {
	t.Helper()
	return activity.OfAudited(w.snapshot(t), "prod", "web", a)
}

// runningWeb is a VM whose instance started running at 11:00:20, created at 11:00:00.
func runningWeb() world {
	return world{of: map[string][]string{
		kVMs:  {vm("web", "", ``)},
		kVMIs: {vmi("web", "Running", "Pending", "2026-11-19T11:00:00Z", "Running", "2026-11-19T11:00:20Z")},
	}}
}

func TestAStartTheAuditLogRecordsIsCreditedToTheUserOnTheStartRow(t *testing.T) {
	rows := runningWeb().audited(t, read(entry("2026-11-19T11:00:01Z", "alice", "update", "virtualmachines", "start", "web", 200)))
	r := find(t, rows, "Started")
	if r["initiator"] != "alice" || r["client"] != "Command line" || r["auditId"] != "aud-2026-11-19T11:00:01Z" || r["source"] != "Instance and Audit log" {
		t.Fatalf("%v", r)
	}
	if r["took"] != int64(20) || r["outcome"] != "Succeeded" {
		t.Errorf("the row keeps what the instance says: %v", r)
	}
	if !strings.Contains(str(r["basis"]), "audit log") || !strings.Contains(str(r["basis"]), "aud-2026-11-19T11:00:01Z") {
		t.Errorf("basis %q", r["basis"])
	}
	if len(rows) != 2 {
		t.Errorf("the request must not add a second start row: %s", dump(rows))
	}
}

func TestARefusedRequestIsListedAsRefusedAndNeverAsDone(t *testing.T) {
	e := entry("2026-11-19T11:00:05Z", "mallory", "update", "virtualmachines", "start", "web", 403)
	e.Message = "forbidden: no right to start"
	rows := runningWeb().audited(t, read(e))
	var refused map[string]tables.Cell
	for _, r := range rows {
		if r.Cells["outcome"] == "Refused" {
			refused = r.Cells
		}
	}
	if refused == nil {
		t.Fatalf("no refused row: %s", dump(rows))
	}
	if refused["initiator"] != "mallory" || refused["task"] != "Started" || refused["source"] != "Audit log" || !strings.Contains(str(refused["detail"]), "no right to start") {
		t.Errorf("%v", refused)
	}
	for _, r := range rows { // the one real start is still just the instance's, with nobody named
		if r.Cells["task"] == "Started" && r.Cells["outcome"] == "Succeeded" && r.Cells["initiator"] != nil {
			t.Errorf("the refusal named itself on the real start: %v", r.Cells)
		}
	}
	for _, r := range rows {
		if r.Cells["initiator"] == "mallory" && r.Cells["outcome"] != "Refused" {
			t.Errorf("a refused request is shown as done: %v", r.Cells)
		}
	}
}

func TestAFailedRequestThatIsNotARefusalIsFailed(t *testing.T) {
	rows := runningWeb().audited(t, read(entry("2026-11-19T11:30:00Z", "alice", "update", "virtualmachines", "stop", "web", 409)))
	r := find(t, rows, "Stopped")
	if r["outcome"] != "Failed" || r["initiator"] != "alice" {
		t.Errorf("%v", r)
	}
}

func TestAnActionOnBehalfOfAUserIsCreditedToTheUserAndSaysWhoActed(t *testing.T) {
	e := entry("2026-11-19T11:00:01Z", "bob", "update", "virtualmachines", "start", "web", 200)
	e.ActedThrough = "system:serviceaccount:some-app:proxy"
	r := find(t, runningWeb().audited(t, read(e)), "Started")
	if r["initiator"] != "bob" || !strings.Contains(str(r["basis"]), "on behalf of bob") || !strings.Contains(str(r["basis"]), "some-app:proxy") {
		t.Errorf("%v", r)
	}
}

func TestAPlatformServiceAccountIsTheClusterNotAPerson(t *testing.T) {
	e := entry("2026-11-19T11:00:01Z", "system:serviceaccount:openshift-cnv:kubevirt-handler", "update", "virtualmachines", "start", "web", 200)
	e.Cluster = true
	r := find(t, runningWeb().audited(t, read(e)), "Started")
	if r["initiator"] != "The cluster" || !strings.Contains(str(r["basis"]), "service account") {
		t.Errorf("%v", r)
	}
}

func TestARowTheClusterIsAlreadyNamedForIsNotTakenOverByAPerson(t *testing.T) {
	evict := event("e1", "VirtualMachineInstance", "web", "Normal", "SuccessfulEvict", "2026-11-19T11:30:00Z", "evicting")
	w := runningWeb()
	w.of[kEvents] = []string{evict}
	rows := w.audited(t, read(entry("2026-11-19T11:30:30Z", "alice", "update", "virtualmachines", "stop", "web", 200)))
	var named, own int
	for _, r := range rows {
		if r.Cells["task"] == "Stopped" && r.Cells["initiator"] == "The cluster" {
			named++
		}
		if r.Cells["initiator"] == "alice" {
			own++
		}
	}
	if named != 1 || own != 1 {
		t.Errorf("the eviction stays the cluster's and the request is its own row: %s", dump(rows))
	}
}

func TestAMigrationRequestIsMatchedByTheMigrationsOwnName(t *testing.T) {
	m := migration("web-migration-x", ``, `,"migrationState":{"sourceNode":"n1","targetNode":"n2","startTimestamp":"2026-11-19T11:30:05Z","endTimestamp":"2026-11-19T11:30:40Z"}`, `"phase":"Succeeded"`)
	w := world{of: map[string][]string{kVMs: {vm("web", "", ``)}, kVMIMs: {m}}}
	rows := w.audited(t, read(entry("2026-11-19T11:30:00Z", "alice", "create", "virtualmachineinstancemigrations", "", "web-migration-x", 201)))
	r := find(t, rows, "Migration")
	if r["initiator"] != "alice" || r["source"] != "Migration and Audit log" || len(rows) != 2 {
		t.Errorf("%s", dump(rows))
	}
}

func TestASnapshotRequestIsMatchedBySnapshotName(t *testing.T) {
	snap := `{"metadata":{"name":"web-snap","namespace":"prod","creationTimestamp":"2026-11-19T11:40:00Z"},"spec":{"source":{"apiGroup":"kubevirt.io","kind":"VirtualMachine","name":"web"}},"status":{"readyToUse":true,"phase":"Succeeded"}}`
	w := world{of: map[string][]string{kVMs: {vm("web", "", ``)}, kVMSnaps: {snap}}}
	rows := w.audited(t, read(entry("2026-11-19T11:39:58Z", "alice", "create", "virtualmachinesnapshots", "", "web-snap", 201)))
	r := find(t, rows, "Snapshot")
	if r["initiator"] != "alice" || r["source"] != "Snapshot and Audit log" {
		t.Errorf("%s", dump(rows))
	}
}

func TestARequestWithNoObjectRowIsARowOfItsOwnAndASystemChangeIsNotListed(t *testing.T) {
	stop := entry("2026-11-18T08:00:00Z", "alice", "update", "virtualmachines", "stop", "web", 200)
	patch := entry("2026-11-18T09:00:00Z", "carol", "patch", "virtualmachines", "", "web", 200)
	noise := entry("2026-11-18T09:05:00Z", "system:serviceaccount:openshift-cnv:kubevirt-controller", "update", "virtualmachines", "", "web", 200)
	noise.Cluster = true
	rows := runningWeb().audited(t, read(stop, patch, noise))
	if r := find(t, rows, "Stopped"); r["initiator"] != "alice" || r["source"] != "Audit log" || r["time"] != "2026-11-18T08:00:00Z" {
		t.Errorf("stop: %v", r)
	}
	if r := find(t, rows, "Changed"); r["initiator"] != "carol" {
		t.Errorf("a person's change to the VM is listed: %v", r)
	}
	if got := len(rows); got != 4 { // Created, Started, Stopped, Changed
		t.Errorf("the cluster's own updates are reconciliation noise and are not listed: %s", dump(rows))
	}
}

func TestWhenTheAuditLogCannotBeReadEveryNamelessRowSaysWhy(t *testing.T) {
	why := "Your rights do not allow reading the audit log (the LokiStack gateway answered HTTP 403)."
	rows := runningWeb().audited(t, &auditlog.Result{State: auditlog.NotKnown, Reason: why})
	if len(rows) == 0 {
		t.Fatal("no rows")
	}
	for _, r := range rows {
		if r.Cells["initiator"] != nil || !strings.Contains(str(r.Cells["basis"]), "do not allow reading the audit log") || strings.Contains(str(r.Cells["basis"]), "{why}") {
			t.Errorf("%v", r.Cells)
		}
	}
}

func TestWhenTheAuditLogHasNothingForARowItSaysSo(t *testing.T) {
	rows := runningWeb().audited(t, read())
	if len(rows) == 0 {
		t.Fatal("no rows")
	}
	for _, r := range rows {
		if r.Cells["initiator"] != nil || !strings.Contains(str(r.Cells["basis"]), "has no request that matches") {
			t.Errorf("%v", r.Cells)
		}
	}
}

func TestTheScopeNamesTheVMsMigrationsAndSnapshots(t *testing.T) {
	m := migration("web-migration-x", ``, ``, `"phase":"Succeeded"`)
	snap := `{"metadata":{"name":"web-snap","namespace":"prod"},"spec":{"source":{"apiGroup":"kubevirt.io","kind":"VirtualMachine","name":"web"}}}`
	w := world{of: map[string][]string{kVMs: {vm("web", "", ``)}, kVMIMs: {m}, kVMSnaps: {snap}}}
	sc, ok := activity.AuditScope(w.snapshot(t), "prod", "web")
	if !ok || sc.Namespace != "prod" || sc.VM != "web" || strings.Join(sc.Migrations, ",") != "web-migration-x" || strings.Join(sc.Snapshots, ",") != "web-snap" {
		t.Errorf("%+v %v", sc, ok)
	}
	if _, ok := activity.AuditScope(w.snapshot(t), "prod", "nope"); ok {
		t.Error("a VM the snapshot does not hold has a scope")
	}
}

func TestTheTablesNoteSaysNamesComeFromTheVMPage(t *testing.T) {
	st := table(t).State(runningWeb().snapshot(t))
	if !strings.Contains(st.Message, "audit log") || strings.Contains(st.Message, "does not read") {
		t.Errorf("%s", st.Message)
	}
}

func TestARequestWithNoRecordedResponseIsNotShownAsDone(t *testing.T) {
	e := entry("2026-11-19T11:00:01Z", "alice", "update", "virtualmachines", "start", "web", 0)
	rows := runningWeb().audited(t, read(e))
	var own map[string]tables.Cell
	for _, r := range rows {
		if r.Cells["initiator"] == "alice" {
			own = r.Cells
		}
	}
	if own == nil || own["outcome"] != nil || own["source"] != "Audit log" || !strings.Contains(str(own["detail"]), "not known") {
		t.Fatalf("an unknown outcome must be its own row with no outcome: %s", dump(rows))
	}
	for _, r := range rows {
		if r.Cells["source"] == "Instance" && r.Cells["initiator"] != nil {
			t.Errorf("the instance's start was credited to a request that may not have worked: %v", r.Cells)
		}
	}
}

func TestAPersonsRequestDoesNotOverwriteARowNamedMTVAndAPlatformAccountOnlyAddsItsID(t *testing.T) {
	imported := `{"metadata":{"name":"web","namespace":"prod","creationTimestamp":"2026-11-10T09:00:00Z","labels":{"plan":"uid-1","vmID":"vm-77"}},"spec":{"runStrategy":"Always"}}`
	plan := `{"metadata":{"name":"to-ocp","namespace":"openshift-mtv","uid":"uid-1"}}`
	w := world{of: map[string][]string{kVMs: {imported}, kPlans: {plan}}}
	person := entry("2026-11-10T09:00:30Z", "alice", "create", "virtualmachines", "", "web", 201)
	var mtv, alice int
	for _, row := range w.audited(t, read(person)) {
		switch row.Cells["initiator"] {
		case "MTV plan to-ocp":
			mtv++
		case "alice":
			alice++
		}
	}
	if mtv != 1 || alice != 1 {
		t.Errorf("a person's request must be a row of its own and leave the MTV row named MTV: mtv %d alice %d", mtv, alice)
	}
	sa := entry("2026-11-10T09:00:30Z", "system:serviceaccount:openshift-mtv:forklift-controller", "create", "virtualmachines", "", "web", 201)
	sa.Cluster = true
	rows := w.audited(t, read(sa))
	r := find(t, rows, "Created")
	if r["initiator"] != "MTV plan to-ocp" || r["auditId"] != sa.ID || len(rows) != 1 {
		t.Errorf("the platform account renamed the row or added a second: %s", dump(rows))
	}
}
