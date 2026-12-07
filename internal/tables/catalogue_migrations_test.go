package tables_test

import (
	"slices"
	"testing"

	"github.com/neil1taylor/virtlens/internal/tables"
)

func vmimJSON(ns, name, vmi, meta, status string) string {
	return `{"metadata":{"name":"` + name + `","namespace":"` + ns + `","creationTimestamp":"2026-11-19T07:59:00Z"` + meta + `},"spec":{"vmiName":"` + vmi + `"},"status":` + status + `}`
}

func TestAMigrationRowShowsSourceTargetStartEndDurationAndReason(t *testing.T) {
	rows := catSnap{of: map[string][]string{cVMIMs: {
		vmimJSON("prod", "kubevirt-evacuation-a1", "db-01", `,"annotations":{"kubevirt.io/evacuationMigration":"node-1"}`,
			`{"phase":"Succeeded","migrationState":{"sourceNode":"node-1","targetNode":"node-2","startTimestamp":"2026-11-19T08:00:00Z","endTimestamp":"2026-11-19T08:00:40Z","completed":true,"mode":"PreCopy"}}`),
		// Still running: no end and so no duration, which is not 0.
		vmimJSON("prod", "kubevirt-migrate-vm-b2", "web-01", "",
			`{"phase":"Running","migrationState":{"sourceNode":"node-2","targetNode":"node-3","startTimestamp":"2026-11-19T08:10:00Z","mode":"PostCopy"}}`),
		// Never reached a node: start and end come from the phase changes and include the time it
		// waited, so the duration is not known (it would be the queue, not the migration).
		vmimJSON("prod", "kubevirt-workload-update-c3", "cache-01", "",
			`{"phase":"Failed","phaseTransitionTimestamps":[{"phase":"Pending","phaseTransitionTimestamp":"2026-11-19T08:00:00Z"},{"phase":"Failed","phaseTransitionTimestamp":"2026-11-19T08:03:00Z"}]}`),
		vmimJSON("prod", "my-own-job", "cache-02", "", `{"phase":"Pending"}`),
		vmimJSON("prod", "kubevirt-migrate-vm-d4", "x-01", "", `{}`),
	}}}.rows(t, "migrations")
	catWant(t, "migrations", rows, map[string]map[string]tables.Cell{
		"prod/kubevirt-evacuation-a1": {"vm": "db-01", "namespace": "prod", "name": "kubevirt-evacuation-a1", "phase": "Succeeded", "sourceNode": "node-1", "targetNode": "node-2",
			"start": "2026-11-19T08:00:00Z", "end": "2026-11-19T08:00:40Z", "duration": int64(40), "mode": "PreCopy", "reason": "Evacuation", "failureReason": nil, "crossCluster": "No"},
		"prod/kubevirt-migrate-vm-b2": {"phase": "Running", "start": "2026-11-19T08:10:00Z", "end": nil, "duration": nil, "mode": "PostCopy", "reason": "Manual"},
		"prod/kubevirt-workload-update-c3": {"phase": "Failed", "sourceNode": nil, "targetNode": nil, "start": "2026-11-19T08:00:00Z", "end": "2026-11-19T08:03:00Z", "duration": nil, "startBasis": "first phase change (includes queued time)",
			"mode": nil, "reason": "Workload update", "failureReason": nil},
		"prod/my-own-job":             {"phase": "Pending", "start": "2026-11-19T07:59:00Z", "end": nil, "reason": nil, "startBasis": "creation (includes queued time)", "duration": nil},
		"prod/kubevirt-migrate-vm-d4": {"phase": nil, "start": "2026-11-19T07:59:00Z", "duration": nil},
	})
}

func TestARepeatedFailureIsCountedPerVMNotPerNamespaceOrName(t *testing.T) {
	failed := func(ns, name, vmi string) string {
		return vmimJSON(ns, name, vmi, "", `{"phase":"Failed","migrationState":{"failed":true,"failureReason":"migration timed out after 150 seconds per GiB of data","startTimestamp":"2026-11-19T08:00:00Z","endTimestamp":"2026-11-19T08:05:00Z"}}`)
	}
	rows := catSnap{of: map[string][]string{cVMIMs: {
		failed("prod", "m1", "gateway-01"), failed("prod", "m2", "gateway-01"), failed("prod", "m3", "gateway-01"),
		vmimJSON("prod", "m4", "gateway-01", "", `{"phase":"Succeeded","migrationState":{"completed":true}}`),
		// The same VM name in another namespace is another VM.
		failed("edge", "m5", "gateway-01"),
		// Failed by the flag alone, and by the phase alone.
		vmimJSON("prod", "m6", "db-01", "", `{"phase":"Running","migrationState":{"failed":true}}`),
		vmimJSON("prod", "m7", "db-01", "", `{"phase":"Failed"}`),
		vmimJSON("prod", "m8", "ok-01", "", `{"phase":"Succeeded"}`),
	}}}.rows(t, "migrations")
	catWant(t, "migrations", rows, map[string]map[string]tables.Cell{
		"prod/m1": {"failures": int64(3), "attempts": int64(4)}, "prod/m4": {"failures": int64(3), "attempts": int64(4)},
		"edge/m5": {"failures": int64(1), "attempts": int64(1)},
		"prod/m6": {"failures": int64(2), "attempts": int64(2)}, "prod/m7": {"failures": int64(2)},
		// A VM that never failed has 0 failures: every one of its migrations was read.
		"prod/m8": {"failures": int64(0), "attempts": int64(1)},
	})
}

func TestAFailureReasonShowsWhatTheClusterSaidWithAddressesReplaced(t *testing.T) {
	rows := catSnap{of: map[string][]string{cVMIMs: {
		vmimJSON("prod", "m1", "a", "", `{"phase":"Failed","migrationState":{"failed":true,"failureReason":"dial tcp 10.9.8.7:49152: i/o timeout"}}`),
		vmimJSON("prod", "m2", "a", "", `{"phase":"Failed"}`),
	}}}.rows(t, "migrations")
	catWant(t, "migrations", rows, map[string]map[string]tables.Cell{
		"prod/m1": {"failureReason": "dial tcp [address]: i/o timeout"},
		// A failure with no reason recorded is not known.
		"prod/m2": {"failureReason": nil},
	})
}

func TestACrossClusterMigrationIsMarked(t *testing.T) {
	rows := catSnap{of: map[string][]string{cVMIMs: {
		`{"metadata":{"name":"s","namespace":"prod"},"spec":{"vmiName":"a","sendTo":{}},"status":{"phase":"Running"}}`,
		`{"metadata":{"name":"r","namespace":"prod"},"spec":{"vmiName":"b","receive":{}},"status":{"phase":"Running"}}`,
		`{"metadata":{"name":"l","namespace":"prod"},"spec":{"vmiName":"c"},"status":{"phase":"Running"}}`,
	}}}.rows(t, "migrations")
	catWant(t, "migrations", rows, map[string]map[string]tables.Cell{"prod/s": {"crossCluster": "Yes"}, "prod/r": {"crossCluster": "Yes"}, "prod/l": {"crossCluster": "No"}})
}

func TestMigrationsAreNewestFirst(t *testing.T) {
	s := catSnap{of: map[string][]string{cVMIMs: {
		vmimJSON("prod", "a", "x", "", `{"phase":"Succeeded","migrationState":{"startTimestamp":"2026-11-19T01:00:00Z"}}`),
		vmimJSON("prod", "b", "x", "", `{"phase":"Succeeded","migrationState":{"startTimestamp":"2026-11-19T05:00:00Z"}}`),
		vmimJSON("prod", "c", "x", "", `{"phase":"Succeeded","migrationState":{"startTimestamp":"2026-11-19T03:00:00Z"}}`),
	}}}
	if got, want := s.order(t, "migrations"), []string{"prod/b", "prod/c", "prod/a"}; !slices.Equal(got, want) {
		t.Errorf("rows %v, want %v", got, want)
	}
}

func TestTheMigrationsTableDefinesItsColumns(t *testing.T) {
	want := []string{"vm", "namespace", "name", "phase", "sourceNode", "targetNode", "start", "end", "duration", "startBasis", "mode", "reason", "failureReason", "failures", "attempts", "crossCluster", "console"}
	if got := catColumns(t, "migrations"); !slices.Equal(got, want) {
		t.Errorf("columns %v, want %v", got, want)
	}
	tbl := catTable(t, "migrations")
	if c, _ := tbl.Column("duration"); c.Type != tables.TypeDuration || c.Unit != "seconds" || c.Filter != tables.FilterRange {
		t.Errorf("duration %+v", c)
	}
	for _, k := range []string{"sourceNode", "targetNode"} {
		if c, _ := tbl.Column(k); c.Type != tables.TypeLink || c.LinkTable != "nodes" || c.LinkColumn != "name" {
			t.Errorf("%s %+v", k, c)
		}
	}
	if tbl.Needs != "virtualmachineinstancemigrations.kubevirt.io" {
		t.Errorf("needs %q", tbl.Needs)
	}
}
