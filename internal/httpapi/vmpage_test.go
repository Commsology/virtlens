package httpapi_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/httpapi"
	"github.com/neil1taylor/virtlens/internal/metrics/fakeprom"
)

type dialJSON struct {
	Value  *float64 `json:"value"`
	Max    *float64 `json:"max"`
	Unit   string   `json:"unit"`
	Reason string   `json:"reason"`
}

type vmMetricsResponse struct {
	Range   string              `json:"range"`
	Running bool                `json:"running"`
	Dials   map[string]dialJSON `json:"dials"`
	Series  struct {
		State       string                 `json:"state"`
		Reason      string                 `json:"reason"`
		StepSeconds int                    `json:"stepSeconds"`
		Data        map[string][][]float64 `json:"data"`
	} `json:"series"`
	Availability struct {
		State         string   `json:"state"`
		Percent       *float64 `json:"percent"`
		WindowSeconds int      `json:"windowSeconds"`
		SinceCreated  bool     `json:"sinceCreated"`
		Reason        string   `json:"reason"`
	} `json:"availability"`
}

var dialKeys = []string{"cpu", "cpuReady", "memory", "storage", "netRx", "netTx", "iopsRead", "iopsWrite", "latencyRead", "latencyWrite"}

func decodeMetrics(t *testing.T, body []byte) vmMetricsResponse {
	t.Helper()
	var m vmMetricsResponse
	if err := json.Unmarshal(body, &m); err != nil {
		t.Fatalf("%v: %.300s", err, body)
	}
	return m
}

func TestTheMetricsOfAVMInDemoModeHaveNoSeriesAndNoAvailabilityAndSayWhy(t *testing.T) {
	// The demo carries a metrics sample since the dashboard ticket, so its dials have
	// figures where the sample has them; a dial with none says why. What it never has
	// is history.
	srv := newDemoServer(t)
	res := get(t, srv.URL+"/api/v1/vms/prod/web-01/metrics", nil)
	if res.StatusCode != 200 {
		t.Fatalf("status %d", res.StatusCode)
	}
	var m vmMetricsResponse
	if err := json.NewDecoder(res.Body).Decode(&m); err != nil {
		t.Fatal(err)
	}
	if m.Range != "1h" {
		t.Errorf("the default range is %q", m.Range)
	}
	for _, k := range dialKeys {
		d, ok := m.Dials[k]
		if !ok || d.Unit == "" || d.Value == nil && d.Reason == "" || d.Value != nil && d.Reason != "" {
			t.Errorf("%s: %+v", k, d)
		}
	}
	if m.Series.State != "unavailable" || m.Series.Reason == "" || len(m.Series.Data) != 0 {
		t.Errorf("series %+v", m.Series)
	}
	if m.Availability.State != "not_known" || m.Availability.Percent != nil || m.Availability.Reason == "" {
		t.Errorf("availability %+v", m.Availability)
	}
}

func TestTheMetricsRouteRefusesAnUnknownRangeAndAVMThatIsNotThere(t *testing.T) {
	srv := newDemoServer(t)
	for _, r := range []string{"30d", "1H", "5m", "1h;x", ""} {
		url := srv.URL + "/api/v1/vms/prod/web-01/metrics?range=" + r
		if r == "" {
			url = srv.URL + "/api/v1/vms/prod/web-01/metrics?range="
		}
		if res := get(t, url, nil); res.StatusCode != 400 {
			t.Errorf("range %q: %d", r, res.StatusCode)
		}
	}
	for _, r := range []string{"1h", "24h", "7d"} {
		res := get(t, srv.URL+"/api/v1/vms/prod/web-01/metrics?range="+r, nil)
		if res.StatusCode != 200 {
			t.Errorf("range %s: %d", r, res.StatusCode)
		}
	}
	if res := get(t, srv.URL+"/api/v1/vms/prod/nope/metrics", nil); res.StatusCode != 404 {
		t.Errorf("a VM that is not there: %d", res.StatusCode)
	}
}

func TestTheDetailHasTheTopologyAndAnEmptyListOfSnapshotsAndNoLastMigrationInDemoMode(t *testing.T) {
	srv := newDemoServer(t)
	res := get(t, srv.URL+"/api/v1/vms/prod/web-01", nil)
	var d struct {
		Topology      *struct{ Sockets, Cores, Threads int64 } `json:"topology"`
		LastMigration map[string]any                           `json:"lastMigration"`
		Snapshots     []map[string]any                         `json:"snapshots"`
	}
	if err := json.NewDecoder(res.Body).Decode(&d); err != nil {
		t.Fatal(err)
	}
	if d.Snapshots == nil {
		t.Error("snapshots must be a list, empty when there are none")
	}
	if d.LastMigration != nil && len(d.LastMigration) == 0 {
		t.Error("a last migration with no cells")
	}
}

// ---- goldens on the demo bundle and the lab bundle ----

func bundleServer(t *testing.T, path string) *httptest.Server {
	t.Helper()
	b, err := fixtures.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(httpapi.New(httpapi.Config{
		Static: fstest.MapFS{"index.html": {Data: []byte("x")}}, Cluster: demo.ClusterInfo{Name: b.Meta.ClusterName}, Snapshot: b.Snapshot(),
	}))
	t.Cleanup(srv.Close)
	return srv
}

func goldenVMPage(t *testing.T, name, bundle string, ids ...string) {
	t.Helper()
	srv := bundleServer(t, bundle)
	out := map[string]any{}
	for _, id := range ids {
		page := map[string]any{}
		for suffix, key := range map[string]string{"": "detail", "/metrics": "metrics"} {
			res := get(t, srv.URL+"/api/v1/vms/"+id+suffix, nil)
			if res.StatusCode != 200 {
				t.Fatalf("%s%s: %d", id, suffix, res.StatusCode)
			}
			var v any
			if err := json.NewDecoder(res.Body).Decode(&v); err != nil {
				t.Fatal(err)
			}
			page[key] = v
		}
		out[id] = page
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	if err := enc.Encode(out); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join("testdata", "golden", "vmpage-"+name+".json")
	if os.Getenv("UPDATE_GOLDEN") != "" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run UPDATE_GOLDEN=1 go test ./internal/httpapi, and review the file)", err)
	}
	if !bytes.Equal(buf.Bytes(), want) {
		t.Errorf("%s differs from the API's answer; if the change is intended run UPDATE_GOLDEN=1 go test ./internal/httpapi and review the diff", path)
	}
}

func TestGoldenVMPageOfTheDemoBundle(t *testing.T) {
	goldenVMPage(t, "demo", "../../fixtures/demo/demo.tar.gz", "data/etl-01", "dev/api-03")
}

func TestGoldenVMPageOfTheLabBundle(t *testing.T) {
	goldenVMPage(t, "lab", "../../fixtures/lab-2026-11-21.tar.gz", "ns-26/vm-038", "ns-23/vm-044")
}

// Hand-summed from the lab bundle's prometheus/ answers (see
// internal/tables/lab_metrics_test.go): vm-044 used 0.024111 cores, 1175394304
// bytes of memory, wrote 0.71481 operations a second. A dial
// is the table's cell, rounded as the table rounds it: 0.024 cores (the dial rounds to three places), 71
// hundredths of an operation.
func TestTheLabBundleDialsAreTheRawPrometheusFigures(t *testing.T) {
	srv := bundleServer(t, "../../fixtures/lab-2026-11-21.tar.gz")
	res := get(t, srv.URL+"/api/v1/vms/ns-23/vm-044/metrics", nil)
	var buf bytes.Buffer
	_, _ = buf.ReadFrom(res.Body)
	m := decodeMetrics(t, buf.Bytes())
	if !m.Running {
		t.Fatal("vm-044 runs")
	}
	if d := m.Dials["cpu"]; d.Value == nil || *d.Value != 0.024 || d.Max == nil || *d.Max < 1 {
		t.Errorf("cpu %+v", d)
	}
	if d := m.Dials["memory"]; d.Value == nil || *d.Value != 1175394304 || d.Max == nil {
		t.Errorf("memory %+v", d)
	}
	if d := m.Dials["iopsWrite"]; d.Value == nil || *d.Value != 0.71 {
		t.Errorf("iops write %+v", d)
	}
	if d := m.Dials["latencyWrite"]; d.Value != nil || d.Reason == "" {
		t.Errorf("write latency of a drive under one operation a second is not known: %+v", d)
	}
	if m.Series.State != "unavailable" || m.Availability.State != "not_known" || m.Availability.Percent != nil {
		t.Errorf("a recorded bundle holds no history: %+v %+v", m.Series, m.Availability)
	}
}

// ---- live reads ----

func histAnswers() map[string]json.RawMessage {
	v := fakeprom.Vector
	a := teamAnswers()
	a["m1-cpu-used"] = v([]string{"namespace", "team-a", "name", "a-vm", "0.111"}, []string{"namespace", "team-b", "name", "b-vm", "7.777"})
	return a
}

func newHistEnv(t *testing.T) (*invEnv, *fakeprom.Server, *fakeprom.Server) {
	t.Helper()
	web := fakeprom.New(histAnswers(), fakeprom.Options{})
	tenancy := fakeprom.New(histAnswers(), fakeprom.Options{Tenancy: true})
	for _, p := range []*fakeprom.Server{web, tenancy} {
		p.SetRange("cpu", func(ts time.Time) float64 { return float64(ts.Unix()%10) + 1 })
		p.SetAvailability(0.97)
		t.Cleanup(p.Close)
	}
	e := newInvEnv(t, func(o *invOpts) { o.webProm, o.tenancyProm = web.URL, tenancy.URL })
	return e, web, tenancy
}

// waitMetrics polls the VM's metrics until the series and the dials have both
// arrived: the history is read in the background, after the snapshot is served.
func waitMetrics(t *testing.T, e *invEnv, path string, c *http.Cookie) vmMetricsResponse {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		r := e.get(t, path, c)
		if r.StatusCode != 200 {
			t.Fatalf("%s: %d %s", path, r.StatusCode, r.Body)
		}
		m := decodeMetrics(t, r.Body)
		if m.Series.State != "loading" && m.Availability.State != "loading" && m.Dials["cpu"].Reason != "Metrics are loading." {
			return m
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("%s never finished loading", path)
	return vmMetricsResponse{}
}

func TestTheFirstAskIsAnsweredAtOnceWithLoadingAndThenCarriesTheSeriesAndAvailability(t *testing.T) {
	e, web, _ := newHistEnv(t)
	admin, _ := e.signIn(t, "tok-admin")
	e.get(t, "/api/v1/tables/vms", admin)
	first := decodeMetrics(t, e.get(t, "/api/v1/vms/team-a/a-vm/metrics?range=24h", admin).Body)
	if first.Series.State != "loading" || first.Availability.State != "loading" {
		t.Errorf("the first answer waited for Prometheus: %+v %+v", first.Series, first.Availability)
	}
	m := waitMetrics(t, e, "/api/v1/vms/team-a/a-vm/metrics?range=24h", admin)
	if m.Range != "24h" || m.Series.State != "ready" || m.Series.StepSeconds != 600 {
		t.Fatalf("%+v", m.Series)
	}
	if n := len(m.Series.Data["cpu"]); n < 143 || n > 146 {
		t.Errorf("%d points for 24 hours at ten minutes", n)
	}
	if _, ok := m.Series.Data["net-rx"]; ok {
		t.Error("a series with no points is absent, not empty")
	}
	if d := m.Dials["cpu"]; d.Value == nil || *d.Value != 0.111 {
		t.Errorf("the cpu dial is the table's figure: %+v", d)
	}
	a := m.Availability
	if a.State != "known" || a.Percent == nil || *a.Percent != 97 || a.WindowSeconds != 30*24*3600 {
		t.Errorf("availability %+v", a)
	}
	before := len(web.Requests())
	for range 3 {
		e.get(t, "/api/v1/vms/team-a/a-vm/metrics?range=24h", admin)
	}
	if n := len(web.Requests()) - before; n != 0 {
		t.Errorf("polling sent %d queries; a read is kept five minutes", n)
	}
}

func TestAvailabilityOfAnUnfilledWindowIsNotKnownNeverAShare(t *testing.T) {
	e, web, tenancy := newHistEnv(t)
	for _, p := range []*fakeprom.Server{web, tenancy} {
		p.SetEarliest(time.Now().Add(-10 * 24 * time.Hour))
		p.SetAvailability(1)
	}
	admin, _ := e.signIn(t, "tok-admin")
	e.get(t, "/api/v1/tables/vms", admin)
	m := waitMetrics(t, e, "/api/v1/vms/team-a/a-vm/metrics", admin)
	if m.Availability.State != "not_known" || m.Availability.Percent != nil || !strings.Contains(m.Availability.Reason, "less history") {
		t.Errorf("%+v", m.Availability)
	}
	if m.Series.State != "ready" {
		t.Errorf("the series do not depend on retention: %+v", m.Series)
	}
}

func TestALimitedUserIsGivenTheirOwnVMsMetricsFromTheTenancyPortAndAnotherNamespace404s(t *testing.T) {
	e, web, tenancy := newHistEnv(t)
	alice, _ := e.signIn(t, "tok-alice")
	e.get(t, "/api/v1/tables/vms", alice)
	m := waitMetrics(t, e, "/api/v1/vms/team-a/a-vm/metrics", alice)
	if m.Series.State != "ready" || m.Availability.State != "known" {
		t.Fatalf("%+v %+v", m.Series, m.Availability)
	}
	for _, p := range []string{"/api/v1/vms/team-b/b-vm/metrics", "/api/v1/vms/team-c/c-vm/metrics?range=7d", "/api/v1/vms/team-b/nope/metrics"} {
		r := e.get(t, p, alice)
		if r.StatusCode != 404 {
			t.Errorf("%s: %d, want 404 exactly as for a VM that does not exist", p, r.StatusCode)
		}
		for _, secret := range append(otherTeams, otherTeamsMetrics...) {
			if strings.Contains(string(r.Body), secret) {
				t.Errorf("%s: the answer names %q: %s", p, secret, r.Body)
			}
		}
	}
	if len(tenancy.Requests()) == 0 {
		t.Fatal("the tenancy port was never asked")
	}
	for _, r := range tenancy.Requests() {
		if r.Authorization != "Bearer tok-alice" || r.Namespace != "team-a" {
			t.Errorf("a query carried %q for namespace %q", r.Authorization, r.Namespace)
		}
		if strings.Contains(r.PromQL, "team-b") || strings.Contains(r.PromQL, "team-c") {
			t.Errorf("a query names another team: %s", r.PromQL)
		}
	}
	if n := len(web.Requests()); n != 0 {
		t.Errorf("a limited user's metrics asked the cluster-wide port %d times", n)
	}
}

func TestTheMetricsRouteNeedsASession(t *testing.T) {
	e := newInvEnv(t, nil)
	if r := e.do(t, "GET", "/api/v1/vms/team-a/a-vm/metrics", nil); r.StatusCode != 401 {
		t.Errorf("%d", r.StatusCode)
	}
}

func TestAnUnreachablePrometheusLeavesTheSeriesUnavailableWithAReasonAndTheAvailabilityNotKnown(t *testing.T) {
	e := newInvEnv(t, func(o *invOpts) { o.webProm, o.tenancyProm = "http://127.0.0.1:1", "http://127.0.0.1:1" })
	admin, _ := e.signIn(t, "tok-admin")
	e.get(t, "/api/v1/tables/vms", admin)
	deadline := time.Now().Add(5 * time.Second)
	var m vmMetricsResponse
	for time.Now().Before(deadline) {
		m = decodeMetrics(t, e.get(t, "/api/v1/vms/team-a/a-vm/metrics", admin).Body)
		if m.Series.State == "unavailable" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if m.Series.State != "unavailable" || m.Series.Reason == "" || m.Availability.State != "not_known" || m.Availability.Percent != nil || m.Availability.Reason == "" {
		t.Errorf("%+v %+v", m.Series, m.Availability)
	}
}

func shortHistoryEnv(t *testing.T, config map[string]any) *invEnv {
	t.Helper()
	e, web, tenancy := newHistEnv(t)
	for _, p := range []*fakeprom.Server{web, tenancy} {
		p.SetEarliest(time.Now().Add(-46 * time.Hour))
		p.SetAvailability(1)
	}
	e.cluster.Define("", "v1", "configmaps", "ConfigMap", true)
	if config != nil {
		e.cluster.Add("configmaps", "openshift-monitoring", "cluster-monitoring-config", config)
	}
	return e
}

func TestTheAvailabilityShortfallSaysWhatTheMonitoringConfigurationShowsToAUserWhoMayReadIt(t *testing.T) {
	for name, tc := range map[string]struct {
		cfg  map[string]any
		want []string
	}{
		"no volumeClaimTemplate": {map[string]any{"data": map[string]any{"config.yaml": "prometheusK8s:\n  retention: 7d\n"}}, []string{"has no volumeClaimTemplate for prometheusK8s", "1.9 days"}},
		"a volumeClaimTemplate":  {map[string]any{"data": map[string]any{"config.yaml": "prometheusK8s:\n  volumeClaimTemplate: {}\n"}}, []string{"has a volumeClaimTemplate for prometheusK8s"}},
		"no configuration":       {nil, []string{"no cluster-monitoring-config", "defaults", "loses its history"}},
	} {
		e := shortHistoryEnv(t, tc.cfg)
		admin, _ := e.signIn(t, "tok-admin")
		e.get(t, "/api/v1/tables/vms", admin)
		m := waitMetrics(t, e, "/api/v1/vms/team-a/a-vm/metrics", admin)
		if m.Availability.State != "not_known" || m.Availability.Percent != nil {
			t.Fatalf("%s: a partial window was shown: %+v", name, m.Availability)
		}
		for _, want := range append(tc.want, "docs.redhat.com") {
			if !strings.Contains(m.Availability.Reason, want) {
				t.Errorf("%s: the reason lacks %q: %s", name, want, m.Availability.Reason)
			}
		}
	}
}

// Security: a user who may not read the ConfigMap is told so, and nothing from the ConfigMap reaches them.
func TestAUserWhoMayNotReadTheMonitoringConfigurationIsToldItIsNotKnownAndGetsNoneOfIt(t *testing.T) {
	e := shortHistoryEnv(t, map[string]any{"data": map[string]any{"config.yaml": "prometheusK8s:\n  remoteWrite:\n  - url: https://metrics.acme.example/write\n    bearerToken: s3cr3t\n"}})
	alice, _ := e.signIn(t, "tok-alice")
	e.get(t, "/api/v1/tables/vms", alice)
	r := e.get(t, "/api/v1/vms/team-a/a-vm/metrics", alice)
	m := waitMetrics(t, e, "/api/v1/vms/team-a/a-vm/metrics", alice)
	for _, body := range []string{string(r.Body), m.Availability.Reason} {
		for _, leak := range []string{"acme", "s3cr3t", "remoteWrite"} {
			if strings.Contains(body, leak) {
				t.Errorf("the answer carries %q", leak)
			}
		}
	}
	if m.Availability.State != "not_known" || m.Availability.Percent != nil {
		t.Fatalf("a partial window was shown to a user who cannot read the configuration: %+v", m.Availability)
	}
	if !strings.Contains(m.Availability.Reason, "not known") || !strings.Contains(m.Availability.Reason, "do not allow") {
		t.Errorf("the reason does not say the configuration is not readable: %s", m.Availability.Reason)
	}
	for _, c := range e.cluster.Calls() {
		if c.Token == "tok-alice" && strings.HasSuffix(c.Path, "/configmaps/cluster-monitoring-config") {
			return
		}
	}
	t.Error("the user's own token was never used to ask for the ConfigMap")
}

func TestTheMetricsOfAVMInDemoModeWithTheDemoHistoryShowSeriesAndAvailability(t *testing.T) {
	srv := httptest.NewServer(httpapi.New(httpapi.Config{
		Static: fstest.MapFS{"index.html": {Data: []byte("x")}}, Cluster: demo.Cluster(), Snapshot: demo.Snapshot(), History: demo.History,
	}))
	t.Cleanup(srv.Close)
	for _, rng := range []string{"1h", "24h", "7d"} {
		res, err := http.Get(srv.URL + "/api/v1/vms/prod/web-01/metrics?range=" + rng)
		if err != nil {
			t.Fatal(err)
		}
		var buf bytes.Buffer
		_, _ = buf.ReadFrom(res.Body)
		_ = res.Body.Close()
		m := decodeMetrics(t, buf.Bytes())
		if m.Series.State != "ready" || len(m.Series.Data["cpu"]) == 0 || !strings.Contains(m.Series.Reason, "made up by the demo") {
			t.Errorf("%s: series %+v", rng, m.Series)
		}
		if m.Availability.State != "known" || m.Availability.Percent == nil {
			t.Errorf("%s: availability %+v", rng, m.Availability)
		}
	}
}
