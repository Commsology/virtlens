package metrics_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/metrics"
	"github.com/neil1taylor/virtlens/internal/metrics/fakeprom"
)

// alertmanagerAnswer is what Alertmanager's /api/v2/alerts gives: one object per
// alert instance, with the state it is in and the silences and inhibitions that hold it back.
const alertmanagerAnswer = `[
 {"labels":{"alertname":"VirtHandlerDown","severity":"warning","operator_health_impact":"warning","kubernetes_operator_part_of":"kubevirt","pod":"a"},
  "annotations":{"description":"secret text"},"generatorURL":"https://prom.example/graph","status":{"state":"active","silencedBy":[],"inhibitedBy":[]}},
 {"labels":{"alertname":"VirtHandlerDown","severity":"warning","operator_health_impact":"warning","kubernetes_operator_part_of":"kubevirt","pod":"b"},
  "status":{"state":"suppressed","silencedBy":["s1"],"inhibitedBy":[]}},
 {"labels":{"alertname":"HAControlPlaneDown","severity":"critical","operator_health_impact":"critical"},
  "status":{"state":"suppressed","silencedBy":["s2"],"inhibitedBy":[]}},
 {"labels":{"alertname":"KubePodCrashLooping","severity":"warning"},"status":{"state":"active","silencedBy":[],"inhibitedBy":[]}},
 {"labels":{"alertname":"CDIDataImportCronOutdated","severity":"info","kubernetes_operator_part_of":"kubevirt"},
  "status":{"state":"suppressed","silencedBy":[],"inhibitedBy":["i1"]}}
]`

type amServer struct {
	*httptest.Server
	mu   sync.Mutex
	reqs []*http.Request
}

func newAlertmanager(status int, body string) *amServer {
	a := &amServer{}
	a.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a.mu.Lock()
		a.reqs = append(a.reqs, r.Clone(context.Background()))
		a.mu.Unlock()
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	return a
}

func fetchAlerts(t *testing.T, am *amServer, req metrics.Request) *metrics.Sample {
	t.Helper()
	web := fakeprom.New(answers(), fakeprom.Options{})
	t.Cleanup(web.Close)
	f := metrics.NewFetcher(metrics.Options{WebURL: web.URL, AlertmanagerURL: am.URL, Timeout: 5 * time.Second, KeepRaw: true})
	req.ClusterMetrics = true
	return f.Fetch(context.Background(), req)
}

func TestASilencedOrInhibitedAlertIsNotCountedAsFiring(t *testing.T) {
	am := newAlertmanager(200, alertmanagerAnswer)
	defer am.Close()
	s := fetchAlerts(t, am, metrics.Request{Token: "user-token", AlertsAllowed: true})
	if !s.AlertsRead() {
		t.Fatalf("alerts not read: %q", s.AlertsProblem())
	}
	got := s.FiringAlerts()
	if len(got) != 1 {
		t.Fatalf("alerts %+v: want only VirtHandlerDown, with one instance left firing", got)
	}
	if a := got[0]; a.Name != "VirtHandlerDown" || a.Count != 1 || a.Suppressed != 1 || a.Severity != "warning" || a.HealthImpact != "warning" {
		t.Errorf("alert %+v", a)
	}
}

func TestAlertmanagerIsAskedWithTheUsersOwnTokenByGetAndNothingElse(t *testing.T) {
	am := newAlertmanager(200, alertmanagerAnswer)
	defer am.Close()
	fetchAlerts(t, am, metrics.Request{Token: "user-token", AlertsAllowed: true})
	if len(am.reqs) != 1 {
		t.Fatalf("%d requests to Alertmanager, want 1", len(am.reqs))
	}
	r := am.reqs[0]
	if r.Method != http.MethodGet || r.URL.Path != "/api/v2/alerts" || r.Header.Get("Authorization") != "Bearer user-token" {
		t.Errorf("request %s %s with %q", r.Method, r.URL.Path, r.Header.Get("Authorization"))
	}
}

func TestTheRecordedAlertsHoldOnlyLabelsAndStateOfTheVirtualizationAlerts(t *testing.T) {
	am := newAlertmanager(200, alertmanagerAnswer)
	defer am.Close()
	s := fetchAlerts(t, am, metrics.Request{Token: "user-token", AlertsAllowed: true})
	raw := string(s.Raw()[metrics.AlertsID])
	for _, leaked := range []string{"secret text", "prom.example", "KubePodCrashLooping", `"pod"`} {
		if strings.Contains(raw, leaked) {
			t.Errorf("the recorded answer holds %q: %s", leaked, raw)
		}
	}
	back := metrics.FromRecorded(map[string]json.RawMessage{metrics.AlertsID: s.Raw()[metrics.AlertsID]}, time.Now())
	if got := back.FiringAlerts(); len(got) != 1 || got[0].Name != "VirtHandlerDown" || got[0].Count != 1 {
		t.Errorf("a recorded answer reads back as %+v", got)
	}
}

func TestWhenAlertmanagerCannotBeReadNoAlertIsShownAsFiringAndTheReasonIsKept(t *testing.T) {
	for _, c := range []struct {
		name    string
		status  int
		body    string
		allowed bool
		reason  string
	}{
		{"refused", 403, "no", true, "refused"},
		{"server error", 500, "boom", true, "HTTP 500"},
		{"not an alert list", 200, `{"status":"error"}`, true, "not understood"},
		{"the user lacks the right", 200, alertmanagerAnswer, false, "right"},
	} {
		t.Run(c.name, func(t *testing.T) {
			am := newAlertmanager(c.status, c.body)
			defer am.Close()
			s := fetchAlerts(t, am, metrics.Request{Token: "user-token", AlertsAllowed: c.allowed})
			if s.AlertsRead() || len(s.FiringAlerts()) != 0 {
				t.Errorf("read %v, alerts %+v", s.AlertsRead(), s.FiringAlerts())
			}
			if !strings.Contains(s.AlertsProblem(), c.reason) {
				t.Errorf("reason %q lacks %q", s.AlertsProblem(), c.reason)
			}
			if !c.allowed && len(am.reqs) != 0 {
				t.Error("Alertmanager was asked by a user who lacks the right")
			}
			if s.State != metrics.Connected {
				t.Errorf("an Alertmanager failure must not change the Prometheus state: %q %s", s.State, s.Reason)
			}
		})
	}
}

func TestWithNoAlertmanagerAddressTheAlertsAreNotReadAndSaySo(t *testing.T) {
	web := fakeprom.New(answers(), fakeprom.Options{})
	defer web.Close()
	s := metrics.NewFetcher(metrics.Options{WebURL: web.URL, Timeout: 5 * time.Second}).
		Fetch(context.Background(), metrics.Request{Token: "t", ClusterMetrics: true, AlertsAllowed: true})
	if s.AlertsRead() || !strings.Contains(s.AlertsProblem(), "--alertmanager-url") {
		t.Errorf("read %v reason %q", s.AlertsRead(), s.AlertsProblem())
	}
}

func TestAnEmptyAlertListIsAReadWithNoAlerts(t *testing.T) {
	am := newAlertmanager(200, `[]`)
	defer am.Close()
	s := fetchAlerts(t, am, metrics.Request{Token: "t", AlertsAllowed: true})
	if !s.AlertsRead() || len(s.FiringAlerts()) != 0 {
		t.Errorf("read %v alerts %+v", s.AlertsRead(), s.FiringAlerts())
	}
}

func TestAnUnreadSampleHasNoAlertsRead(t *testing.T) {
	if (*metrics.Sample)(nil).AlertsRead() || metrics.NewUnreachable("x").AlertsRead() || metrics.NewLoading().AlertsRead() || sample(nil).AlertsRead() {
		t.Error("an unread sample must not count as having read the alerts")
	}
}
