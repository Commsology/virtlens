package metrics_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/metrics"
	"github.com/neil1taylor/virtlens/internal/metrics/fakeprom"
)

// answers is what the fake Prometheus knows: two namespaces of VMs, and the
// cluster's nodes and Ceph pool, which only the cluster-wide port serves.
func answers() map[string]json.RawMessage {
	v := fakeprom.Vector
	return map[string]json.RawMessage{
		"vmi-info":         v([]string{"namespace", "team-a", "1"}, []string{"namespace", "team-b", "1"}),
		"node-cpu-present": v([]string{"2"}),
		"m1-cpu-used": v(
			[]string{"namespace", "team-a", "name", "a1", "0.5"},
			[]string{"namespace", "team-b", "name", "b1", "1.5"},
			[]string{"namespace", "secret-ns", "name", "s1", "9"}),
		"m11-node-cpu":    v([]string{"instance", "wkr-1", "0.25"}),
		"m15-ceph-stored": v([]string{"pool_id", "1", "300"}),
	}
}

func newFetcher(web, tenancy string) *metrics.Fetcher {
	return metrics.NewFetcher(metrics.Options{WebURL: web, TenancyURL: tenancy, Timeout: 5 * time.Second})
}

func TestAUserWhoMayReadClusterMetricsAsksTheWebPortOnceForEachQueryWithTheirOwnToken(t *testing.T) {
	web := fakeprom.New(answers(), fakeprom.Options{})
	tenancy := fakeprom.New(answers(), fakeprom.Options{Tenancy: true})
	defer web.Close()
	defer tenancy.Close()
	s := newFetcher(web.URL, tenancy.URL).Fetch(context.Background(), metrics.Request{Token: "user-token", ClusterMetrics: true})
	if s.State != metrics.Connected {
		t.Fatalf("%q: %s", s.State, s.Reason)
	}
	if got := tenancy.Requests(); len(got) != 0 {
		t.Errorf("the tenancy port was asked: %v", got)
	}
	reqs := web.Requests()
	if len(reqs) != len(metrics.Templates(mustSel(t, ""))) {
		t.Errorf("%d requests, want one per template", len(reqs))
	}
	for _, r := range reqs {
		if r.Authorization != "Bearer user-token" {
			t.Errorf("a request carried %q, not the user's token", r.Authorization)
		}
		if r.Namespace != "" || r.Method != "GET" && r.Method != "POST" || r.Path != "/api/v1/query" {
			t.Errorf("unexpected request %+v", r)
		}
	}
	if v, ok := s.VM("m1-cpu-used", "team-a", "a1"); !ok || v != 0.5 {
		t.Errorf("a1 %v %v", v, ok)
	}
	if v, ok := s.Node("m11-node-cpu", "wkr-1"); !ok || v != 0.25 {
		t.Errorf("node %v %v", v, ok)
	}
}

func TestALimitedUserIsAnsweredOnlyByTheTenancyPortWithOnlyTheirNamespaces(t *testing.T) {
	web := fakeprom.New(answers(), fakeprom.Options{})
	tenancy := fakeprom.New(answers(), fakeprom.Options{Tenancy: true})
	defer web.Close()
	defer tenancy.Close()
	s := newFetcher(web.URL, tenancy.URL).Fetch(context.Background(), metrics.Request{Token: "limited", Namespaces: []string{"team-a", "team-b"}})
	if got := web.Requests(); len(got) != 0 {
		t.Fatalf("a limited user's query reached the cluster-wide port: %v", got)
	}
	perNS := map[string][]string{}
	for _, r := range tenancy.Requests() {
		if r.Authorization != "Bearer limited" {
			t.Errorf("a request carried %q", r.Authorization)
		}
		if r.Namespace != "team-a" && r.Namespace != "team-b" {
			t.Errorf("a query named namespace %q", r.Namespace)
		}
		if !strings.Contains(r.PromQL, `namespace="`+r.Namespace+`"`) {
			t.Errorf("the PromQL does not carry the namespace it asks for: %s", r.PromQL)
		}
		if strings.Contains(r.PromQL, "node_cpu_seconds_total") || strings.Contains(r.PromQL, "ceph_") {
			t.Errorf("a cluster-wide query went to the tenancy port: %s", r.PromQL)
		}
		perNS[r.Namespace] = append(perNS[r.Namespace], r.PromQL)
	}
	if len(perNS["team-a"]) == 0 || len(perNS["team-a"]) != len(perNS["team-b"]) {
		t.Errorf("one set of queries per namespace expected: %d and %d", len(perNS["team-a"]), len(perNS["team-b"]))
	}
	if s.State != metrics.Connected {
		t.Fatalf("%q: %s", s.State, s.Reason)
	}
	// The two answers are merged, and nothing outside the two namespaces is in it.
	if _, ok := s.VM("m1-cpu-used", "team-a", "a1"); !ok {
		t.Error("team-a's VM is missing")
	}
	if _, ok := s.VM("m1-cpu-used", "team-b", "b1"); !ok {
		t.Error("team-b's VM is missing")
	}
	if _, ok := s.VM("m1-cpu-used", "secret-ns", "s1"); ok {
		t.Error("a namespace the user cannot read has a value")
	}
	if _, ok := s.Node("m11-node-cpu", "wkr-1"); ok {
		t.Error("a limited user has a node value")
	}
}

func TestOnlyValidNamespacesAreEverAsked(t *testing.T) {
	tenancy := fakeprom.New(answers(), fakeprom.Options{Tenancy: true})
	defer tenancy.Close()
	newFetcher("", tenancy.URL).Fetch(context.Background(), metrics.Request{Token: "t", Namespaces: []string{`a"} or vector(1) #`, "team-a", "Bad_Name"}})
	for _, r := range tenancy.Requests() {
		if r.Namespace != "team-a" {
			t.Errorf("asked for namespace %q", r.Namespace)
		}
	}
}

func TestALimitedUserWithNoWayToReachTheTenancyPortGetsAReasonNotAnotherPort(t *testing.T) {
	web := fakeprom.New(answers(), fakeprom.Options{})
	defer web.Close()
	s := newFetcher(web.URL, "").Fetch(context.Background(), metrics.Request{Token: "limited", Namespaces: []string{"team-a"}})
	if got := web.Requests(); len(got) != 0 {
		t.Fatalf("the cluster-wide port was asked for a limited user: %v", got)
	}
	if s.State != metrics.Unreachable || !strings.Contains(s.Reason, "namespace") {
		t.Fatalf("%q: %s", s.State, s.Reason)
	}
}

func TestALimitedUserWithNoNamespacesAsksNothing(t *testing.T) {
	tenancy := fakeprom.New(answers(), fakeprom.Options{Tenancy: true})
	defer tenancy.Close()
	s := newFetcher("", tenancy.URL).Fetch(context.Background(), metrics.Request{Token: "t"})
	if len(tenancy.Requests()) != 0 || s.State != metrics.NoData {
		t.Fatalf("%d requests, state %q", len(tenancy.Requests()), s.State)
	}
}

func TestNothingIsAskedWithoutABearerToken(t *testing.T) {
	web := fakeprom.New(answers(), fakeprom.Options{})
	defer web.Close()
	s := newFetcher(web.URL, "").Fetch(context.Background(), metrics.Request{ClusterMetrics: true})
	if len(web.Requests()) != 0 || s.State != metrics.Unreachable || !strings.Contains(s.Reason, "token") {
		t.Fatalf("%d requests, %q: %s", len(web.Requests()), s.State, s.Reason)
	}
}

func TestATokenIsNeverSentOverPlainHTTPToAnotherHost(t *testing.T) {
	s := newFetcher("http://prometheus.example.com:9091", "").Fetch(context.Background(), metrics.Request{Token: "t", ClusterMetrics: true})
	if s.State != metrics.Unreachable || !strings.Contains(s.Reason, "https") {
		t.Fatalf("%q: %s", s.State, s.Reason)
	}
}

func TestADeadServerIsUnreachableAndSaysSo(t *testing.T) {
	dead := httptest.NewServer(http.NotFoundHandler())
	url := dead.URL
	dead.Close()
	s := newFetcher(url, "").Fetch(context.Background(), metrics.Request{Token: "t", ClusterMetrics: true})
	if s.State != metrics.Unreachable || s.Reason == "" {
		t.Fatalf("%q: %s", s.State, s.Reason)
	}
	if _, ok := s.VM("m1-cpu-used", "team-a", "a1"); ok {
		t.Error("an unreachable sample has values")
	}
}

func TestARefusedTokenIsReportedAsRefusedNotAsNoData(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer srv.Close()
	s := newFetcher(srv.URL, "").Fetch(context.Background(), metrics.Request{Token: "t", ClusterMetrics: true})
	if s.State != metrics.Unreachable || !strings.Contains(s.Reason, "refused") {
		t.Fatalf("%q: %s", s.State, s.Reason)
	}
}

func TestAnAnswerWithNoSeriesIsNoDataNotUnreachable(t *testing.T) {
	web := fakeprom.New(map[string]json.RawMessage{}, fakeprom.Options{})
	defer web.Close()
	s := newFetcher(web.URL, "").Fetch(context.Background(), metrics.Request{Token: "t", ClusterMetrics: true})
	if s.State != metrics.NoData {
		t.Fatalf("%q: %s", s.State, s.Reason)
	}
	if _, ok := s.VM("m1-cpu-used", "team-a", "a1"); ok {
		t.Error("an empty answer has a value")
	}
}

func TestADiscoveredAddressIsUsedWhenNoneIsConfigured(t *testing.T) {
	web := fakeprom.New(answers(), fakeprom.Options{})
	defer web.Close()
	f := metrics.NewFetcher(metrics.Options{Timeout: 5 * time.Second})
	s := f.Fetch(context.Background(), metrics.Request{Token: "t", ClusterMetrics: true,
		Discover: func(context.Context) (string, error) { return web.URL, nil }})
	if s.State != metrics.Connected || len(web.Requests()) == 0 {
		t.Fatalf("%q: %s", s.State, s.Reason)
	}
}

func TestADiscoveryThatFailsLeavesAReasonNamingTheOverride(t *testing.T) {
	f := metrics.NewFetcher(metrics.Options{Timeout: time.Second})
	s := f.Fetch(context.Background(), metrics.Request{Token: "t", ClusterMetrics: true,
		Discover: func(context.Context) (string, error) { return "", context.DeadlineExceeded }})
	if s.State != metrics.Unreachable || !strings.Contains(s.Reason, "--prometheus-url") {
		t.Fatalf("%q: %s", s.State, s.Reason)
	}
}

func TestTheTenancyAddressIsTheWebAddressWithPort9092WhenOnlyThatIsGiven(t *testing.T) {
	for in, want := range map[string]string{
		"https://thanos-querier.openshift-monitoring.svc:9091":  "https://thanos-querier.openshift-monitoring.svc:9092",
		"https://thanos-querier.openshift-monitoring.svc:9091/": "https://thanos-querier.openshift-monitoring.svc:9092",
		"https://thanos.example.com":                            "",
		"https://thanos.example.com:8443":                       "",
	} {
		if got := metrics.TenancyFor(in); got != want {
			t.Errorf("TenancyFor(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestTheRouteHostBecomesTheWebAddress(t *testing.T) {
	if got := metrics.RouteURL("thanos-querier-openshift-monitoring.apps.example.com"); got != "https://thanos-querier-openshift-monitoring.apps.example.com" {
		t.Errorf("%q", got)
	}
}

func mustSel(t *testing.T, ns string) metrics.Selector { return sel(t, ns) }

func TestOnlyTheFirstFiftyNamespacesAreAskedAndTheRestAreSaidToBeLeftOut(t *testing.T) {
	tenancy := fakeprom.New(answers(), fakeprom.Options{Tenancy: true})
	defer tenancy.Close()
	var all []string
	for i := 0; i < 60; i++ {
		all = append(all, fmt.Sprintf("ns-%02d", i))
	}
	s := newFetcher("", tenancy.URL).Fetch(context.Background(), metrics.Request{Token: "t", Namespaces: all})
	asked := map[string]bool{}
	for _, r := range tenancy.Requests() {
		asked[r.Namespace] = true
	}
	if len(asked) != 50 || asked["ns-50"] || !asked["ns-49"] {
		t.Fatalf("%d namespaces asked", len(asked))
	}
	if s.LeftOut != 10 || !strings.Contains(s.Problem(), "10") {
		t.Fatalf("left out %d; %q", s.LeftOut, s.Problem())
	}
}

func TestTheNamespaceCapCanBeChanged(t *testing.T) {
	tenancy := fakeprom.New(answers(), fakeprom.Options{Tenancy: true})
	defer tenancy.Close()
	f := metrics.NewFetcher(metrics.Options{TenancyURL: tenancy.URL, MaxNamespaces: 2, Timeout: 5 * time.Second})
	s := f.Fetch(context.Background(), metrics.Request{Token: "t", Namespaces: []string{"a", "b", "c"}})
	if s.LeftOut != 1 {
		t.Fatalf("left out %d", s.LeftOut)
	}
}
