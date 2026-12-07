package metricsread_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"k8s.io/client-go/rest"

	"github.com/neil1taylor/virtlens/internal/metrics"
	"github.com/neil1taylor/virtlens/internal/metrics/fakeprom"
	"github.com/neil1taylor/virtlens/internal/metricsread"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// kube is a fake API server that answers SelfSubjectAccessReviews and the
// monitoring route, and records what it was asked.
type kube struct {
	*httptest.Server
	mu        sync.Mutex
	allowed   bool
	routeHost string
	// noAlerts denies the right to read Alertmanager only; alertHost is the host of the alertmanager-main route.
	noAlerts        bool
	alertHost       string
	reviews         []map[string]any
	routeCalls      int
	alertRouteCalls int
}

func newKube(t *testing.T, allowed bool, routeHost string) *kube {
	t.Helper()
	k := &kube{allowed: allowed, routeHost: routeHost}
	k.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		k.mu.Lock()
		defer k.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/apis/authorization.k8s.io/v1/selfsubjectaccessreviews":
			var in struct {
				Spec struct {
					ResourceAttributes map[string]any `json:"resourceAttributes"`
				} `json:"spec"`
			}
			_ = json.NewDecoder(r.Body).Decode(&in)
			k.reviews = append(k.reviews, in.Spec.ResourceAttributes)
			allowed := k.allowed && !(k.noAlerts && in.Spec.ResourceAttributes["resource"] == "alertmanagers")
			_ = json.NewEncoder(w).Encode(map[string]any{"kind": "SelfSubjectAccessReview", "apiVersion": "authorization.k8s.io/v1", "status": map[string]any{"allowed": allowed}})
		case r.Method == http.MethodGet && r.URL.Path == "/apis/route.openshift.io/v1/namespaces/openshift-monitoring/routes/alertmanager-main" && k.alertHost != "":
			k.alertRouteCalls++
			_ = json.NewEncoder(w).Encode(map[string]any{"kind": "Route", "apiVersion": "route.openshift.io/v1", "spec": map[string]any{"host": k.alertHost}})
		case r.Method == http.MethodGet && r.URL.Path == "/apis/route.openshift.io/v1/namespaces/openshift-monitoring/routes/thanos-querier":
			k.routeCalls++
			if k.routeHost == "" {
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte(`{"kind":"Status","apiVersion":"v1","status":"Failure","reason":"NotFound","code":404}`))
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"kind": "Route", "apiVersion": "route.openshift.io/v1", "spec": map[string]any{"host": k.routeHost}})
		default:
			w.WriteHeader(http.StatusForbidden)
		}
	}))
	t.Cleanup(k.Close)
	return k
}

func (k *kube) cfg(token string) *rest.Config { return &rest.Config{Host: k.URL, BearerToken: token} }

func answers() map[string]json.RawMessage {
	v := fakeprom.Vector
	return map[string]json.RawMessage{
		"vmi-info":         v([]string{"namespace", "team-a", "1"}),
		"node-cpu-present": v([]string{"1"}),
		"m1-cpu-used":      v([]string{"namespace", "team-a", "name", "a1", "0.5"}, []string{"namespace", "team-b", "name", "b1", "1"}),
	}
}

func snap(fullRead bool, namespaces []string, vmNamespaces ...string) *snapshot.Snapshot {
	var vms []snapshot.Object
	for _, ns := range vmNamespaces {
		vms = append(vms, snapshot.Object{"metadata": map[string]any{"name": "x", "namespace": ns}})
	}
	return &snapshot.Snapshot{Scope: snapshot.Scope{FullRead: fullRead, Namespaces: namespaces}, Objects: map[string][]snapshot.Object{snapshot.ResVMs: vms}}
}

func TestTheClusterMetricsRightIsAskedWithTheUsersOwnTokenAboutThePrometheusAPIResource(t *testing.T) {
	web := fakeprom.New(answers(), fakeprom.Options{})
	defer web.Close()
	k := newKube(t, true, "")
	r := metricsread.New(metrics.NewFetcher(metrics.Options{WebURL: web.URL, Timeout: 5 * time.Second}))
	s := r.Sample(context.Background(), k.cfg("tok"), snap(true, nil, "team-a"))
	if s.State != metrics.Connected {
		t.Fatalf("%q: %s", s.State, s.Reason)
	}
	if len(k.reviews) != 2 {
		t.Fatalf("%d reviews, want the metrics right and the Alertmanager right", len(k.reviews))
	}
	ra := k.reviews[0]
	if ra["verb"] != "get" || ra["group"] != "monitoring.coreos.com" || ra["resource"] != "prometheuses" || ra["subresource"] != "api" || ra["namespace"] != "openshift-monitoring" || ra["name"] != "k8s" {
		t.Errorf("review %v", ra)
	}
	for _, q := range web.Requests() {
		if q.Authorization != "Bearer tok" {
			t.Errorf("a query carried %q", q.Authorization)
		}
	}
}

func TestAUserWithoutTheRightIsAskedForOnlyTheirNamespacesOnTheTenancyPort(t *testing.T) {
	web := fakeprom.New(answers(), fakeprom.Options{})
	tenancy := fakeprom.New(answers(), fakeprom.Options{Tenancy: true})
	defer web.Close()
	defer tenancy.Close()
	k := newKube(t, false, "")
	r := metricsread.New(metrics.NewFetcher(metrics.Options{WebURL: web.URL, TenancyURL: tenancy.URL, Timeout: 5 * time.Second}))
	s := r.Sample(context.Background(), k.cfg("limited"), snap(false, []string{"team-a"}, "team-a"))
	if len(web.Requests()) != 0 {
		t.Fatalf("the web port was asked: %v", web.Requests())
	}
	var asked []string
	for _, q := range tenancy.Requests() {
		asked = append(asked, q.Namespace)
	}
	if len(asked) == 0 || slices.Compact(slices.Clone(asked))[0] != "team-a" || len(slices.Compact(slices.Sorted(slices.Values(asked)))) != 1 {
		t.Fatalf("namespaces asked: %v", asked)
	}
	if _, ok := s.VM("m1-cpu-used", "team-b", "b1"); ok {
		t.Error("team-b's VM reached a team-a user")
	}
}

func TestAFullReadUserWithoutTheRightIsAskedForTheNamespacesTheirSnapshotHolds(t *testing.T) {
	tenancy := fakeprom.New(answers(), fakeprom.Options{Tenancy: true})
	defer tenancy.Close()
	k := newKube(t, false, "")
	r := metricsread.New(metrics.NewFetcher(metrics.Options{TenancyURL: tenancy.URL, WebURL: "https://web.invalid:9091", Timeout: 5 * time.Second}))
	r.Sample(context.Background(), k.cfg("full"), snap(true, nil, "team-b", "team-a", "team-a"))
	got := map[string]bool{}
	for _, q := range tenancy.Requests() {
		got[q.Namespace] = true
	}
	if len(got) != 2 || !got["team-a"] || !got["team-b"] {
		t.Fatalf("namespaces asked: %v", got)
	}
}

func TestWhenTheRightCannotBeCheckedTheUserIsTreatedAsLimited(t *testing.T) {
	web := fakeprom.New(answers(), fakeprom.Options{})
	tenancy := fakeprom.New(answers(), fakeprom.Options{Tenancy: true})
	defer web.Close()
	defer tenancy.Close()
	broken := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusInternalServerError) }))
	defer broken.Close()
	r := metricsread.New(metrics.NewFetcher(metrics.Options{WebURL: web.URL, TenancyURL: tenancy.URL, Timeout: 5 * time.Second}))
	r.Sample(context.Background(), &rest.Config{Host: broken.URL, BearerToken: "t"}, snap(true, nil, "team-a"))
	if len(web.Requests()) != 0 {
		t.Fatalf("a failed check sent the user to the cluster-wide port: %v", web.Requests())
	}
}

func TestOutOfClusterTheMonitoringRouteIsFoundWithTheUsersToken(t *testing.T) {
	web := fakeprom.New(answers(), fakeprom.Options{TLS: true})
	defer web.Close()
	host := strings.TrimPrefix(web.URL, "https://")
	k := newKube(t, true, host)
	r := metricsread.New(metrics.NewFetcher(metrics.Options{Timeout: 5 * time.Second, HTTPClient: web.Client()}))
	s := r.Sample(context.Background(), k.cfg("tok"), snap(true, nil, "team-a"))
	if s.State != metrics.Connected || k.routeCalls == 0 {
		t.Fatalf("%q: %s (route calls %d)", s.State, s.Reason, k.routeCalls)
	}
}

func TestAMissingRouteIsUnreachableAndNamesTheOverride(t *testing.T) {
	k := newKube(t, true, "")
	r := metricsread.New(metrics.NewFetcher(metrics.Options{Timeout: 5 * time.Second}))
	s := r.Sample(context.Background(), k.cfg("tok"), snap(true, nil, "team-a"))
	if s.State != metrics.Unreachable || !strings.Contains(s.Reason, "--prometheus-url") {
		t.Fatalf("%q: %s", s.State, s.Reason)
	}
}

func TestACertificateUserHasNoTokenToSend(t *testing.T) {
	k := newKube(t, true, "")
	r := metricsread.New(metrics.NewFetcher(metrics.Options{WebURL: "https://w.invalid:9091", Timeout: time.Second}))
	s := r.Sample(context.Background(), &rest.Config{Host: k.URL}, snap(true, nil, "team-a"))
	if s.State != metrics.Unreachable || !strings.Contains(s.Reason, "token") {
		t.Fatalf("%q: %s", s.State, s.Reason)
	}
}

const oneAlert = `[{"labels":{"alertname":"VirtHandlerDown","severity":"warning","operator_health_impact":"warning"},"status":{"state":"active"}}]`

func alertmanager(t *testing.T) (*httptest.Server, *[]string) {
	t.Helper()
	var mu sync.Mutex
	var tokens []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		tokens = append(tokens, r.Method+" "+r.URL.Path+" "+r.Header.Get("Authorization"))
		mu.Unlock()
		_, _ = w.Write([]byte(oneAlert))
	}))
	t.Cleanup(srv.Close)
	return srv, &tokens
}

func TestAlertmanagerIsAskedWithTheUsersOwnTokenOnlyAfterTheClusterSaysTheyMayReadIt(t *testing.T) {
	web := fakeprom.New(answers(), fakeprom.Options{})
	defer web.Close()
	am, asked := alertmanager(t)
	k := newKube(t, true, "")
	r := metricsread.New(metrics.NewFetcher(metrics.Options{WebURL: web.URL, AlertmanagerURL: am.URL, Timeout: 5 * time.Second}))
	s := r.Sample(context.Background(), k.cfg("tok"), snap(true, nil, "team-a"))
	if !s.AlertsRead() || len(s.FiringAlerts()) != 1 {
		t.Fatalf("alerts read %v: %q", s.AlertsRead(), s.AlertsProblem())
	}
	if len(*asked) != 1 || (*asked)[0] != "GET /api/v2/alerts Bearer tok" {
		t.Errorf("Alertmanager was asked %v", *asked)
	}
	var ra map[string]any
	for _, rv := range k.reviews {
		if rv["resource"] == "alertmanagers" {
			ra = rv
		}
	}
	if ra == nil || ra["verb"] != "get" || ra["group"] != "monitoring.coreos.com" || ra["subresource"] != "api" || ra["namespace"] != "openshift-monitoring" || ra["name"] != "main" {
		t.Errorf("the Alertmanager right was asked as %v", ra)
	}
}

func TestAUserWhoMayReadMetricsButNotAlertmanagerGetsNoAlertAndTheReason(t *testing.T) {
	web := fakeprom.New(answers(), fakeprom.Options{})
	defer web.Close()
	am, asked := alertmanager(t)
	k := newKube(t, true, "")
	k.noAlerts = true
	r := metricsread.New(metrics.NewFetcher(metrics.Options{WebURL: web.URL, AlertmanagerURL: am.URL, Timeout: 5 * time.Second}))
	s := r.Sample(context.Background(), k.cfg("tok"), snap(true, nil, "team-a"))
	if s.State != metrics.Connected {
		t.Fatalf("metrics %q: %s", s.State, s.Reason)
	}
	if s.AlertsRead() || len(s.FiringAlerts()) != 0 || !strings.Contains(s.AlertsProblem(), "may not read Alertmanager") {
		t.Errorf("read %v reason %q", s.AlertsRead(), s.AlertsProblem())
	}
	if len(*asked) != 0 {
		t.Errorf("Alertmanager was asked by a user who may not read it: %v", *asked)
	}
}

func TestWhenTheAlertmanagerRightCannotBeCheckedTheUserIsNotShownAlerts(t *testing.T) {
	web := fakeprom.New(answers(), fakeprom.Options{})
	defer web.Close()
	am, asked := alertmanager(t)
	// Allows the metrics review and fails the Alertmanager one.
	flaky := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Spec struct {
				ResourceAttributes map[string]any `json:"resourceAttributes"`
			} `json:"spec"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		if in.Spec.ResourceAttributes["resource"] == "alertmanagers" {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"kind":"SelfSubjectAccessReview","apiVersion":"authorization.k8s.io/v1","status":{"allowed":true}}`))
	}))
	defer flaky.Close()
	r := metricsread.New(metrics.NewFetcher(metrics.Options{WebURL: web.URL, AlertmanagerURL: am.URL, Timeout: 5 * time.Second}))
	s := r.Sample(context.Background(), &rest.Config{Host: flaky.URL, BearerToken: "t"}, snap(true, nil, "team-a"))
	if s.AlertsRead() || len(*asked) != 0 {
		t.Errorf("read %v, Alertmanager asked %v", s.AlertsRead(), *asked)
	}
}

func TestOutOfClusterTheAlertmanagerRouteIsFoundWithTheUsersToken(t *testing.T) {
	web := fakeprom.New(answers(), fakeprom.Options{})
	defer web.Close()
	am := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(oneAlert)) }))
	defer am.Close()
	k := newKube(t, true, "")
	k.alertHost = strings.TrimPrefix(am.URL, "https://")
	r := metricsread.New(metrics.NewFetcher(metrics.Options{WebURL: web.URL, Timeout: 5 * time.Second, HTTPClient: am.Client()}))
	s := r.Sample(context.Background(), k.cfg("tok"), snap(true, nil, "team-a"))
	if !s.AlertsRead() || k.alertRouteCalls == 0 {
		t.Fatalf("read %v (%s), route calls %d", s.AlertsRead(), s.AlertsProblem(), k.alertRouteCalls)
	}
}

func TestAMissingAlertmanagerRouteNamesTheOverride(t *testing.T) {
	web := fakeprom.New(answers(), fakeprom.Options{})
	defer web.Close()
	k := newKube(t, true, "")
	r := metricsread.New(metrics.NewFetcher(metrics.Options{WebURL: web.URL, Timeout: 5 * time.Second}))
	s := r.Sample(context.Background(), k.cfg("tok"), snap(true, nil, "team-a"))
	if s.AlertsRead() || !strings.Contains(s.AlertsProblem(), "--alertmanager-url") {
		t.Errorf("read %v reason %q", s.AlertsRead(), s.AlertsProblem())
	}
}

func TestALimitedUserIsNeverAskedForAlertmanager(t *testing.T) {
	tenancy := fakeprom.New(answers(), fakeprom.Options{Tenancy: true})
	defer tenancy.Close()
	am, asked := alertmanager(t)
	k := newKube(t, false, "")
	r := metricsread.New(metrics.NewFetcher(metrics.Options{WebURL: "https://web.invalid:9091", TenancyURL: tenancy.URL, AlertmanagerURL: am.URL, Timeout: 5 * time.Second}))
	s := r.Sample(context.Background(), k.cfg("limited"), snap(false, []string{"team-a"}, "team-a"))
	if s.AlertsRead() || len(*asked) != 0 {
		t.Errorf("read %v, asked %v", s.AlertsRead(), *asked)
	}
}
