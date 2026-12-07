package httpapi_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/httpapi"
)

type searchBody struct {
	Total     int  `json:"total"`
	Truncated bool `json:"truncated"`
	Groups    []struct {
		Table string `json:"table"`
		Title string `json:"title"`
		Total int    `json:"total"`
		Hits  []struct {
			Column string `json:"column"`
			Label  string `json:"label"`
			Value  string `json:"value"`
			Rows   int    `json:"rows"`
			Href   string `json:"href"`
			VM     string `json:"vm"`
		} `json:"hits"`
	} `json:"groups"`
}

func demoSearch(t *testing.T, cfg httpapi.Config) http.Handler {
	t.Helper()
	cfg.Static = fstest.MapFS{"index.html": {Data: []byte("x")}}
	cfg.Cluster = demo.Cluster()
	cfg.Snapshot = demo.Snapshot()
	return httpapi.New(cfg)
}

func getSearch(h http.Handler, q string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/search?q="+q, nil))
	return rec
}

func TestSearchFindsAVMByNameAndAnIPAndAMACInDemoMode(t *testing.T) {
	h := demoSearch(t, httpapi.Config{})
	for q, table := range map[string]string{"etl-01": "vms", "10.205.4.21": "nics", "02:00:00:2c:27:f7": "nics"} {
		rec := getSearch(h, q)
		if rec.Code != 200 || rec.Header().Get("Cache-Control") != "no-store" || !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") {
			t.Fatalf("%q: %d %v", q, rec.Code, rec.Header())
		}
		var b searchBody
		if err := json.Unmarshal(rec.Body.Bytes(), &b); err != nil {
			t.Fatal(err)
		}
		found := false
		for _, g := range b.Groups {
			found = found || g.Table == table && len(g.Hits) > 0
		}
		if !found {
			t.Errorf("%q: %+v", q, b)
		}
	}
}

func TestSearchRefusesAQueryThatIsMissingTooShortOrTooLong(t *testing.T) {
	h := demoSearch(t, httpapi.Config{})
	for _, q := range []string{"", "a", "%20a%20", strings.Repeat("x", 129)} {
		rec := getSearch(h, q)
		if rec.Code != 400 {
			t.Errorf("%q: %d", q, rec.Code)
		}
		if !strings.Contains(rec.Body.String(), "error") {
			t.Errorf("%q: %s", q, rec.Body.String())
		}
	}
	if rec := getSearch(h, "ab"); rec.Code != 200 {
		t.Errorf("two characters: %d", rec.Code)
	}
}

func TestSearchIsLimitedPerMinute(t *testing.T) {
	h := demoSearch(t, httpapi.Config{SearchesPerMinute: 3})
	for i := 0; i < 3; i++ {
		if rec := getSearch(h, "etl"); rec.Code != 200 {
			t.Fatalf("search %d: %d", i, rec.Code)
		}
	}
	rec := getSearch(h, "etl")
	if rec.Code != 429 || rec.Header().Get("Retry-After") != "60" {
		t.Fatalf("%d %v", rec.Code, rec.Header())
	}
	var e map[string]string
	_ = json.Unmarshal(rec.Body.Bytes(), &e)
	if !strings.Contains(e["error"], "Too many searches") {
		t.Errorf("%v", e)
	}
}

func TestSearchOnlyReadsPost(t *testing.T) {
	h := demoSearch(t, httpapi.Config{})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/search?q=etl", nil))
	if rec.Code != 405 {
		t.Fatal(rec.Code)
	}
}

func TestSearchNeedsASessionAndGivesALimitedUserOnlyTheirOwnNamespaces(t *testing.T) {
	for _, order := range []string{"admin first", "alice first"} {
		t.Run(order, func(t *testing.T) {
			e := newInvEnv(t, nil)
			if r := e.do(t, "GET", "/api/v1/search?q=b-vm", nil); r.StatusCode != 401 {
				t.Fatalf("without a session: %d", r.StatusCode)
			}
			if order == "admin first" {
				admin, _ := e.signIn(t, "tok-admin")
				for _, q := range []string{"b-vm", "team-b", "node-b"} {
					r := e.get(t, "/api/v1/search?q="+q, admin)
					if r.StatusCode != 200 || !strings.Contains(string(r.Body), q) {
						t.Fatalf("the full-read user finds nothing for %q: %d %s", q, r.StatusCode, r.Body)
					}
				}
			}
			alice, _ := e.signIn(t, "tok-alice")
			for _, q := range []string{"b-vm", "team-b", "node-b", "c-vm", "team-c", "node-c", "-vm", "team", "node"} {
				r := e.get(t, "/api/v1/search?q="+q, alice)
				if r.StatusCode != 200 {
					t.Fatalf("%q: %d %s", q, r.StatusCode, r.Body)
				}
				for _, secret := range otherTeams {
					if strings.Contains(string(r.Body), secret) {
						t.Errorf("%q: %q reached a limited user: %.300s", q, secret, r.Body)
					}
				}
			}
			var own searchBody
			if err := json.Unmarshal(e.get(t, "/api/v1/search?q=a-vm", alice).Body, &own); err != nil || own.Total == 0 {
				t.Errorf("alice cannot find her own VM: %+v %v", own, err)
			}
		})
	}
}

func TestSearchIsLimitedPerSessionNotPerServer(t *testing.T) {
	e := newInvEnv(t, func(o *invOpts) { o.searchesPerMn = 2 })
	alice, _ := e.signIn(t, "tok-alice")
	admin, _ := e.signIn(t, "tok-admin")
	for i := 0; i < 2; i++ {
		if r := e.get(t, "/api/v1/search?q=a-vm", alice); r.StatusCode != 200 {
			t.Fatalf("alice %d: %d", i, r.StatusCode)
		}
	}
	if r := e.get(t, "/api/v1/search?q=a-vm", alice); r.StatusCode != 429 {
		t.Fatalf("alice's third: %d", r.StatusCode)
	}
	if r := e.get(t, "/api/v1/search?q=b-vm", admin); r.StatusCode != 200 {
		t.Fatalf("another session is not held back by alice's searches: %d", r.StatusCode)
	}
}

func TestALimitedUsersLabelHitCountsAndLinksCoverOnlyTheirOwnNamespaces(t *testing.T) {
	e := newInvEnv(t, nil)
	e.cluster.LabelVM("team-a", "a-vm", map[string]any{"tier": "gold"})
	e.cluster.LabelVM("team-b", "b-vm", map[string]any{"tier": "gold"})
	e.cluster.LabelVM("team-c", "c-vm", map[string]any{"tier": "gold-plus"})
	admin, _ := e.signIn(t, "tok-admin")
	var all searchBody
	if err := json.Unmarshal(e.get(t, "/api/v1/search?q=tier=gold", admin).Body, &all); err != nil {
		t.Fatal(err)
	}
	if h := labelHit(all, "tier=gold"); h.Rows != 2 {
		t.Fatalf("the full-read user's hit counts %d rows, want 2: %+v", h.Rows, all)
	}
	alice, _ := e.signIn(t, "tok-alice")
	r := e.get(t, "/api/v1/search?q=tier=gold", alice)
	var own searchBody
	if err := json.Unmarshal(r.Body, &own); err != nil {
		t.Fatal(err)
	}
	h := labelHit(own, "tier=gold")
	if h.Rows != 1 || labelHit(own, "tier=gold-plus").Value != "" {
		t.Fatalf("alice's hit counts only her own VM, and never team-c's label: %s", r.Body)
	}
	rows := e.get(t, "/api/v1/tables/vms?"+strings.TrimPrefix(strings.TrimPrefix(h.Href, "/vms?"), "?"), alice)
	if rows.StatusCode != 200 || !strings.Contains(string(rows.Body), "a-vm") {
		t.Fatalf("the link does not open her VM: %d %s", rows.StatusCode, rows.Body)
	}
	for _, secret := range otherTeams {
		if strings.Contains(string(r.Body), secret) || strings.Contains(string(rows.Body), secret) {
			t.Errorf("%q reached a limited user through a label hit or its link", secret)
		}
	}
}

func labelHit(b searchBody, value string) (hit struct {
	Column string `json:"column"`
	Label  string `json:"label"`
	Value  string `json:"value"`
	Rows   int    `json:"rows"`
	Href   string `json:"href"`
	VM     string `json:"vm"`
}) {
	for _, g := range b.Groups {
		for _, h := range g.Hits {
			if g.Table == "vms" && h.Column == "labels" && h.Value == value {
				return h
			}
		}
	}
	return hit
}
