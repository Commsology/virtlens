package httpapi_test

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/httpapi"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

func newDemoServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(httpapi.New(httpapi.Config{
		Static:   fstest.MapFS{"index.html": {Data: []byte("x")}},
		Cluster:  demo.Cluster(),
		Snapshot: demo.Snapshot(),
	}))
	t.Cleanup(srv.Close)
	return srv
}

type tableResponse struct {
	Table           string `json:"table"`
	Total           int    `json:"total"`
	UnfilteredTotal int    `json:"unfilteredTotal"`
	Page            int    `json:"page"`
	PageSize        int    `json:"pageSize"`
	Rows            []struct {
		ID    string         `json:"id"`
		Cells map[string]any `json:"cells"`
	} `json:"rows"`
	Facets map[string]map[string]int `json:"facets"`
}

func getTable(t *testing.T, srv *httptest.Server, query string) tableResponse {
	t.Helper()
	res := get(t, srv.URL+"/api/v1/tables/vms?"+query, nil)
	if res.StatusCode != 200 {
		b, _ := io.ReadAll(res.Body)
		t.Fatalf("status %d: %s", res.StatusCode, b)
	}
	var out tableResponse
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestTablesListComesFromTheRegistry(t *testing.T) {
	srv := newDemoServer(t)
	res := get(t, srv.URL+"/api/v1/tables", nil)
	if res.StatusCode != 200 || !strings.HasPrefix(res.Header.Get("Content-Type"), "application/json") {
		t.Fatalf("status %d, type %q", res.StatusCode, res.Header.Get("Content-Type"))
	}
	var body struct {
		Groups []string `json:"groups"`
		Tables []struct {
			ID      string `json:"id"`
			Title   string `json:"title"`
			Group   string `json:"group"`
			Columns []struct {
				Key     string `json:"key"`
				Label   string `json:"label"`
				Type    string `json:"type"`
				Default bool   `json:"default"`
				Filter  string `json:"filter"`
				Sort    bool   `json:"sort"`
			} `json:"columns"`
		} `json:"tables"`
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(body.Groups, tables.Groups) {
		t.Errorf("groups %v, want the registry's %v in its order", body.Groups, tables.Groups)
	}
	reg := tables.All()
	if len(body.Tables) != len(reg) {
		t.Fatalf("%d tables, registry has %d", len(body.Tables), len(reg))
	}
	for i, tbl := range reg {
		got := body.Tables[i]
		if got.ID != tbl.ID || got.Title != tbl.Title || got.Group != tbl.Group || len(got.Columns) != len(tbl.Columns) {
			t.Fatalf("table %d: %+v", i, got)
		}
		for j, c := range tbl.Columns {
			g := got.Columns[j]
			if g.Key != c.Key || g.Label != c.Label || g.Type != string(c.Type) || g.Default != c.Default ||
				g.Filter != string(c.Filter) || g.Sort != c.Sort {
				t.Errorf("column %s: %+v", c.Key, g)
			}
		}
	}
}

func TestTableRowsAreFilteredSortedAndPaged(t *testing.T) {
	srv := newDemoServer(t)
	all := getTable(t, srv, "")
	if all.Table != "vms" || all.Page != 1 || all.PageSize != 25 || len(all.Rows) != 25 || all.Total != all.UnfilteredTotal || all.Total < 26 {
		t.Fatalf("defaults: table=%s page=%d size=%d rows=%d total=%d/%d", all.Table, all.Page, all.PageSize, len(all.Rows), all.Total, all.UnfilteredTotal)
	}
	stopped := getTable(t, srv, "filter=status:eq:Stopped&sort=name:desc")
	if stopped.Total == 0 || stopped.Total >= all.Total || stopped.UnfilteredTotal != all.Total {
		t.Fatalf("stopped total %d of %d", stopped.Total, stopped.UnfilteredTotal)
	}
	prev := "￿"
	for _, r := range stopped.Rows {
		if r.Cells["status"] != "Stopped" {
			t.Errorf("row %s has status %v", r.ID, r.Cells["status"])
		}
		name := r.Cells["name"].(string)
		if name > prev {
			t.Errorf("not sorted descending: %s after %s", name, prev)
		}
		prev = name
	}
	page2 := getTable(t, srv, "sort=name&page=2&pageSize=10")
	first := getTable(t, srv, "sort=name&page=1&pageSize=10")
	if page2.Rows[0].ID == first.Rows[0].ID || len(page2.Rows) != 10 {
		t.Fatalf("page 2 starts with %s, page 1 with %s", page2.Rows[0].ID, first.Rows[0].ID)
	}
	if got := all.Facets["status"]["Running"] + all.Facets["status"]["Stopped"]; got == 0 {
		t.Fatalf("facets %v", all.Facets)
	}
}

func TestNotKnownCellsAreJSONNullNotZero(t *testing.T) {
	srv := newDemoServer(t)
	r := getTable(t, srv, "filter=name:eq:legacy-it-01")
	if len(r.Rows) != 1 {
		t.Fatalf("%d rows", len(r.Rows))
	}
	for _, k := range []string{"vcpus", "memory", "node", "ip", "agent"} {
		v, present := r.Rows[0].Cells[k]
		if !present || v != nil {
			t.Errorf("%s = %v (present %v), want null", k, v, present)
		}
	}
}

func TestBadQueriesAre400WithAMessageNamingTheProblem(t *testing.T) {
	srv := newDemoServer(t)
	for _, c := range []struct{ query, want string }{
		{"filter=colour:eq:red", `unknown filter column "colour"`},
		{"filter=status:like:Run", `unknown filter operator "like"`},
		{"filter=status:gte:Run", `operator "gte" is not valid for column "status"`},
		{"sort=colour", `unknown sort column "colour"`},
		{"page=0", "page must be"},
		{"columns=name,colour", `unknown column "colour"`},
	} {
		for _, p := range []string{"/api/v1/tables/vms?", "/api/v1/tables/vms.csv?"} {
			res := get(t, srv.URL+p+c.query, nil)
			var body struct {
				Error string `json:"error"`
			}
			_ = json.NewDecoder(res.Body).Decode(&body)
			if res.StatusCode != 400 || !strings.Contains(body.Error, c.want) {
				t.Errorf("%s%s: status %d, error %q, want 400 containing %q", p, c.query, res.StatusCode, body.Error, c.want)
			}
			if !strings.HasPrefix(res.Header.Get("Content-Type"), "application/json") {
				t.Errorf("%s%s: error content type %q", p, c.query, res.Header.Get("Content-Type"))
			}
		}
	}
}

func TestUnknownTableIs404(t *testing.T) {
	srv := newDemoServer(t)
	for _, p := range []string{"/api/v1/tables/nope", "/api/v1/tables/nope.csv"} {
		if res := get(t, srv.URL+p, nil); res.StatusCode != 404 {
			t.Errorf("%s: status %d", p, res.StatusCode)
		}
	}
}

func TestCSVIsTheFilteredRowsOfAllPagesAndIsAnAttachment(t *testing.T) {
	srv := newDemoServer(t)
	const q = "q=r&filter=status:in:Running,Paused&sort=memory:desc"
	res := get(t, srv.URL+"/api/v1/tables/vms.csv?"+q, nil)
	if res.StatusCode != 200 {
		t.Fatalf("status %d", res.StatusCode)
	}
	if ct := res.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/csv") {
		t.Errorf("Content-Type %q", ct)
	}
	if cd := res.Header.Get("Content-Disposition"); cd != `attachment; filename="vms.csv"` {
		t.Errorf("Content-Disposition %q", cd)
	}
	recs, err := csv.NewReader(res.Body).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	var screen []string
	for page := 1; ; page++ {
		r := getTable(t, srv, fmt.Sprintf("%s&page=%d&pageSize=7", q, page))
		if len(r.Rows) == 0 {
			break
		}
		for _, row := range r.Rows {
			screen = append(screen, row.ID)
		}
	}
	if len(recs)-1 != len(screen) || len(screen) < 8 {
		t.Fatalf("csv rows %d, screen rows %d", len(recs)-1, len(screen))
	}
	for i, id := range screen {
		ns, name, _ := strings.Cut(id, "/")
		if recs[i+1][0] != name || recs[i+1][1] != ns {
			t.Errorf("row %d: csv %s/%s, screen %s", i, recs[i+1][1], recs[i+1][0], id)
		}
	}
}

func TestCSVAcceptsTheVisibleColumnsInOrder(t *testing.T) {
	srv := newDemoServer(t)
	res := get(t, srv.URL+"/api/v1/tables/vms.csv?columns=status,name&filter=name:eq:web-01", nil)
	recs, _ := csv.NewReader(res.Body).ReadAll()
	if len(recs) != 2 || strings.Join(recs[0], "|") != "Status|VM|Cluster|Cluster UID" || !strings.HasPrefix(strings.Join(recs[1], "|"), "Running|web-01|demo-cluster|") {
		t.Fatalf("records %q", recs)
	}
}

func TestTablesEndpointsWorkWithoutASnapshot(t *testing.T) {
	srv := httptest.NewServer(httpapi.New(httpapi.Config{Static: fstest.MapFS{}, Cluster: demo.Cluster()}))
	t.Cleanup(srv.Close)
	r := getTable(t, srv, "")
	if r.Total != 0 || r.UnfilteredTotal != 0 || r.Rows == nil {
		t.Fatalf("%+v", r)
	}
	if res, err := http.Post(srv.URL+"/api/v1/tables/vms", "text/plain", nil); err != nil || res.StatusCode != 405 {
		t.Fatalf("POST: %v %v", err, res)
	}
}

func TestATablePartlyReadableIsServedWithItsRowsAndAPartialStateNamingTheRefusal(t *testing.T) {
	s := demo.Snapshot()
	s.Scope.Refusals = append(s.Scope.Refusals, snapshot.Refusal{Resource: "persistentvolumeclaims", Verb: "list", Role: "view"})
	srv := httptest.NewServer(httpapi.New(httpapi.Config{
		Static: fstest.MapFS{"index.html": {Data: []byte("x")}}, Cluster: demo.Cluster(), Snapshot: s,
	}))
	t.Cleanup(srv.Close)
	res := get(t, srv.URL+"/api/v1/tables/disks", nil)
	var out struct {
		State, StateMessage string
		Total               int
	}
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != 200 || out.State != "partial" || !strings.Contains(out.StateMessage, "persistentvolumeclaims") || out.Total == 0 {
		t.Errorf("status %d, %+v", res.StatusCode, out)
	}
}
