package httpapi_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/neil1taylor/virtlens/internal/dashboard"
	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/httpapi"
)

func decodeDashboard(t *testing.T, body []byte) dashboard.Dashboard {
	t.Helper()
	var d dashboard.Dashboard
	if err := json.Unmarshal(body, &d); err != nil {
		t.Fatalf("not a dashboard: %.200s", body)
	}
	return d
}

func totalVMs(t *testing.T, d dashboard.Dashboard) int64 {
	t.Helper()
	for _, c := range d.Cards {
		if c.ID == "totalVMs" {
			if c.Value == nil {
				t.Fatalf("total VMs not known: %s", c.Reason)
			}
			return *c.Value
		}
	}
	t.Fatal("no totalVMs card")
	return 0
}

func TestTheDashboardIsServedInDemoMode(t *testing.T) {
	h := httpapi.New(httpapi.Config{Static: fstest.MapFS{"index.html": {Data: []byte("x")}}, Cluster: demo.Cluster(), Snapshot: demo.Snapshot()})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/dashboard", nil))
	if rec.Code != 200 || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("%d, cache-control %q", rec.Code, rec.Header().Get("Cache-Control"))
	}
	if n := totalVMs(t, decodeDashboard(t, rec.Body.Bytes())); n == 0 {
		t.Fatal("the demo dashboard counts no VMs")
	}
}

func TestTheDashboardNeedsASessionAndGivesEachUserOnlyTheirOwnNumbers(t *testing.T) {
	for _, order := range []string{"admin first", "alice first"} {
		t.Run(order, func(t *testing.T) {
			e := newInvEnv(t, nil)
			if r := e.do(t, "GET", "/api/v1/dashboard", nil); r.StatusCode != 401 {
				t.Fatalf("without a session: %d", r.StatusCode)
			}
			var admin = func() int64 {
				c, _ := e.signIn(t, "tok-admin")
				return totalVMs(t, decodeDashboard(t, e.get(t, "/api/v1/dashboard", c).Body))
			}
			if order == "admin first" && admin() != 3 {
				t.Fatal("the full-read user should count 3 VMs")
			}
			alice, _ := e.signIn(t, "tok-alice")
			r := e.get(t, "/api/v1/dashboard", alice)
			if r.StatusCode != 200 {
				t.Fatalf("%d %s", r.StatusCode, r.Body)
			}
			if n := totalVMs(t, decodeDashboard(t, r.Body)); n != 1 {
				t.Fatalf("alice counts %d VMs, want her 1", n)
			}
			d := decodeDashboard(t, r.Body)
			for _, c := range d.Cards {
				if c.ID == "totalVMs" && !strings.Contains(c.Note, "namespaces you can read") {
					t.Errorf("a limited user's VM count does not say whose VMs it counts: %+v", c)
				}
				if c.ID == "nodesReady" && (c.Value != nil || c.Reason == "") {
					t.Errorf("a user who cannot list nodes sees %+v: want not known with a reason", c)
				}
			}
			for _, ch := range d.Charts {
				if ch.ID != "vmsPerNode" {
					continue
				}
				if len(ch.Points) != 1 || ch.Points[0].Label != "node-a" || ch.Points[0].Value != 1 {
					t.Errorf("her VMs per node = %+v: want only node-a with 1", ch.Points)
				}
			}
			for _, secret := range otherTeams {
				if strings.Contains(string(r.Body), secret) {
					t.Errorf("another team's data (%q) reached a limited user: %.300s", secret, r.Body)
				}
			}
			if order == "alice first" && admin() != 3 {
				t.Fatal("the full-read user should count 3 VMs")
			}
		})
	}
}
