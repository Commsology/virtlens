package httpapi_test

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/tables"
)

type activityResponse struct {
	VM      string `json:"vm"`
	State   string `json:"state"`
	Message string `json:"stateMessage"`
	Columns []struct {
		Key   string `json:"key"`
		Label string `json:"label"`
		Type  string `json:"type"`
		Help  string `json:"help"`
	} `json:"columns"`
	Rows []struct {
		ID    string         `json:"id"`
		Cells map[string]any `json:"cells"`
	} `json:"rows"`
	Coverage struct {
		Events      *int    `json:"events"`
		EventsSince *string `json:"eventsSince"`
	} `json:"coverage"`
}

func activityBody(t *testing.T, res *http.Response) []byte {
	t.Helper()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func decodeActivity(t *testing.T, body []byte) activityResponse {
	t.Helper()
	var a activityResponse
	if err := json.Unmarshal(body, &a); err != nil {
		t.Fatalf("%v: %.300s", err, body)
	}
	return a
}

func TestTheActivityOfAVMHasTheTablesColumnsRowsAndWhatItLeavesOut(t *testing.T) {
	srv := newDemoServer(t)
	res := get(t, srv.URL+"/api/v1/vms/prod/web-02/activity", nil)
	if res.StatusCode != 200 {
		t.Fatalf("status %d", res.StatusCode)
	}
	var a activityResponse
	if err := json.NewDecoder(res.Body).Decode(&a); err != nil {
		t.Fatal(err)
	}
	if a.VM != "prod/web-02" || a.State != "ok" {
		t.Errorf("vm %q state %q", a.VM, a.State)
	}
	tbl, ok := tables.Get("activity")
	if !ok {
		t.Fatal("no activity table")
	}
	if len(a.Columns) != len(tbl.Columns) {
		t.Fatalf("columns %d, the registry has %d", len(a.Columns), len(tbl.Columns))
	}
	for i, c := range tbl.Columns {
		if a.Columns[i].Key != c.Key || a.Columns[i].Label != c.Label || a.Columns[i].Type != string(c.Type) || a.Columns[i].Help != c.Help {
			t.Errorf("column %d is %+v, the registry has %s", i, a.Columns[i], c.Key)
		}
	}
	if !strings.Contains(a.Message, "audit log") || !strings.Contains(a.Message, "about an hour") {
		t.Errorf("the answer must say who is not known and how far back events go: %q", a.Message)
	}
	var mig map[string]any
	for _, r := range a.Rows {
		if r.Cells["task"] == "Migration" {
			mig = r.Cells
		}
		if r.Cells["vm"] != "web-02" || r.Cells["namespace"] != "prod" {
			t.Errorf("a row of another VM: %v", r.Cells)
		}
		if ts, ok := r.Cells["time"].(string); ok {
			if _, err := time.Parse(time.RFC3339, ts); err != nil || !strings.HasSuffix(ts, "Z") {
				t.Errorf("a time is sent as UTC and the page shows it in its own zone: %q", ts)
			}
		}
	}
	if mig == nil || mig["initiator"] != "The cluster" || mig["outcome"] != "Succeeded" {
		t.Errorf("web-02 was drained by the cluster in the demo: %v", mig)
	}
	if a.Coverage.Events == nil || *a.Coverage.Events == 0 || a.Coverage.EventsSince == nil {
		t.Errorf("coverage %+v: the demo holds events", a.Coverage)
	}
}

func TestAFailedMigrationOnTheDemoSaysHowFarItGot(t *testing.T) {
	srv := newDemoServer(t)
	res := get(t, srv.URL+"/api/v1/vms/edge/gateway-01/activity", nil)
	if res.StatusCode != 200 {
		t.Fatalf("status %d", res.StatusCode)
	}
	a := decodeActivity(t, activityBody(t, res))
	failed := 0
	for _, r := range a.Rows {
		if r.Cells["task"] == "Migration" && r.Cells["outcome"] == "Failed" && r.Cells["source"] != "Event" {
			failed++
			if d, _ := r.Cells["detail"].(string); !strings.Contains(d, "Failed after reaching") {
				t.Errorf("a failed migration must say how far it got: %q", d)
			}
		}
	}
	// The migrations table counts the failures of each VM among the migrations the cluster still holds.
	tbl, _ := tables.Get("migrations")
	want := 0
	for _, r := range tbl.Rows(demo.Snapshot()) {
		if r.Cells["vm"] == "gateway-01" && r.Cells["phase"] == "Failed" {
			want++
		}
	}
	if want == 0 || failed != want {
		t.Errorf("the migrations table has %d failed migrations of gateway-01, the page shows %d", want, failed)
	}
}

func TestTheActivityOfAVMThatIsNotThereIs404AndNamesNothing(t *testing.T) {
	srv := newDemoServer(t)
	res := get(t, srv.URL+"/api/v1/vms/prod/nope/activity", nil)
	if res.StatusCode != 404 {
		t.Fatalf("status %d", res.StatusCode)
	}
	if body := activityBody(t, res); !strings.Contains(string(body), "No such VM.") || strings.Contains(string(body), "nope") {
		t.Errorf("%s", body)
	}
}

func TestALimitedUserGetsTheActivityOfTheirOwnVMsOnly(t *testing.T) {
	e := newInvEnv(t, nil)
	alice, _ := e.signIn(t, "tok-alice")
	own := e.get(t, "/api/v1/vms/team-a/a-vm/activity", alice)
	if own.StatusCode != 200 {
		t.Fatalf("own VM: %d %s", own.StatusCode, own.Body)
	}
	for _, secret := range otherTeams {
		if strings.Contains(string(own.Body), secret) {
			t.Errorf("another team's name %q reached a limited user: %.300s", secret, own.Body)
		}
	}
	if other := e.get(t, "/api/v1/vms/team-b/b-vm/activity", alice); other.StatusCode != 404 || strings.Contains(string(other.Body), "b-vm") {
		t.Errorf("another team's VM: %d %s", other.StatusCode, other.Body)
	}
	if r := e.do(t, "GET", "/api/v1/vms/team-a/a-vm/activity", nil); r.StatusCode != 401 {
		t.Errorf("without a session: %d", r.StatusCode)
	}
	if v := e.cluster.Violations(); len(v) != 0 {
		t.Fatalf("writes: %v", v)
	}
}

func TestPodEventsAreHiddenByDefaultCountedAndShownOnRequest(t *testing.T) {
	srv := newDemoServer(t)
	read := func(query string) (activityResponse, int) {
		res := get(t, srv.URL+"/api/v1/vms/prod/web-01/activity"+query, nil)
		if res.StatusCode != 200 {
			t.Fatalf("status %d", res.StatusCode)
		}
		body := activityBody(t, res)
		var extra struct {
			Hidden *int `json:"hiddenPodEvents"`
		}
		if err := json.Unmarshal(body, &extra); err != nil || extra.Hidden == nil {
			t.Fatalf("the answer must say how many pod events it hides, 0 included: %.300s", body)
		}
		return decodeActivity(t, body), *extra.Hidden
	}
	podRows := func(a activityResponse) int {
		n := 0
		for _, r := range a.Rows {
			if r.Cells["source"] == "Pod event" {
				n++
			}
		}
		return n
	}
	off, hidden := read("")
	if hidden == 0 || podRows(off) != 0 {
		t.Fatalf("by default the demo's launcher pod events are hidden and counted: hidden %d, shown %d", hidden, podRows(off))
	}
	on, none := read("?podEvents=true")
	if none != 0 || podRows(on) != hidden {
		t.Errorf("with podEvents=true all %d are shown and none hidden: hidden %d, shown %d", hidden, none, podRows(on))
	}
	if len(on.Rows) != len(off.Rows)+hidden {
		t.Errorf("rows %d with pod events, %d without, %d hidden", len(on.Rows), len(off.Rows), hidden)
	}
}

func TestTheActivityTableKeepsPodEventsForTheExports(t *testing.T) {
	tbl, _ := tables.Get("activity")
	n := 0
	for _, r := range tbl.Rows(demo.Snapshot()) {
		if r.Cells["source"] == "Pod event" {
			n++
		}
	}
	if n == 0 {
		t.Error("the table, which the CSV and workbook read, must keep the pod events")
	}
}

func TestAWarningPodEventOnTheDemoStaysInTheDefaultList(t *testing.T) {
	srv := newDemoServer(t)
	a := decodeActivity(t, activityBody(t, get(t, srv.URL+"/api/v1/vms/prod/web-02/activity", nil)))
	found := false
	for _, r := range a.Rows {
		if d, _ := r.Cells["detail"].(string); strings.HasPrefix(d, "Unhealthy") && r.Cells["outcome"] == "Warning" {
			found = true
		}
	}
	if !found {
		t.Error("web-02's failed readiness probe is a Warning and must not be hidden")
	}
}
