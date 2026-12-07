package httpapi_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"

	"github.com/neil1taylor/virtlens/internal/demo"
	vhealth "github.com/neil1taylor/virtlens/internal/health"
	"github.com/neil1taylor/virtlens/internal/httpapi"
)

type healthResponse struct {
	Counts   map[string]int `json:"counts"`
	Total    int            `json:"total"`
	Notices  []string       `json:"notices"`
	Kinds    []string       `json:"kinds"`
	Findings []struct {
		ID         string  `json:"id"`
		Check      string  `json:"check"`
		Severity   string  `json:"severity"`
		Kind       string  `json:"kind"`
		Namespace  *string `json:"namespace"`
		Object     *string `json:"object"`
		ObjectKind string  `json:"objectKind"`
		Related    []struct {
			Kind, Namespace, Name string
		} `json:"related"`
		Message string `json:"message"`
		Impact  string `json:"impact"`
		Fix     string `json:"fix"`
		DocURL  string `json:"docUrl"`
		Link    *struct {
			Table   string   `json:"table"`
			Filters []string `json:"filters"`
		} `json:"link"`
	} `json:"findings"`
	Namespaces []string `json:"namespaces"`
}

func health(t *testing.T, url string) (int, healthResponse, string) {
	t.Helper()
	res := get(t, url, nil)
	b, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	var h healthResponse
	if res.StatusCode == http.StatusOK {
		if err := json.Unmarshal(b, &h); err != nil {
			t.Fatalf("%s: %v: %.200s", url, err, b)
		}
	}
	return res.StatusCode, h, string(b)
}

func TestHealthListsEveryFindingWithItsCountsAndTheFixToTheObject(t *testing.T) {
	srv := newDemoServer(t)
	code, h, body := health(t, srv.URL+"/api/v1/health")
	if code != 200 {
		t.Fatalf("%d %s", code, body)
	}
	if h.Total == 0 || h.Total != len(h.Findings) || h.Counts["error"]+h.Counts["warning"]+h.Counts["info"] != h.Total {
		t.Errorf("total %d, findings %d, counts %v", h.Total, len(h.Findings), h.Counts)
	}
	if h.Findings[0].Severity != "error" {
		t.Errorf("the worst finding is not first: %s", h.Findings[0].Severity)
	}
	var linked bool
	for _, f := range h.Findings {
		if f.Message == "" || f.Impact == "" || f.Fix == "" || !strings.HasPrefix(f.DocURL, "https://kubevirt.io/") && !strings.HasPrefix(f.DocURL, "https://docs.ceph.com/") && !strings.HasPrefix(f.DocURL, "https://kubernetes.io/") && !strings.HasPrefix(f.DocURL, "https://docs.redhat.com/") || f.ID == "" {
			t.Errorf("a finding lacks a field: %+v", f)
		}
		if f.Check == "VM001" && f.Link != nil && f.Link.Table == "vms" && len(f.Link.Filters) == 2 {
			linked = true
		}
	}
	if !linked {
		t.Error("a VM finding does not link to its row of the VMs table")
	}
	if len(h.Notices) == 0 {
		t.Error("the demo cannot tell some things and says nothing about them")
	}
}

func TestHealthFiltersBySeverityKindAndNamespace(t *testing.T) {
	srv := newDemoServer(t)
	_, all, _ := health(t, srv.URL+"/api/v1/health")
	_, errs, _ := health(t, srv.URL+"/api/v1/health?severity=error")
	if errs.Total == 0 || errs.Total != all.Counts["error"] {
		t.Errorf("severity=error gave %d, the counts say %d", errs.Total, all.Counts["error"])
	}
	for _, f := range errs.Findings {
		if f.Severity != "error" {
			t.Errorf("a %s finding in severity=error", f.Severity)
		}
	}
	if errs.Counts["warning"] != all.Counts["warning"] {
		t.Error("the counts of the other severities change with the filter; the cards would not add up")
	}
	_, prod, _ := health(t, srv.URL+"/api/v1/health?ns=prod&kind=vm")
	if prod.Total == 0 || prod.Total >= all.Total {
		t.Errorf("ns=prod gave %d of %d", prod.Total, all.Total)
	}
	for _, f := range prod.Findings {
		inProd := f.Namespace != nil && *f.Namespace == "prod"
		for _, r := range f.Related {
			inProd = inProd || r.Namespace == "prod"
		}
		if !inProd || f.Kind != "vm" {
			t.Errorf("finding %s is not about prod or not a VM finding: %+v", f.ID, f)
		}
	}
	_, none, _ := health(t, srv.URL+"/api/v1/health?severity=info&ns=no-such-namespace")
	if none.Total != 0 || none.Findings == nil {
		t.Errorf("no match must be an empty list, got %+v", none)
	}
}

func TestHealthRefusesWhatItDoesNotKnow(t *testing.T) {
	srv := newDemoServer(t)
	for _, q := range []string{"severity=bad", "kind=nonsense", "severity=error&severity=bad"} {
		if code, _, body := health(t, srv.URL+"/api/v1/health?"+q); code != 400 || !strings.Contains(body, "error") {
			t.Errorf("%s: %d %s", q, code, body)
		}
	}
}

func TestALimitedUserGetsOnlyTheFindingsAboutTheirOwnObjects(t *testing.T) {
	for _, order := range []string{"admin first", "alice first"} {
		t.Run(order, func(t *testing.T) {
			e := newInvEnv(t, nil)
			for _, vm := range [][2]string{{"team-a", "a-vm"}, {"team-b", "b-vm"}, {"team-c", "c-vm"}} {
				e.cluster.SetPrintableStatus(vm[0], vm[1], "ErrImagePull")
			}
			if order == "admin first" {
				admin, _ := e.signIn(t, "tok-admin")
				var h healthResponse
				if err := json.Unmarshal(e.get(t, "/api/v1/health", admin).Body, &h); err != nil || h.Total < 3 {
					t.Fatalf("the full-read user's health: %v %+v", err, h)
				}
			}
			alice, _ := e.signIn(t, "tok-alice")
			for _, p := range []string{"/api/v1/health", "/api/v1/health?severity=info", "/api/v1/health?ns=team-b", "/api/v1/health?kind=vm&ns=team-c", "/api/v1/tables/findings", "/api/v1/tables/findings.csv", "/api/v1/tables/findings?q=b-vm"} {
				r := e.get(t, p, alice)
				if r.StatusCode != 200 {
					t.Fatalf("%s: %d %s", p, r.StatusCode, r.Body)
				}
				for _, secret := range otherTeams {
					if strings.Contains(string(r.Body), secret) {
						t.Errorf("%s: another team's data (%q) reached a limited user: %.300s", p, secret, r.Body)
					}
				}
			}
			var h healthResponse
			if err := json.Unmarshal(e.get(t, "/api/v1/health", alice).Body, &h); err != nil || h.Total == 0 {
				t.Fatalf("alice has findings about her own VM, got %v %+v", err, h)
			}
			for _, f := range h.Findings {
				if f.Namespace == nil || *f.Namespace != "team-a" {
					t.Errorf("alice got a finding about %v", f.Namespace)
				}
			}
		})
	}
}

func TestHealthNeedsASession(t *testing.T) {
	e := newInvEnv(t, nil)
	if r := e.do(t, "GET", "/api/v1/health", nil); r.StatusCode != 401 {
		t.Errorf("without a session: %d", r.StatusCode)
	}
}

func TestAFindingLinksToTheTableOfItsOwnKindAndAnAlertLinksToNone(t *testing.T) {
	srv := newDemoServer(t)
	_, h, _ := health(t, srv.URL+"/api/v1/health")
	seen := map[string]bool{}
	for _, f := range h.Findings {
		switch f.ObjectKind {
		case "Node":
			seen["node"] = true
			if f.Object == nil || f.Link == nil || f.Link.Table != "nodes" || len(f.Link.Filters) != 1 || f.Link.Filters[0] != "name:eq:"+*f.Object {
				t.Errorf("node finding %s links to %+v", f.ID, f.Link)
			}
		case "PersistentVolumeClaim":
			seen["pvc"] = true
			if f.Link == nil || f.Link.Table != "pvcs" || len(f.Link.Filters) != 2 {
				t.Errorf("claim finding %s links to %+v", f.ID, f.Link)
			}
		case "Alert":
			seen["alert"] = true
			if f.Link != nil {
				t.Errorf("alert finding %s links to %+v: no table lists alerts", f.ID, f.Link)
			}
		}
	}
	for _, k := range []string{"node", "pvc", "alert"} {
		if !seen[k] {
			t.Errorf("the demo has no %s finding to test with", k)
		}
	}
}

type countingSite struct{ begins atomic.Int32 }

func (c *countingSite) Begin() ([]vhealth.Check, func() []string) {
	c.begins.Add(1)
	return []vhealth.Check{{ID: "SITE-X", Kind: vhealth.KindVM, Run: func(vhealth.Input) vhealth.Output { return vhealth.Output{} }}}, func() []string { return nil }
}

func TestTheSiteRulesAreEvaluatedOncePerSnapshotNotOncePerRequest(t *testing.T) {
	c := &countingSite{}
	vhealth.SetSite(c)
	t.Cleanup(func() { vhealth.SetSite(nil) })
	srv := httptest.NewServer(httpapi.New(httpapi.Config{Static: fstest.MapFS{"index.html": {Data: []byte("x")}}, Cluster: demo.Cluster(), Snapshot: demo.Snapshot()}))
	t.Cleanup(srv.Close)
	for i := 0; i < 3; i++ {
		if code, _, body := health(t, srv.URL+"/api/v1/health"); code != http.StatusOK {
			t.Fatalf("status %d: %s", code, body)
		}
	}
	if got := c.begins.Load(); got != 1 {
		t.Errorf("the site rules were evaluated %d times for 3 requests, want 1", got)
	}
}
