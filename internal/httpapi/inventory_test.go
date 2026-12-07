package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/pem"
	"github.com/neil1taylor/virtlens/internal/auditlog"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/neil1taylor/virtlens/internal/access"
	"github.com/neil1taylor/virtlens/internal/collector"
	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/httpapi"
	"github.com/neil1taylor/virtlens/internal/metrics"
	"github.com/neil1taylor/virtlens/internal/metricsread"
	"github.com/neil1taylor/virtlens/internal/session"
	"github.com/neil1taylor/virtlens/internal/snapcache"
	"github.com/neil1taylor/virtlens/internal/testcluster"
	"github.com/neil1taylor/virtlens/internal/updatecheck"
)

// invEnv is a VirtLens server in sign-in mode with a real collector and cache,
// reading a fake cluster with three teams' VMs in it.
type invEnv struct {
	srv     *httptest.Server
	handler http.Handler
	routes  []string
	cluster *testcluster.Cluster
	store   *session.Store
	clock   *testClock
	cache   *snapcache.Cache
	logs    *bytes.Buffer
}

type invOpts struct {
	delay          time.Duration
	refreshesPerMn int
	interval       time.Duration
	noKubeVirt     bool
	searchesPerMn  int
	// exportSlots, when set, is how many exports the server builds at once; a test that sends
	// exports one after another sets it above one so the answer never depends on how soon a
	// finished export frees its slot.
	exportSlots int
	// webProm and tenancyProm, when set, are the Prometheus ports the server reads metrics from.
	webProm, tenancyProm string
	// metricsTimeout, when set, is the deadline of one metrics read.
	metricsTimeout time.Duration
	// loki, when set, is the LokiStack gateway the server reads the audit log from.
	loki string
	// snapshotBytes, when set, is the snapshot memory limit configured on the server.
	snapshotBytes int64
	// update, when set, is the update check the server reports in its status.
	update *updatecheck.Checker
}

func newInvEnv(t *testing.T, tune func(*invOpts)) *invEnv {
	t.Helper()
	o := invOpts{interval: time.Hour}
	if tune != nil {
		tune(&o)
	}
	e := &invEnv{clock: &testClock{now: time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC)}, logs: &bytes.Buffer{}}
	e.cluster = testcluster.New(t)
	if o.noKubeVirt {
		e.cluster.WithoutKubeVirt()
	}
	e.cluster.AddUser("tok-admin", testcluster.User{Name: "kube:admin", Groups: []string{"system:cluster-admins"}, All: true, ClusterMetrics: true})
	e.cluster.AddUser("tok-admin2", testcluster.User{Name: "second-admin", All: true})
	e.cluster.AddUser("tok-alice", testcluster.User{Name: "alice", Namespaces: []string{"team-a"}, ListNamespaces: true})
	e.cluster.AddUser("tok-refused", testcluster.User{Name: "rita", Namespaces: []string{"team-a"}, ListNamespaces: true, Forbidden: []string{"virtualmachineinstances"}})
	e.cluster.AddVM("team-a", "a-vm", "node-a")
	e.cluster.AddVM("team-b", "b-vm", "node-b")
	e.cluster.AddVM("team-c", "c-vm", "node-c")
	e.cluster.SetDelay(o.delay)
	e.store = session.NewStore(e.clock.Now)
	log := slog.New(slog.NewTextHandler(e.logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	reader := collector.New(collector.Options{Now: e.clock.Now})
	copts := snapcache.Options{
		Reader:        reader,
		Check:         reader.CanReadEverything,
		CheckOptional: reader.CanReadOptional,
		Interval:      o.interval, Timeout: 10 * time.Second, Logger: log, Now: e.clock.Now,
	}
	if o.webProm != "" {
		copts.Metrics = metricsread.New(metrics.NewFetcher(metrics.Options{WebURL: o.webProm, TenancyURL: o.tenancyProm, Timeout: 5 * time.Second}))
	}
	copts.MetricsTimeout = o.metricsTimeout
	e.cache = snapcache.New(copts)
	t.Cleanup(e.cache.Close)
	var audit *auditlog.Reader
	if o.loki != "" {
		audit = auditlog.NewReader(auditlog.Options{URL: o.loki, Now: e.clock.Now})
	}
	e.handler, e.routes = httpapi.NewWithRoutes(httpapi.Config{
		Audit: audit, Update: o.update,
		Static: fstest.MapFS{"index.html": {Data: []byte("<!doctype html>")}}, Cluster: demo.Cluster(), Cache: e.cache, SearchesPerMinute: o.searchesPerMn, ExportConcurrency: o.exportSlots,
		Auth: &httpapi.Auth{Sessions: e.store, Now: e.clock.Now, Logger: log, RefreshesPerMinute: o.refreshesPerMn, MaxSnapshotBytes: o.snapshotBytes},
	})
	e.srv = httptest.NewServer(e.handler)
	t.Cleanup(e.srv.Close)
	return e
}

func (e *invEnv) do(t *testing.T, method, path string, body any, opts ...reqOpt) resp {
	t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, e.srv.URL+path, rd)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for _, o := range opts {
		o(req)
	}
	c := &http.Client{Transport: &http.Transport{DisableCompression: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	b, _ := io.ReadAll(res.Body)
	return resp{res, b}
}

// signIn logs in with a token and returns the session cookie and CSRF token.
func (e *invEnv) signIn(t *testing.T, token string) (*http.Cookie, string) {
	t.Helper()
	form := e.do(t, "GET", "/api/v1/login", nil)
	csrf := form.json(t)["csrfToken"].(string)
	ca := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: e.cluster.Certificate().Raw}))
	r := e.do(t, "POST", "/api/v1/login", map[string]string{"apiUrl": e.cluster.URL, "token": token, "caCertificate": ca},
		withCSRF(csrf), withCookies(form.cookie("virtlens_login")))
	if r.StatusCode != 200 {
		t.Fatalf("login %s: %d %s", token, r.StatusCode, r.Body)
	}
	return r.cookie("virtlens_session"), r.json(t)["csrfToken"].(string)
}

func (e *invEnv) get(t *testing.T, path string, c *http.Cookie) resp {
	t.Helper()
	return e.do(t, "GET", path, nil, withCookies(c))
}

func rowNames(t *testing.T, r resp) []string {
	t.Helper()
	var out struct {
		Rows []struct{ ID string } `json:"rows"`
	}
	if err := json.Unmarshal(r.Body, &out); err != nil {
		t.Fatalf("not JSON: %.200s", r.Body)
	}
	var ids []string
	for _, row := range out.Rows {
		ids = append(ids, row.ID)
	}
	sort.Strings(ids)
	return ids
}

// ---- security: a limited user never receives another namespace's rows ----

// The endpoints a signed-in user can reach, as the router registers them. Every
// one is exercised by the security test below. Adding a route without adding it
// here fails TestEveryRouteIsListedInTheSecurityTest.
var securityEndpoints = []string{
	"GET /healthz",
	"GET /readyz",
	"GET /api/v1/login",
	"POST /api/v1/login",
	"POST /api/v1/login/contexts",
	"POST /api/v1/logout",
	"GET /api/v1/session",
	"GET /api/v1/status",
	"POST /api/v1/refresh",
	"GET /api/v1/tables",
	"GET /api/v1/tables/{id}",
	"GET /api/v1/views/check",
	"GET /api/v1/dashboard",
	"GET /api/v1/reports",
	"GET /api/v1/reports/{id}",
	"GET /api/v1/search",
	"GET /api/v1/export.xlsx",
	"GET /api/v1/export",
	"GET /api/v1/vms/{ns}/{name}",
	"GET /api/v1/vms/{ns}/{name}/metrics",
	"GET /api/v1/vms/{ns}/{name}/guest",
	"GET /api/v1/vms/{ns}/{name}/activity",
	"GET /api/v1/vms/{ns}/{name}/findings",
	"GET /api/v1/vms/{ns}/{name}/diagnostics",
	"GET /api/v1/nodes/{name}/findings",
	"GET /api/v1/nodes/{name}/diagnostics",
	"GET /api/v1/storageclasses/{name}/findings",
	"GET /api/v1/topology/{view}",
	"GET /api/v1/health",
	"GET /api/v1/help",
	"GET /api/v1/migration-check",
	"POST /api/v1/migration-check",
	"POST /api/v1/migration-check/clear",
	"GET /api/v1/workbook-diff",
	"POST /api/v1/workbook-diff",
	"/mcp",
	"/api/",
	"/",
}

func TestEveryRouteIsListedInTheSecurityTest(t *testing.T) {
	e := newInvEnv(t, nil)
	got := slices.Clone(e.routes)
	want := slices.Clone(securityEndpoints)
	sort.Strings(got)
	sort.Strings(want)
	if !slices.Equal(got, want) {
		t.Fatalf("the router's endpoints and the security test's list differ.\nrouter:   %v\nlisted:   %v\n"+
			"Add the new endpoint to securityEndpoints and to TestALimitedUserNeverReceivesARowFromAnotherNamespaceFromAnyEndpoint.", got, want)
	}
}

var otherTeams = []string{"team-b", "team-c", "b-vm", "c-vm", "node-b", "node-c"}

func TestALimitedUserNeverReceivesARowFromAnotherNamespaceFromAnyEndpoint(t *testing.T) {
	for _, order := range []string{"admin loads the shared snapshot first", "alice goes first"} {
		t.Run(order, func(t *testing.T) {
			e := newInvEnv(t, nil)
			var admin *http.Cookie
			if strings.HasPrefix(order, "admin") {
				admin, _ = e.signIn(t, "tok-admin")
				if got := rowNames(t, e.get(t, "/api/v1/tables/vms", admin)); len(got) != 3 {
					t.Fatalf("the full-read user sees %v", got)
				}
			}
			alice, csrf := e.signIn(t, "tok-alice")
			requests := map[string][]string{
				"GET /api/v1/session": {"/api/v1/session"},
				"GET /api/v1/status":  {"/api/v1/status"},
				"GET /api/v1/tables":  {"/api/v1/tables"},
				"GET /api/v1/tables/{id}": {
					"/api/v1/tables/vms",
					"/api/v1/tables/vms?pageSize=500",
					"/api/v1/tables/vms?filter=namespace:eq:team-b",
					"/api/v1/tables/vms?filter=namespace:in:team-b,team-c",
					"/api/v1/tables/vms?filter=node:eq:node-c",
					"/api/v1/tables/vms?q=b-vm",
					"/api/v1/tables/vms?q=team-c",
					"/api/v1/tables/vms?q=ns:team-b",
					"/api/v1/tables/vms?q=-ns:team-a",
					"/api/v1/tables/vms?q=name:b-vm+node:node-b",
					"/api/v1/tables/vms.csv?q=ns:team-c",
					"/api/v1/tables/vms?sort=namespace:desc",
					"/api/v1/tables/vms.csv",
					"/api/v1/tables/vms.csv?filter=namespace:eq:team-b",
					"/api/v1/tables/vms.csv?q=c-vm&columns=name,namespace,node",
				},
				"GET /api/v1/views/check":                 {"/api/v1/views/check?table=vms&filter=namespace:eq:team-b&q=ns:team-c"},
				"GET /api/v1/vms/{ns}/{name}/guest":       {"/api/v1/vms/team-a/a-vm/guest", "/api/v1/tables/partitions", "/api/v1/tables/partitions.csv"},
				"GET /api/v1/dashboard":                   {"/api/v1/dashboard"},
				"GET /api/v1/vms/{ns}/{name}/activity":    {"/api/v1/vms/team-a/a-vm/activity"},
				"GET /api/v1/vms/{ns}/{name}/findings":    {"/api/v1/vms/team-a/a-vm/findings"},
				"GET /api/v1/vms/{ns}/{name}/diagnostics": {"/api/v1/vms/team-a/a-vm/diagnostics"},
				"GET /api/v1/topology/{view}": {
					"/api/v1/topology/overview", "/api/v1/topology/node", "/api/v1/topology/storage",
					"/api/v1/topology/namespace", "/api/v1/topology/network", "/api/v1/topology/vm?focus=team-a/a-vm",
				},
				"GET /api/v1/reports": {"/api/v1/reports"},
				"GET /api/v1/reports/{id}": {
					"/api/v1/reports/rightsize", "/api/v1/reports/licence", "/api/v1/reports/showback",
					"/api/v1/tables/rightsize", "/api/v1/tables/licence", "/api/v1/tables/showback", "/api/v1/tables/showback.csv",
					"/api/v1/reports/capacity", "/api/v1/reports/drain", "/api/v1/tables/capacity", "/api/v1/tables/capacity.csv",
					"/api/v1/tables/drain", "/api/v1/tables/drain.csv", "/api/v1/tables/drainVMs", "/api/v1/tables/drainVMs.csv",
					"/api/v1/reports/backups", "/api/v1/tables/backups", "/api/v1/tables/backups.csv",
					"/api/v1/reports/access", "/api/v1/tables/access", "/api/v1/tables/access.csv",
					"/api/v1/reports/netPolicies", "/api/v1/tables/netPolicies", "/api/v1/tables/netPolicies.csv",
				},
				"GET /api/v1/search":          {"/api/v1/search?q=b-vm", "/api/v1/search?q=team-c", "/api/v1/search?q=node-c", "/api/v1/search?q=-vm"},
				"GET /api/v1/export.xlsx":     {"/api/v1/export.xlsx", "/api/v1/export.xlsx?layout=native"},
				"GET /api/v1/health":          {"/api/v1/health", "/api/v1/health?ns=team-b", "/api/v1/health?kind=vm&severity=info"},
				"GET /api/v1/migration-check": {"/api/v1/migration-check"},
				"GET /healthz":                {"/healthz"},
				"GET /readyz":                 {"/readyz"},
			}
			var bodies []string // response bodies only: a request's own address may name another team
			for pattern, paths := range requests {
				for _, p := range paths {
					r := e.get(t, p, alice)
					if r.StatusCode != 200 {
						t.Errorf("%s (%s): %d %s", p, pattern, r.StatusCode, r.Body)
					}
					if strings.HasPrefix(pattern, "GET /api/v1/export.xlsx") {
						bodies = append(bodies, workbookText(t, r.Body)) // a workbook is zipped: read its cells
					} else if strings.HasSuffix(pattern, "/diagnostics") {
						bodies = append(bodies, untar(t, r.Body).all()) // a bundle is a gzipped tar: read its files
					} else {
						bodies = append(bodies, string(r.Body))
					}
				}
			}
			// A hub or VM of another team is the same plain 404 as one that does not exist, so it cannot be told apart.
			for _, c := range []struct{ foreign, missing string }{
				{"/api/v1/topology/vm?focus=team-b/b-vm", "/api/v1/topology/vm?focus=team-a/no-such-vm"},
				{"/api/v1/topology/namespace?focus=team-b", "/api/v1/topology/namespace?focus=no-such-namespace"},
				{"/api/v1/nodes/node-b/findings", "/api/v1/nodes/no-such-node/findings"},
			} {
				f, m := e.get(t, c.foreign, alice), e.get(t, c.missing, alice)
				if f.StatusCode != 404 || m.StatusCode != 404 || withoutRequestID(f.Body) != withoutRequestID(m.Body) {
					t.Errorf("%s: %d %s, but a missing one is %d %s", c.foreign, f.StatusCode, f.Body, m.StatusCode, m.Body)
				}
			}
			refresh := e.do(t, "POST", "/api/v1/refresh", nil, withCookies(alice), withCSRF(csrf))
			if refresh.StatusCode != 200 {
				t.Fatalf("refresh: %d %s", refresh.StatusCode, refresh.Body)
			}
			bodies = append(bodies, string(refresh.Body))
			// The migration check: an upload matched against the cluster, then read back and cleared.
			// The file names only VMs alice may see and one that exists nowhere, so any other
			// team's name in an answer came from the cluster.
			up := upload(t, e.srv.URL, rvtoolsFile(t, "a-vm", "elsewhere"), withCookies(alice), withCSRF(csrf))
			if up.StatusCode != 200 {
				t.Fatalf("migration-check upload: %d %s", up.StatusCode, up.Body)
			}
			bodies = append(bodies, string(up.Body), string(e.get(t, "/api/v1/migration-check", alice).Body))
			if cl := e.do(t, "POST", "/api/v1/migration-check/clear", nil, withCookies(alice), withCSRF(csrf)); cl.StatusCode != 204 {
				t.Fatalf("migration-check clear: %d %s", cl.StatusCode, cl.Body)
			}
			// The routes that carry no inventory are still checked: nothing about
			// another team can appear in an error or a fallback page either.
			for _, p := range []string{"/api/nope", "/vms", "/api/v1/tables/other"} {
				bodies = append(bodies, string(e.get(t, p, alice).Body))
			}
			for _, b := range bodies {
				for _, secret := range otherTeams {
					if strings.Contains(b, secret) {
						t.Errorf("another team's data (%q) reached a limited user: %.300s", secret, b)
					}
				}
			}
			own := rowNames(t, e.get(t, "/api/v1/tables/vms", alice))
			if len(own) != 1 || own[0] != "team-a/a-vm" {
				t.Fatalf("alice sees %v, want only team-a/a-vm", own)
			}
			for _, call := range e.cluster.Calls() {
				if call.Token == "tok-alice" && strings.HasSuffix(call.Path, "/virtualmachines") && !strings.Contains(call.Path, "/namespaces/team-a/") {
					t.Errorf("alice's read was not limited to her namespace: %s", call.Path)
				}
			}
			if v := e.cluster.Violations(); len(v) != 0 {
				t.Fatalf("writes: %v", v)
			}
		})
	}
}

func TestEveryEndpointNeedsASessionOrIsPublicOnPurpose(t *testing.T) {
	e := newInvEnv(t, nil)
	for _, p := range []string{"/api/v1/session", "/api/v1/status", "/api/v1/tables", "/api/v1/tables/vms", "/api/v1/tables/vms.csv", "/api/v1/export.xlsx", "/api/v1/health"} {
		if r := e.do(t, "GET", p, nil); r.StatusCode != 401 {
			t.Errorf("%s without a session: %d", p, r.StatusCode)
		}
	}
	if r := e.do(t, "POST", "/api/v1/refresh", nil); r.StatusCode != 401 {
		t.Errorf("refresh without a session: %d", r.StatusCode)
	}
}

// ---- sharing ----

func TestTwoFullReadSessionsShareOneSetOfListCallsPerRefreshAndLimitedUsersDoNotJoin(t *testing.T) {
	e := newInvEnv(t, func(o *invOpts) { o.delay = 80 * time.Millisecond })
	c1, csrf1 := e.signIn(t, "tok-admin")
	c2, csrf2 := e.signIn(t, "tok-admin2")
	for _, c := range []*http.Cookie{c1, c2} {
		if got := rowNames(t, e.get(t, "/api/v1/tables/vms", c)); len(got) != 3 {
			t.Fatalf("rows %v", got)
		}
	}
	if e.cluster.Lists("virtualmachines") != 1 || e.cluster.Lists("virtualmachineinstances") != 1 {
		t.Fatalf("two full-read sessions made %d and %d list calls, want 1 and 1", e.cluster.Lists("virtualmachines"), e.cluster.Lists("virtualmachineinstances"))
	}
	var wg sync.WaitGroup
	for _, s := range []struct {
		c *http.Cookie
		x string
	}{{c1, csrf1}, {c2, csrf2}} {
		wg.Go(func() {
			if r := e.do(t, "POST", "/api/v1/refresh", nil, withCookies(s.c), withCSRF(s.x)); r.StatusCode != 200 {
				t.Errorf("refresh: %d %s", r.StatusCode, r.Body)
			}
		})
	}
	wg.Wait()
	if e.cluster.Lists("virtualmachines") != 2 {
		t.Fatalf("after both pressed Refresh: %d VM list calls, want 2 (one first load, one refresh)", e.cluster.Lists("virtualmachines"))
	}
	if st := e.get(t, "/api/v1/status", c1).json(t); st["shared"] != true {
		t.Fatalf("status %v", st)
	}
}

// ---- refresh ----

func TestRefreshNeedsTheSessionsCSRFTokenLikeLogout(t *testing.T) {
	e := newInvEnv(t, nil)
	cookie, csrf := e.signIn(t, "tok-admin")
	for name, opts := range map[string][]reqOpt{
		"no token":    {withCookies(cookie)},
		"wrong token": {withCookies(cookie), withCSRF("nope")},
	} {
		if r := e.do(t, "POST", "/api/v1/refresh", nil, opts...); r.StatusCode != 403 {
			t.Errorf("%s: %d", name, r.StatusCode)
		}
	}
	if e.cluster.Lists("virtualmachines") != 0 {
		t.Fatal("a refresh without the CSRF token read the cluster")
	}
	if r := e.do(t, "POST", "/api/v1/refresh", nil, withCookies(cookie), withCSRF(csrf)); r.StatusCode != 200 {
		t.Fatalf("with the token: %d %s", r.StatusCode, r.Body)
	}
}

func TestRefreshReturnsWhenTheNewDataIsReadyAndNotBefore(t *testing.T) {
	e := newInvEnv(t, func(o *invOpts) { o.delay = 250 * time.Millisecond })
	cookie, csrf := e.signIn(t, "tok-admin")
	if got := rowNames(t, e.get(t, "/api/v1/tables/vms", cookie)); len(got) != 3 {
		t.Fatalf("%v", got)
	}
	e.cluster.AddVM("team-a", "new-vm", "node-a")
	if got := rowNames(t, e.get(t, "/api/v1/tables/vms", cookie)); len(got) != 3 {
		t.Fatalf("a request between refreshes saw new data, so it waited or re-read: %v", got)
	}
	start := time.Now()
	r := e.do(t, "POST", "/api/v1/refresh", nil, withCookies(cookie), withCSRF(csrf))
	if r.StatusCode != 200 || time.Since(start) < 200*time.Millisecond {
		t.Fatalf("refresh returned %d after %v, before the data could be ready", r.StatusCode, time.Since(start))
	}
	if st := r.json(t); st["state"] != "idle" {
		t.Fatalf("status in the refresh answer: %v", st)
	}
	if got := rowNames(t, e.get(t, "/api/v1/tables/vms", cookie)); len(got) != 4 {
		t.Fatalf("after the refresh returned the table still shows %v", got)
	}
}

func TestPressingRefreshTwiceJoinsTheOneRunning(t *testing.T) {
	e := newInvEnv(t, func(o *invOpts) { o.delay = 250 * time.Millisecond })
	cookie, csrf := e.signIn(t, "tok-admin")
	e.get(t, "/api/v1/tables/vms", cookie)
	before := e.cluster.Lists("virtualmachines")
	var wg sync.WaitGroup
	statuses := make([]int, 2)
	for i := range 2 {
		wg.Go(func() {
			time.Sleep(time.Duration(i) * 60 * time.Millisecond)
			statuses[i] = e.do(t, "POST", "/api/v1/refresh", nil, withCookies(cookie), withCSRF(csrf)).StatusCode
		})
	}
	wg.Wait()
	if statuses[0] != 200 || statuses[1] != 200 {
		t.Fatalf("statuses %v", statuses)
	}
	if got := e.cluster.Lists("virtualmachines") - before; got != 1 {
		t.Fatalf("two presses made %d reads, want 1 joined", got)
	}
}

func TestRefreshIsLimitedPerSession(t *testing.T) {
	e := newInvEnv(t, func(o *invOpts) { o.refreshesPerMn = 2 })
	cookie, csrf := e.signIn(t, "tok-admin")
	var last resp
	for range 3 {
		last = e.do(t, "POST", "/api/v1/refresh", nil, withCookies(cookie), withCSRF(csrf))
	}
	if last.StatusCode != 429 || last.Header.Get("Retry-After") == "" {
		t.Fatalf("third refresh in a minute: %d %v", last.StatusCode, last.Header)
	}
	other, otherCSRF := e.signIn(t, "tok-admin2")
	if r := e.do(t, "POST", "/api/v1/refresh", nil, withCookies(other), withCSRF(otherCSRF)); r.StatusCode != 200 {
		t.Fatalf("another session was limited by the first one's presses: %d", r.StatusCode)
	}
	e.clock.Advance(61 * time.Second)
	if r := e.do(t, "POST", "/api/v1/refresh", nil, withCookies(cookie), withCSRF(csrf)); r.StatusCode != 200 {
		t.Fatalf("after a minute: %d", r.StatusCode)
	}
}

func TestARefreshThatFailsIs502WithAPlainMessageAndTheOldDataStays(t *testing.T) {
	e := newInvEnv(t, nil)
	cookie, csrf := e.signIn(t, "tok-admin")
	e.get(t, "/api/v1/tables/vms", cookie)
	e.cluster.Close()
	r := e.do(t, "POST", "/api/v1/refresh", nil, withCookies(cookie), withCSRF(csrf))
	msg, _ := r.json(t)["error"].(string)
	if r.StatusCode != 502 || msg == "" || strings.Contains(msg, "tok-admin") || strings.Contains(msg, "127.0.0.1") {
		t.Fatalf("%d %s", r.StatusCode, r.Body)
	}
	if got := rowNames(t, e.get(t, "/api/v1/tables/vms", cookie)); len(got) != 3 {
		t.Fatalf("the last good data was lost: %v", got)
	}
	st := e.get(t, "/api/v1/status", cookie).json(t)
	if st["stale"] != true || st["state"] != "idle" {
		t.Fatalf("status %v", st)
	}
}

// ---- wiping a session under a running read ----

func TestLoggingOutOrExpiringWhileAnotherSessionRefreshesBreaksNeitherAndUsesNoDeadToken(t *testing.T) {
	for _, how := range []string{"logout", "expiry"} {
		t.Run(how, func(t *testing.T) {
			e := newInvEnv(t, func(o *invOpts) { o.delay = 300 * time.Millisecond })
			a, aCSRF := e.signIn(t, "tok-admin")
			b, bCSRF := e.signIn(t, "tok-admin2")
			aDone, bDone := make(chan resp, 1), make(chan resp, 1)
			go func() { aDone <- e.do(t, "POST", "/api/v1/refresh", nil, withCookies(a), withCSRF(aCSRF)) }()
			deadline := time.Now().Add(3 * time.Second)
			for e.cluster.Lists("virtualmachines") == 0 && time.Now().Before(deadline) {
				time.Sleep(5 * time.Millisecond)
			}
			go func() { bDone <- e.do(t, "POST", "/api/v1/refresh", nil, withCookies(b), withCSRF(bCSRF)) }()
			time.Sleep(30 * time.Millisecond)
			ended := time.Now()
			if how == "logout" {
				if r := e.do(t, "POST", "/api/v1/logout", nil, withCookies(a), withCSRF(aCSRF)); r.StatusCode != 204 {
					t.Fatalf("logout %d", r.StatusCode)
				}
			} else {
				// a's session runs out; b's is kept alive
				e.clock.Advance(session.IdleTimeout - time.Minute)
				e.get(t, "/api/v1/session", b)
				e.clock.Advance(2 * time.Minute)
				e.store.Sweep()
			}
			select {
			case r := <-bDone:
				if r.StatusCode != 200 {
					t.Fatalf("b's refresh did not finish with data after a's session ended: %d %s", r.StatusCode, r.Body)
				}
			case <-time.After(10 * time.Second):
				t.Fatal("b's refresh never returned")
			}
			<-aDone
			if got := rowNames(t, e.get(t, "/api/v1/tables/vms", b)); len(got) != 3 {
				t.Fatalf("b sees %v", got)
			}
			for _, call := range e.cluster.Calls() {
				if call.Token == "" {
					t.Errorf("a request went out with no token: %s", call.Path)
				}
				if call.Token == "tok-admin" && call.At.After(ended.Add(30*time.Millisecond)) {
					t.Errorf("the ended session's token was used %v after it ended: %s", call.At.Sub(ended), call.Path)
				}
			}
		})
	}
}

// ---- not installed, refusals, status ----

func TestAKindNotInstalledIsStatedInItsTableNotAnError(t *testing.T) {
	e := newInvEnv(t, func(o *invOpts) { o.noKubeVirt = true })
	cookie, _ := e.signIn(t, "tok-admin")
	r := e.get(t, "/api/v1/tables/vms", cookie)
	out := r.json(t)
	if r.StatusCode != 200 || out["state"] != "not_installed" || !strings.Contains(out["stateMessage"].(string), "not installed") || out["total"] != float64(0) {
		t.Fatalf("%d %s", r.StatusCode, r.Body)
	}
	csv := e.get(t, "/api/v1/tables/vms.csv", cookie)
	if csv.StatusCode != 200 || !strings.HasPrefix(csv.Header.Get("Content-Type"), "text/csv") || strings.Count(strings.TrimSpace(string(csv.Body)), "\n") != 0 {
		t.Fatalf("csv %d %q", csv.StatusCode, csv.Body)
	}
	st := e.get(t, "/api/v1/status", cookie).json(t)
	if st["kubevirtInstalled"] != false || len(st["missing"].([]any)) == 0 {
		t.Fatalf("status %v", st)
	}
}

func TestA403GivesABannerLineNamingTheResourceAndARoleForItAlone(t *testing.T) {
	e := newInvEnv(t, nil)
	cookie, _ := e.signIn(t, "tok-refused")
	e.get(t, "/api/v1/tables/vms", cookie)
	st := e.get(t, "/api/v1/status", cookie).json(t)
	refusals, _ := st["refusals"].([]any)
	if len(refusals) != 1 {
		t.Fatalf("status %v", st)
	}
	r := refusals[0].(map[string]any)
	role := r["role"].(string)
	if r["resource"] != "virtualmachineinstances.kubevirt.io" || r["namespace"] != "team-a" || r["verb"] != "list" ||
		!strings.Contains(role, "virtualmachineinstances") || strings.Contains(role, "cluster-admin") || strings.Contains(role, "cluster-reader") {
		t.Fatalf("refusal %v", r)
	}
	if st["kubevirtInstalled"] != true {
		t.Fatalf("status %v", st)
	}
	if got := e.get(t, "/api/v1/tables/vms", cookie).json(t); got["state"] != "ok" {
		t.Fatalf("a refused instance list broke the VM table: %v", got)
	}
}

func TestStatusReportsAgeStateScopeAndFootprint(t *testing.T) {
	e := newInvEnv(t, func(o *invOpts) { o.interval = 90 * time.Second })
	cookie, _ := e.signIn(t, "tok-alice")
	if st := e.get(t, "/api/v1/status", cookie).json(t); st["state"] != "loading" {
		t.Fatalf("before any read: %v", st)
	}
	e.get(t, "/api/v1/tables/vms", cookie)
	e.get(t, "/api/v1/tables/vms", cookie)
	e.clock.Advance(42 * time.Second)
	st := e.get(t, "/api/v1/status", cookie).json(t)
	scope := st["scope"].(map[string]any)
	fp := st["footprint"].(map[string]any)
	if st["state"] != "idle" || st["ageSeconds"] != float64(42) || st["refreshIntervalSeconds"] != float64(90) || st["refreshable"] != true || st["shared"] != false ||
		scope["fullRead"] != false || len(scope["namespaces"].([]any)) != 1 || scope["namespaces"].([]any)[0] != "team-a" || st["takenAt"] == nil {
		t.Fatalf("status %v", st)
	}
	if fp["cacheHits"] != float64(1) || fp["cacheMisses"] != float64(1) || fp["apiCallsPerMinute"].(float64) < 3 || fp["memoryBytes"].(float64) <= 0 || fp["snapshots"] != float64(1) {
		t.Fatalf("footprint %v", fp)
	}
	admin, _ := e.signIn(t, "tok-admin")
	if got := e.get(t, "/api/v1/status", admin).json(t)["scope"].(map[string]any)["fullRead"]; got != true {
		t.Fatalf("an administrator is not full-read: %v", got)
	}
}

func TestDemoModeHasAStatusAndNoRefresh(t *testing.T) {
	h := httpapi.New(httpapi.Config{Static: fstest.MapFS{"index.html": {Data: []byte("x")}}, Cluster: demo.Cluster(), Snapshot: demo.Snapshot()})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/v1/status", nil))
	var st map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &st)
	if rec.Code != 200 || st["state"] != "idle" || st["refreshable"] != false {
		t.Fatalf("%d %v", rec.Code, st)
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("POST", "/api/v1/refresh", nil))
	if rec.Code != 405 {
		t.Fatalf("POST refresh in demo mode: %d", rec.Code)
	}
}

func TestInSingleUserModeRefreshWorksWithTheSessionsCSRFToken(t *testing.T) {
	e := newInvEnv(t, nil)
	ca := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: e.cluster.Certificate().Raw})
	cfg, name, err := access.TokenConfig(e.cluster.URL, "tok-admin", ca)
	if err != nil {
		t.Fatal(err)
	}
	sess := session.Permanent(session.User{Name: "kube:admin"}, name, cfg)
	sess.SetFullRead(true, time.Now())
	h, _ := httpapi.NewWithRoutes(httpapi.Config{
		Static: fstest.MapFS{"index.html": {Data: []byte("x")}}, Cluster: demo.Cluster(), Cache: e.cache,
		Auth: &httpapi.Auth{Sessions: e.store, Single: sess, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))},
	})
	srv := httptest.NewServer(h)
	defer srv.Close()
	post := func(csrf string) int {
		req, _ := http.NewRequest("POST", srv.URL+"/api/v1/refresh", nil)
		if csrf != "" {
			req.Header.Set("X-CSRF-Token", csrf)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		return res.StatusCode
	}
	res, _ := http.Get(srv.URL + "/api/v1/session")
	var s map[string]any
	_ = json.NewDecoder(res.Body).Decode(&s)
	_ = res.Body.Close()
	token, _ := s["csrfToken"].(string)
	if token == "" || s["inventoryLoaded"] != true {
		t.Fatalf("session %v", s)
	}
	if got := post(""); got != 403 {
		t.Errorf("no token: %d", got)
	}
	if got := post(token); got != 200 {
		t.Errorf("with token: %d", got)
	}
}

func TestATableRequestWhoseFirstReadFailsIs502NotAnEmptyTable(t *testing.T) {
	e := newInvEnv(t, nil)
	cookie, _ := e.signIn(t, "tok-admin")
	e.cluster.Close()
	r := e.get(t, "/api/v1/tables/vms", cookie)
	if r.StatusCode != 502 || !strings.Contains(r.json(t)["error"].(string), "could not read the cluster") {
		t.Fatalf("%d %s", r.StatusCode, r.Body)
	}
}

func TestNoTokenAppearsInTheLogsOrAnyInventoryResponse(t *testing.T) {
	e := newInvEnv(t, nil)
	cookie, csrf := e.signIn(t, "tok-admin")
	var all strings.Builder
	for _, p := range []string{"/api/v1/session", "/api/v1/status", "/api/v1/tables/vms", "/api/v1/tables/vms.csv"} {
		all.Write(e.get(t, p, cookie).Body)
	}
	all.Write(e.do(t, "POST", "/api/v1/refresh", nil, withCookies(cookie), withCSRF(csrf)).Body)
	all.WriteString(e.logs.String())
	for _, secret := range []string{"tok-admin", "tok-alice"} {
		if strings.Contains(all.String(), secret) {
			t.Errorf("%s leaked", secret)
		}
	}
}

func TestAWriteIsNeverSentToTheClusterByAnyRoute(t *testing.T) {
	e := newInvEnv(t, nil)
	for _, tok := range []string{"tok-admin", "tok-alice", "tok-refused"} {
		cookie, csrf := e.signIn(t, tok)
		e.get(t, "/api/v1/tables/vms", cookie)
		e.do(t, "POST", "/api/v1/refresh", nil, withCookies(cookie), withCSRF(csrf))
	}
	for _, call := range e.cluster.Calls() {
		if call.Method != "GET" && !strings.Contains(call.Path, "selfsubject") {
			t.Errorf("%s %s", call.Method, call.Path)
		}
	}
}

func TestStatusSaysTheUpdateCheckIsOffByDefault(t *testing.T) {
	e := newInvEnv(t, nil)
	cookie, _ := e.signIn(t, "tok-alice")
	up, _ := e.get(t, "/api/v1/status", cookie).json(t)["update"].(map[string]any)
	if up["state"] != "off" || up["enabled"] != false {
		t.Fatalf("update %v", up)
	}
}

func TestStatusSaysWhenANewerReleaseExistsAndWhenTheCheckCouldNotAsk(t *testing.T) {
	releases := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`{"tag_name":"v2.0.0"}`)) }))
	defer releases.Close()
	chk := updatecheck.New(updatecheck.Options{Current: "v1.0.0", URL: releases.URL})
	if err := chk.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	e := newInvEnv(t, func(o *invOpts) { o.update = chk })
	cookie, _ := e.signIn(t, "tok-alice")
	up, _ := e.get(t, "/api/v1/status", cookie).json(t)["update"].(map[string]any)
	if up["enabled"] != true || up["state"] != "available" || up["latest"] != "v2.0.0" || up["current"] != "v1.0.0" ||
		up["url"] != "https://github.com/neil1taylor/virtlens/releases/tag/v2.0.0" || up["checkedAt"] == nil {
		t.Fatalf("update %v", up)
	}

	down := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	url := down.URL
	down.Close()
	failing := updatecheck.New(updatecheck.Options{Current: "v1.0.0", URL: url})
	_ = failing.Check(context.Background())
	e2 := newInvEnv(t, func(o *invOpts) { o.update = failing })
	cookie2, _ := e2.signIn(t, "tok-alice")
	up, _ = e2.get(t, "/api/v1/status", cookie2).json(t)["update"].(map[string]any)
	if up["state"] != "not_known" || up["reason"] == "" || up["latest"] != nil {
		t.Fatalf("update %v", up)
	}
}
