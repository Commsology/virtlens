package tables_test

import (
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

var checkupNow = time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)

func checkupSnap(t *testing.T, cms, jobs []string) *snapshot.Snapshot {
	t.Helper()
	return catSnap{of: map[string][]string{snapshot.ResConfigMaps: cms, snapshot.ResJobs: jobs}, takenAt: checkupNow}.snapshot(t)
}

func TestTheCheckupsTableIsRegisteredWithItsColumnsAndNeedsTheConfigMaps(t *testing.T) {
	tbl := catTable(t, "checkups")
	if tbl.Title != "Checkups" || tbl.Needs != snapshot.ResConfigMaps {
		t.Errorf("%q needs %q", tbl.Title, tbl.Needs)
	}
	want := map[string]tables.ColType{"namespace": tables.TypeString, "name": tables.TypeString, "checkup": tables.TypeString, "state": tables.TypeBadge,
		"succeeded": tables.TypeString, "failureReason": tables.TypeString, "started": tables.TypeTime, "completed": tables.TypeTime,
		"image": tables.TypeString, "summary": tables.TypeString, "reason": tables.TypeString, "runId": tables.TypeString, "madeBy": tables.TypeBadge, "console": tables.TypeURL}
	for key, typ := range want {
		c, ok := tbl.Column(key)
		if !ok || c.Type != typ || c.Help == "" {
			t.Errorf("column %s: %+v (found %v)", key, c, ok)
		}
	}
	if len(tbl.Columns) != len(want) {
		t.Errorf("%d columns, want %d", len(tbl.Columns), len(want))
	}
	if c, _ := tbl.Column("state"); c.Filter != tables.FilterEnum || !c.Default || !c.Sort {
		t.Errorf("state: %+v", c)
	}
}

func TestACheckupRowCarriesTheRawResultTheStateAndAnUnknownTimeIsNilNeverEmptyOrZero(t *testing.T) {
	s := checkupSnap(t, []string{
		`{"metadata":{"name":"a","namespace":"n","creationTimestamp":"2026-11-20T10:00:00Z","labels":{"kiagnose/checkup-type":"kubevirt-vm-latency","app.kubernetes.io/managed-by":"virtlens-checkup","virtlens.io/checkup-run":"0123456789"},"annotations":{"virtlens.io/checkup-image":"reg/x:1"}},
		  "data":{"status.succeeded":"true","status.startTimestamp":"2026-11-20T10:00:05Z","status.completionTimestamp":"2026-11-20T10:00:19Z","status.result.maxLatencyNanoSec":"244000","status.result.minLatencyNanoSec":"1","status.result.avgLatencyNanoSec":"2"}}`,
		`{"metadata":{"name":"b","namespace":"n","creationTimestamp":"2026-11-20T10:00:00Z","labels":{"kiagnose/checkup-type":"kubevirt-storage"}},"data":{}}`,
	}, nil)
	rows := map[string]tables.Row{}
	for _, r := range catTable(t, "checkups").Rows(s) {
		rows[r.ID] = r
	}
	a := rows["n/a"].Cells
	for k, want := range map[string]tables.Cell{"namespace": "n", "name": "a", "checkup": "Network latency", "state": "Succeeded", "succeeded": "true",
		"started": "2026-11-20T10:00:05Z", "completed": "2026-11-20T10:00:19Z", "image": "reg/x:1", "runId": "0123456789", "madeBy": "VirtLens"} {
		if a[k] != want {
			t.Errorf("a %s = %v, want %v", k, a[k], want)
		}
	}
	if !strings.Contains(a["summary"].(string), "max 0.244 ms") {
		t.Errorf("summary %v", a["summary"])
	}
	b := rows["n/b"].Cells
	for _, k := range []string{"started", "completed", "image", "succeeded", "failureReason", "runId", "summary"} {
		if b[k] != nil {
			t.Errorf("b %s = %#v, want nil (not known)", k, b[k])
		}
	}
	if b["checkup"] != "Storage" || b["state"] != "Not known" || b["madeBy"] != "Not VirtLens" || b["reason"] == nil {
		t.Errorf("b: %v", b)
	}
}

func TestTheCheckupsNoteSaysWhatTheUserDoesNotSeeAndABundleThatNeverReadCheckupsIsNotNoResults(t *testing.T) {
	tbl := catTable(t, "checkups")
	full := checkupSnap(t, nil, nil)
	if st := tbl.State(full); st.Kind != tables.StateOK || st.Message != "" {
		t.Errorf("a full-read user of a live cluster has nothing to be told: %+v", st)
	}
	limited := checkupSnap(t, nil, nil)
	limited.Scope = snapshot.Scope{Namespaces: []string{"prod"}}
	if m := tbl.State(limited).Message; !strings.Contains(m, "your own namespaces") {
		t.Errorf("a limited user is not told: %s", m)
	}
	unread := checkupSnap(t, nil, nil)
	unread.Unread = []string{snapshot.ResConfigMaps, snapshot.ResJobs}
	if m := tbl.State(unread).Message; !strings.Contains(m, "before VirtLens read checkups") || !strings.Contains(m, "does not mean") {
		t.Errorf("a recording that never listed checkups reads as none: %s", m)
	}
	noJobs := checkupSnap(t, nil, nil)
	noJobs.Scope.Refusals = []snapshot.Refusal{{Resource: snapshot.ResJobs}}
	if st := tbl.State(noJobs); st.Kind != tables.StatePartial || !strings.Contains(st.Message, "jobs.batch") {
		t.Errorf("%+v", st)
	}
	refused := checkupSnap(t, nil, nil)
	refused.Scope.Refusals = []snapshot.Refusal{{Resource: snapshot.ResConfigMaps}}
	if st := tbl.State(refused); st.Kind != tables.StateRefused {
		t.Errorf("%+v", st)
	}
}

func TestTheNoteSaysHowManyOlderRunsAreNotListed(t *testing.T) {
	s := checkupSnap(t, []string{
		`{"metadata":{"name":"older-runs-not-listed","namespace":"a","labels":{"virtlens.io/hidden":"true","kiagnose/checkup-type":"hidden"}},"data":{"hidden":"12"}}`,
		`{"metadata":{"name":"r","namespace":"a","labels":{"kiagnose/checkup-type":"kubevirt-storage"}},"data":{}}`,
	}, nil)
	if rows := catTable(t, "checkups").Rows(s); len(rows) != 1 {
		t.Errorf("%d rows", len(rows))
	}
	if m := catTable(t, "checkups").State(s).Message; !strings.Contains(m, "12 older results are not listed") || !strings.Contains(m, "newest 50") {
		t.Errorf("%s", m)
	}
}
