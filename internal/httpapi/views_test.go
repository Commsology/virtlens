package httpapi_test

import (
	"encoding/json"
	"io"
	"net/url"
	"strings"
	"testing"
)

type viewCheckBody struct {
	Valid    bool `json:"valid"`
	Problems []struct {
		Field   string `json:"field"`
		Message string `json:"message"`
	} `json:"problems"`
}

func demoCheck(t *testing.T, query string) (int, viewCheckBody) {
	t.Helper()
	srv := newDemoServer(t)
	res := get(t, srv.URL+"/api/v1/views/check?"+query, nil)
	raw, _ := io.ReadAll(res.Body)
	var b viewCheckBody
	if err := json.Unmarshal(raw, &b); err != nil {
		t.Fatalf("%d not JSON: %.200s", res.StatusCode, raw)
	}
	return res.StatusCode, b
}

func TestCheckingAViewThatFitsTheTableSaysValid(t *testing.T) {
	q := url.Values{"table": {"vms"}, "q": {"status:running -ns:dev"}, "filter": {"vcpus:gte:2"}, "sort": {"memory:desc"}, "columns": {"name,memory"}, "pageSize": {"50"}}
	code, b := demoCheck(t, q.Encode())
	if code != 200 || !b.Valid || len(b.Problems) != 0 {
		t.Errorf("%d %+v", code, b)
	}
}

func TestCheckingAViewListsEveryProblemWithItsPartAndAnUnknownTableIsOne(t *testing.T) {
	q := url.Values{"table": {"vms"}, "filter": {"colour:eq:red"}, "sort": {"shade"}, "columns": {"name,hue"}, "q": {"flavour:sweet"}}
	code, b := demoCheck(t, q.Encode())
	var got []string
	for _, p := range b.Problems {
		got = append(got, p.Field)
	}
	if code != 200 || b.Valid || strings.Join(got, ",") != "filter,sort,columns,q" {
		t.Errorf("%d %+v", code, b)
	}
	code, b = demoCheck(t, "table=nope")
	if code != 200 || b.Valid || len(b.Problems) != 1 || b.Problems[0].Field != "table" {
		t.Errorf("%d %+v", code, b)
	}
	code, _ = demoCheck(t, "")
	if code != 400 {
		t.Errorf("no table: %d", code)
	}
}

func TestATableAnswerCarriesHintsForSearchTokensItCouldNotUse(t *testing.T) {
	srv := newDemoServer(t)
	res := get(t, srv.URL+"/api/v1/tables/vms?q="+url.QueryEscape("colour:red"), nil)
	raw, _ := io.ReadAll(res.Body)
	var b struct {
		Hints []string `json:"hints"`
		Rows  []any    `json:"rows"`
	}
	if err := json.Unmarshal(raw, &b); err != nil || res.StatusCode != 200 {
		t.Fatalf("%d %.200s", res.StatusCode, raw)
	}
	if len(b.Hints) != 1 || !strings.Contains(b.Hints[0], "colour") || len(b.Rows) != 0 {
		t.Errorf("hints %q rows %d", b.Hints, len(b.Rows))
	}
	res = get(t, srv.URL+"/api/v1/tables/vms?q=web", nil)
	raw, _ = io.ReadAll(res.Body)
	if strings.Contains(string(raw), `"hints"`) {
		t.Errorf("a search with no hint has a hints field: %.200s", raw)
	}
}

func TestCheckingAViewNeedsASignedInUserAndReadsNoClusterData(t *testing.T) {
	e := newInvEnv(t, nil)
	if r := e.do(t, "GET", "/api/v1/views/check?table=vms", nil); r.StatusCode != 401 {
		t.Errorf("signed out: %d", r.StatusCode)
	}
	alice, _ := e.signIn(t, "tok-alice")
	r := e.get(t, "/api/v1/views/check?table=vms&filter=namespace:eq:team-b", alice)
	var b viewCheckBody
	if err := json.Unmarshal(r.Body, &b); err != nil || r.StatusCode != 200 || !b.Valid {
		t.Errorf("%d %s", r.StatusCode, r.Body)
	}
}

// A search token is only a filter over the caller's own snapshot. It must not
// tell a limited user that another team's namespace or VM exists: the answer for
// a namespace that is there and one that is not must be the same.
func TestATokenSearchNeverRevealsAnObjectTheUserCannotRead(t *testing.T) {
	e := newInvEnv(t, nil)
	e.serveCatalogueKinds()
	admin, _ := e.signIn(t, "tok-admin")
	alice, _ := e.signIn(t, "tok-alice")
	for _, table := range []string{"vms", "events"} {
		base := "/api/v1/tables/" + table
		if got := rowNames(t, e.get(t, base+"?q="+url.QueryEscape("ns:team-b"), admin)); len(got) == 0 {
			t.Fatalf("%s: the full-read user finds nothing in team-b, so the test proves nothing", table)
		}
		for _, ext := range []string{"", ".csv"} {
			hidden := e.get(t, base+ext+"?q="+url.QueryEscape("ns:team-b -status:nothing"), alice)
			absent := e.get(t, base+ext+"?q="+url.QueryEscape("ns:team-zzz -status:nothing"), alice)
			if hidden.StatusCode != 200 || string(hidden.Body) != string(absent.Body) {
				t.Errorf("%s%s: a namespace alice cannot read answers differently from one that does not exist:\n%.300s\n%.300s", table, ext, hidden.Body, absent.Body)
			}
		}
		for _, q := range []string{"ns:team-b", "-ns:team-a", "name:b-vm", "team-b", "-name:a-vm ns:team-c", "node:node-b"} {
			r := e.get(t, base+"?q="+url.QueryEscape(q)+"&pageSize=500", alice)
			for _, secret := range []string{"team-b", "team-c", "b-vm", "c-vm", "node-b", "node-c", "-secret"} {
				if strings.Contains(string(r.Body), secret) {
					t.Errorf("%s q=%q: %q reached a limited user: %.300s", table, q, secret, r.Body)
				}
			}
		}
	}
}

func TestAQueryStringOverEightKiBIsRefusedByTheTableTheCSVAndTheViewCheck(t *testing.T) {
	srv := newDemoServer(t)
	long := strings.Repeat("filter=colour:eq:x&", 600)
	for _, p := range []string{"/api/v1/tables/vms?" + long, "/api/v1/tables/vms.csv?" + long, "/api/v1/views/check?table=vms&" + long} {
		res := get(t, srv.URL+p, nil)
		raw, _ := io.ReadAll(res.Body)
		if res.StatusCode != 400 || !strings.Contains(string(raw), "8 KiB") || len(raw) > 400 {
			t.Errorf("%.40s: %d %.200s", p, res.StatusCode, raw)
		}
	}
	if res := get(t, srv.URL+"/api/v1/tables/vms?"+strings.Repeat("filter=name:contains:a&", 300), nil); res.StatusCode != 400 {
		t.Errorf("under 8 KiB with 300 filters: %d", res.StatusCode)
	}
}
