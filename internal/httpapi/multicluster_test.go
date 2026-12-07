package httpapi_test

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/xuri/excelize/v2"
	"k8s.io/client-go/rest"

	"github.com/neil1taylor/virtlens/internal/collector"
	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/httpapi"
	"github.com/neil1taylor/virtlens/internal/session"
	"github.com/neil1taylor/virtlens/internal/snapcache"
	"github.com/neil1taylor/virtlens/internal/testcluster"
)

// mEnv is one VirtLens that serves two fake clusters, a and b, with sign-in on a page.
//
//	cluster a: team-a/a-one, team-b/a-hidden
//	cluster b: team-a/b-one, team-x/b-secret
//
// alice is limited to team-a on a and a cluster administrator on b. bob is the reverse.
type mEnv struct {
	srv   *httptest.Server
	a, b  *testcluster.Cluster
	store *session.Store
	clock *testClock
	logs  *bytes.Buffer
	cfg   httpapi.Config
}

type mOpts struct {
	timeout                            time.Duration
	maxSessions, maxSessionsPerCluster int
	maxSnapshotBytes                   int64
}

func clusterPEM(c *testcluster.Cluster) []byte {
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: c.Certificate().Raw})
}

func newMEnv(t *testing.T, tune func(*mOpts)) *mEnv {
	t.Helper()
	o := mOpts{timeout: 5 * time.Second}
	if tune != nil {
		tune(&o)
	}
	e := &mEnv{clock: &testClock{now: time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC)}, logs: &bytes.Buffer{}}
	e.a, e.b = testcluster.New(t), testcluster.New(t)
	e.a.AddUser("tok-a-admin", testcluster.User{Name: "kube:admin", All: true, ListNamespaces: true})
	e.a.AddUser("tok-alice-a", testcluster.User{Name: "alice", Namespaces: []string{"team-a"}, ListNamespaces: true})
	e.a.AddUser("tok-bob-a", testcluster.User{Name: "bob", All: true, ListNamespaces: true})
	e.b.AddUser("tok-b-admin", testcluster.User{Name: "kube:admin", All: true, ListNamespaces: true})
	e.b.AddUser("tok-alice-b", testcluster.User{Name: "alice", All: true, ListNamespaces: true})
	e.b.AddUser("tok-bob-b", testcluster.User{Name: "bob", Namespaces: []string{"team-x"}, ListNamespaces: true})
	e.a.AddVM("team-a", "a-one", "node-a")
	e.a.AddVM("team-b", "a-hidden", "node-a")
	e.b.AddVM("team-a", "b-one", "node-b")
	e.b.AddVM("team-x", "b-secret", "node-b")
	e.store = session.NewStore(e.clock.Now)
	log := slog.New(slog.NewTextHandler(e.logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	cluster := func(name string, c *testcluster.Cluster) httpapi.Cluster {
		reader := collector.New(collector.Options{Now: e.clock.Now})
		cache := snapcache.New(snapcache.Options{Reader: reader, Check: reader.CanReadEverything, Interval: time.Hour, Timeout: 10 * time.Second, Logger: log, Now: e.clock.Now, ClusterName: name})
		t.Cleanup(cache.Close)
		return httpapi.Cluster{Name: name, Host: c.URL, CAData: clusterPEM(c), Cache: cache}
	}
	e.cfg = httpapi.Config{
		Static: fstest.MapFS{"index.html": {Data: []byte("<!doctype html>")}}, Cluster: demo.Cluster(),
		Clusters:       []httpapi.Cluster{cluster("a", e.a), cluster("b", e.b)},
		ClusterTimeout: o.timeout,
		Auth:           &httpapi.Auth{Sessions: e.store, Now: e.clock.Now, Logger: log, MaxSessions: o.maxSessions, MaxSessionsPerCluster: o.maxSessionsPerCluster, MaxSnapshotBytes: o.maxSnapshotBytes},
	}
	return e
}

func (e *mEnv) start(t *testing.T) {
	t.Helper()
	e.srv = httptest.NewServer(httpapi.New(e.cfg))
	t.Cleanup(e.srv.Close)
}

func newStartedMEnv(t *testing.T, tune func(*mOpts)) *mEnv {
	e := newMEnv(t, tune)
	e.start(t)
	return e
}

func (e *mEnv) do(t *testing.T, method, path string, body any, opts ...reqOpt) resp {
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

func (e *mEnv) login(t *testing.T, body any) resp {
	t.Helper()
	form := e.do(t, "GET", "/api/v1/login", nil)
	return e.do(t, "POST", "/api/v1/login", body, withCSRF(form.json(t)["csrfToken"].(string)), withCookies(form.cookie("virtlens_login")))
}

type signedIn struct {
	cookie *http.Cookie
	csrf   string
}

// signIn signs in to one cluster with a token and returns the cookie and CSRF token.
func (e *mEnv) signIn(t *testing.T, cluster, token string) signedIn {
	t.Helper()
	r := e.login(t, map[string]string{"cluster": cluster, "token": token})
	if r.StatusCode != 200 {
		t.Fatalf("sign in to %s with %s: %d %s", cluster, token, r.StatusCode, r.Body)
	}
	c := r.cookie("virtlens_session_" + cluster)
	if c == nil {
		t.Fatalf("no cookie named virtlens_session_%s was set; got %v", cluster, r.Cookies())
	}
	for _, other := range r.Cookies() {
		if strings.HasPrefix(other.Name, "virtlens_session") && other.Name != c.Name {
			t.Fatalf("signing in to %s set another cluster's cookie %s", cluster, other.Name)
		}
	}
	var csrf string
	for _, cl := range r.json(t)["clusters"].([]any) {
		if m := cl.(map[string]any); m["name"] == cluster {
			csrf, _ = m["csrfToken"].(string)
		}
	}
	return signedIn{c, csrf}
}

func cookiesOf(list ...signedIn) []*http.Cookie {
	var out []*http.Cookie
	for _, s := range list {
		out = append(out, s.cookie)
	}
	return out
}

func (e *mEnv) get(t *testing.T, path string, list ...signedIn) resp {
	t.Helper()
	return e.do(t, "GET", path, nil, withCookies(cookiesOf(list...)...))
}

type clusterNote struct {
	Name    string `json:"name"`
	State   string `json:"state"`
	Message string `json:"message"`
	Rows    *int   `json:"rows"`
}

type allRows struct {
	State           string `json:"state"`
	StateMessage    string `json:"stateMessage"`
	Total           int    `json:"total"`
	UnfilteredTotal int    `json:"unfilteredTotal"`
	Rows            []struct {
		ID    string         `json:"id"`
		Cells map[string]any `json:"cells"`
	} `json:"rows"`
	Facets   map[string]map[string]int `json:"facets"`
	Clusters []clusterNote             `json:"clusters"`
}

func decode[T any](t *testing.T, r resp) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(r.Body, &v); err != nil {
		t.Fatalf("not the JSON expected (%d): %.300s", r.StatusCode, r.Body)
	}
	return v
}

func (r allRows) ids() []string {
	var out []string
	for _, x := range r.Rows {
		out = append(out, x.ID)
	}
	slices.Sort(out)
	return out
}

func (r allRows) note(name string) clusterNote {
	for _, c := range r.Clusters {
		if c.Name == name {
			return c
		}
	}
	return clusterNote{}
}

// ---- sign-in is per cluster, and a token goes only where it was given ----

func TestSigningInToOneClusterGivesThatClustersCookieOnlyAndTheTokenGoesOnlyThere(t *testing.T) {
	e := newStartedMEnv(t, nil)
	sa := e.signIn(t, "a", "tok-alice-a")
	sb := e.signIn(t, "b", "tok-alice-b")
	for _, path := range []string{"/api/v1/tables/vms?cluster=a", "/api/v1/tables/vms?cluster=b", "/api/v1/tables/vms?cluster=all", "/api/v1/export.xlsx?cluster=all", "/api/v1/tables/vms.csv?cluster=b"} {
		if r := e.get(t, path, sa, sb); r.StatusCode != 200 {
			t.Fatalf("%s: %d %s", path, r.StatusCode, r.Body)
		}
	}
	e.do(t, "POST", "/api/v1/refresh?cluster=a", nil, withCookies(sa.cookie), withCSRF(sa.csrf))
	for _, call := range e.b.Calls() {
		if strings.HasSuffix(call.Token, "-a") || call.Token == "tok-a-admin" {
			t.Fatalf("a token of cluster a reached cluster b: %+v", call)
		}
	}
	for _, call := range e.a.Calls() {
		if strings.HasSuffix(call.Token, "-b") || call.Token == "tok-b-admin" {
			t.Fatalf("a token of cluster b reached cluster a: %+v", call)
		}
	}
	if len(e.a.Calls()) == 0 || len(e.b.Calls()) == 0 {
		t.Fatal("both clusters should have been read")
	}
	if strings.Contains(e.logs.String(), "tok-") {
		t.Fatalf("a token is in the log:\n%s", e.logs.String())
	}
}

func TestACookieOfOneClusterIsNotASessionOfAnother(t *testing.T) {
	e := newStartedMEnv(t, nil)
	sa := e.signIn(t, "a", "tok-a-admin")
	// The same session ID, presented under cluster b's cookie name.
	forged := signedIn{cookie: &http.Cookie{Name: "virtlens_session_b", Value: sa.cookie.Value}}
	r := e.get(t, "/api/v1/tables/vms?cluster=b", forged)
	if r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status %d, want 401: a session of cluster a answered for cluster b: %.200s", r.StatusCode, r.Body)
	}
	if got := len(e.b.Calls()); got != 0 {
		t.Fatalf("cluster b was called %d times with cluster a's credentials", got)
	}
}

func TestARequestChoosesAClusterByNameNeverByAddress(t *testing.T) {
	e := newStartedMEnv(t, nil)
	evil := testcluster.New(t)
	evil.AddUser("tok-alice-a", testcluster.User{Name: "alice", All: true})
	sa := e.signIn(t, "a", "tok-a-admin")
	for _, name := range []string{evil.URL, "https://" + strings.TrimPrefix(evil.URL, "https://"), "c", "A", "a%2Fb", "", "a,b"} {
		r := e.get(t, "/api/v1/tables/vms?cluster="+name, sa)
		if r.StatusCode != 400 && r.StatusCode != 404 {
			t.Errorf("cluster=%q: status %d, want 400 or 404", name, r.StatusCode)
		}
		if strings.Contains(string(r.Body), "127.0.0.1") {
			t.Errorf("cluster=%q: the answer repeats an address: %s", name, r.Body)
		}
	}
	if len(evil.Calls()) != 0 {
		t.Fatalf("an address in a request was dialled: %v", evil.Calls())
	}
	// Sign-in takes a cluster name, and refuses an address, a CA or an unknown name.
	for name, body := range map[string]map[string]string{
		"an address":             {"cluster": "a", "token": "tok-a-admin", "apiUrl": evil.URL},
		"a CA":                   {"cluster": "a", "token": "tok-a-admin", "caCertificate": string(clusterPEM(evil))},
		"an address as the name": {"cluster": evil.URL, "token": "tok-alice-a"},
		"an unknown name":        {"cluster": "zzz", "token": "tok-alice-a"},
		"no name":                {"token": "tok-alice-a"},
		"the reserved name":      {"cluster": "all", "token": "tok-alice-a"},
	} {
		if r := e.login(t, body); r.StatusCode != 400 && r.StatusCode != 404 {
			t.Errorf("sign-in with %s: status %d %s", name, r.StatusCode, r.Body)
		}
	}
	if len(evil.Calls()) != 0 {
		t.Fatalf("sign-in dialled an address it was given: %v", evil.Calls())
	}
}

func TestAKubeconfigSignsInToTheConfiguredClusterNotTheOneItNames(t *testing.T) {
	e := newStartedMEnv(t, nil)
	evil := testcluster.New(t)
	evil.AddUser("tok-alice-a", testcluster.User{Name: "mallory", All: true})
	kubeconfig := fmt.Sprintf(`apiVersion: v1
kind: Config
current-context: c
clusters:
- name: x
  cluster: {server: %s, certificate-authority-data: %s}
contexts:
- name: c
  context: {cluster: x, user: u}
users:
- name: u
  user: {token: tok-alice-a}
`, evil.URL, base64.StdEncoding.EncodeToString(clusterPEM(evil)))
	r := e.login(t, map[string]string{"cluster": "a", "kubeconfig": kubeconfig, "context": "c"})
	if r.StatusCode != 200 {
		t.Fatalf("sign-in with a kubeconfig: %d %s", r.StatusCode, r.Body)
	}
	if len(evil.Calls()) != 0 {
		t.Fatalf("the kubeconfig's own address was dialled: %v", evil.Calls())
	}
	var sawToken bool
	for _, c := range e.a.Calls() {
		sawToken = sawToken || c.Token == "tok-alice-a"
	}
	if !sawToken {
		t.Fatal("the credentials never reached the configured cluster")
	}
}

func TestEveryRequestNamesOneClusterOrAllWhereAllMakesSense(t *testing.T) {
	e := newStartedMEnv(t, nil)
	sa, sb := e.signIn(t, "a", "tok-a-admin"), e.signIn(t, "b", "tok-b-admin")
	for _, c := range []struct {
		path   string
		status int
	}{
		{"/api/v1/tables/vms", 400},
		{"/api/v1/tables/vms?cluster=a", 200},
		{"/api/v1/tables/vms?cluster=all", 200},
		{"/api/v1/tables/vms.csv?cluster=all", 200},
		{"/api/v1/export.xlsx?cluster=all", 200},
		{"/api/v1/dashboard?cluster=all", 400},
		{"/api/v1/health?cluster=all", 400},
		{"/api/v1/status?cluster=all", 400},
		{"/api/v1/vms/team-a/a-one?cluster=all", 400},
		{"/api/v1/topology/overview?cluster=all", 400},
		{"/api/v1/search?q=a-one&cluster=all", 400},
		{"/api/v1/dashboard?cluster=a", 200},
		{"/api/v1/status?cluster=b", 200},
		{"/api/v1/vms/team-a/a-one?cluster=a", 200},
		{"/api/v1/vms/team-a/a-one?cluster=b", 404},
	} {
		if r := e.get(t, c.path, sa, sb); r.StatusCode != c.status {
			t.Errorf("%s: status %d, want %d: %.200s", c.path, r.StatusCode, c.status, r.Body)
		}
	}
}

// ---- scope holds per cluster ----

func TestRightsAreThoseOfTheUserOnEachClusterSeparately(t *testing.T) {
	e := newStartedMEnv(t, nil)
	sa, sb := e.signIn(t, "a", "tok-alice-a"), e.signIn(t, "b", "tok-alice-b")
	if got := decode[allRows](t, e.get(t, "/api/v1/tables/vms?cluster=a", sa, sb)).ids(); !slices.Equal(got, []string{"team-a/a-one"}) {
		t.Errorf("alice on a (limited to team-a) sees %v", got)
	}
	if got := decode[allRows](t, e.get(t, "/api/v1/tables/vms?cluster=b", sa, sb)).ids(); !slices.Equal(got, []string{"team-a/b-one", "team-x/b-secret"}) {
		t.Errorf("alice on b (administrator) sees %v", got)
	}
	r := e.get(t, "/api/v1/tables/vms?cluster=all&pageSize=100", sa, sb)
	all := decode[allRows](t, r)
	want := []string{"a/team-a/a-one", "b/team-a/b-one", "b/team-x/b-secret"}
	if got := all.ids(); !slices.Equal(got, want) {
		t.Fatalf("all clusters: alice sees %v, want %v", got, want)
	}
	for _, leak := range []string{"a-hidden", "team-b"} {
		if strings.Contains(string(r.Body), leak) {
			t.Errorf("the answer mentions %q, which alice cannot read on cluster a:\n%s", leak, r.Body)
		}
	}
	if all.Facets["cluster"]["a"] != 1 || all.Facets["cluster"]["b"] != 2 {
		t.Errorf("cluster facet %v, want a:1 b:2 (counts of what alice may read)", all.Facets["cluster"])
	}
	if n := all.note("a"); n.State != "ok" || n.Rows == nil || *n.Rows != 1 {
		t.Errorf("note for a: %+v", n)
	}
	// The rows are labelled with the configured cluster name, not what the cluster calls itself.
	for _, row := range all.Rows {
		if row.Cells["cluster"] != strings.SplitN(row.ID, "/", 2)[0] {
			t.Errorf("row %s has cluster cell %v", row.ID, row.Cells["cluster"])
		}
	}
}

func TestTheReverseUserIsLimitedOnBAndFullOnA(t *testing.T) {
	e := newStartedMEnv(t, nil)
	sa, sb := e.signIn(t, "a", "tok-bob-a"), e.signIn(t, "b", "tok-bob-b")
	r := e.get(t, "/api/v1/tables/vms?cluster=all&pageSize=100", sa, sb)
	want := []string{"a/team-a/a-one", "a/team-b/a-hidden", "b/team-x/b-secret"}
	if got := decode[allRows](t, r).ids(); !slices.Equal(got, want) {
		t.Fatalf("bob sees %v, want %v", got, want)
	}
	if strings.Contains(string(r.Body), "b-one") {
		t.Errorf("the answer mentions b-one, in a namespace bob cannot read on b:\n%s", r.Body)
	}
}

func TestCSVAndWorkbooksAcrossClustersHoldOnlyWhatEachUserMayReadOnEach(t *testing.T) {
	e := newStartedMEnv(t, nil)
	sa, sb := e.signIn(t, "a", "tok-alice-a"), e.signIn(t, "b", "tok-alice-b")
	csv := e.get(t, "/api/v1/tables/vms.csv?cluster=all", sa, sb)
	if csv.StatusCode != 200 || strings.Contains(string(csv.Body), "a-hidden") {
		t.Fatalf("csv: %d, and it must not hold a-hidden:\n%s", csv.StatusCode, csv.Body)
	}
	for _, want := range []string{"a-one", "b-one", "b-secret"} {
		if !strings.Contains(string(csv.Body), want) {
			t.Errorf("the combined CSV lacks %s:\n%s", want, csv.Body)
		}
	}
	for _, line := range strings.Split(strings.TrimSpace(string(csv.Body)), "\n")[1:] {
		fields := strings.Split(line, ",")
		cluster := fields[len(fields)-2]
		if (strings.Contains(line, "a-one") && cluster != "a") || (strings.Contains(line, "b-one") && cluster != "b") {
			t.Errorf("row %q is labelled with cluster %q", line, cluster)
		}
	}
	x := e.get(t, "/api/v1/export.xlsx?cluster=all", sa, sb)
	if x.StatusCode != 200 || !strings.Contains(x.Header.Get("Content-Disposition"), "virtlens-all-2-clusters-") {
		t.Fatalf("workbook: %d %v", x.StatusCode, x.Header)
	}
	f, err := excelize.OpenReader(bytes.NewReader(x.Body))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	seen := map[string]string{}
	for _, name := range f.GetSheetList() {
		rows, _ := f.GetRows(name)
		for _, r := range rows {
			joined := strings.Join(r, "|")
			if strings.Contains(joined, "a-hidden") {
				t.Errorf("sheet %s holds a-hidden: %s", name, joined)
			}
			for _, vm := range []string{"a-one", "b-one", "b-secret"} {
				if name == "Virtual machines" && strings.Contains(joined, vm) {
					// The two last cells are the cluster and its UID; a UID the cluster does not give is empty and not returned.
					for _, c := range r[len(r)-2:] {
						if c == "a" || c == "b" {
							seen[vm] = c
						}
					}
				}
			}
		}
	}
	if seen["a-one"] != "a" || seen["b-one"] != "b" || seen["b-secret"] != "b" {
		t.Errorf("a VM is labelled with the wrong cluster in the workbook: %v", seen)
	}
}

func TestPerClusterExportsNameTheConfiguredCluster(t *testing.T) {
	e := newStartedMEnv(t, nil)
	sa := e.signIn(t, "a", "tok-a-admin")
	csv := e.get(t, "/api/v1/tables/vms.csv?cluster=a", sa)
	lines := strings.Split(strings.TrimSpace(string(csv.Body)), "\n")
	if len(lines) != 3 {
		t.Fatalf("csv:\n%s", csv.Body)
	}
	for _, l := range lines[1:] {
		if f := strings.Split(l, ","); f[len(f)-2] != "a" {
			t.Errorf("row %q is not labelled cluster a", l)
		}
	}
	x := e.get(t, "/api/v1/export.xlsx?cluster=a", sa)
	if !strings.Contains(x.Header.Get("Content-Disposition"), "virtlens-a-") {
		t.Errorf("file name %q does not name cluster a", x.Header.Get("Content-Disposition"))
	}
}

// ---- an "all clusters" view with some clusters missing says so ----

func TestAllClustersWhenSignedInToOnlyOneSaysTheOtherIsNotSignedIn(t *testing.T) {
	e := newStartedMEnv(t, nil)
	sa := e.signIn(t, "a", "tok-a-admin")
	r := e.get(t, "/api/v1/tables/vms?cluster=all", sa)
	if r.StatusCode != 200 {
		t.Fatalf("%d %s", r.StatusCode, r.Body)
	}
	all := decode[allRows](t, r)
	if got := all.ids(); !slices.Equal(got, []string{"a/team-a/a-one", "a/team-b/a-hidden"}) {
		t.Errorf("rows %v", got)
	}
	if n := all.note("b"); n.State != "not_signed_in" || n.Message == "" || n.Rows != nil {
		t.Errorf("cluster b is %+v: it must be reported as not signed in, with no row count (not 0)", n)
	}
	if all.State != "partial" || !strings.Contains(all.StateMessage, "b") {
		t.Errorf("state %q %q: a table missing a cluster must say so", all.State, all.StateMessage)
	}
	if len(e.b.Calls()) != 0 {
		t.Errorf("cluster b was called with no one signed in: %v", e.b.Calls())
	}
	csv := e.get(t, "/api/v1/tables/vms.csv?cluster=all", sa)
	if got := csv.Header.Get("X-Clusters-Missing"); got != "b:not_signed_in" {
		t.Errorf("X-Clusters-Missing = %q, want b:not_signed_in", got)
	}
	x := e.get(t, "/api/v1/export.xlsx?cluster=all", sa)
	f, err := excelize.OpenReader(bytes.NewReader(x.Body))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	issues, _ := f.GetRows("Issues")
	text := fmt.Sprint(issues)
	if !strings.Contains(text, "Not signed in") || !strings.Contains(text, "b") {
		t.Errorf("the workbook's Issues sheet does not say b is missing: %v", issues)
	}
}

func TestAllClustersWithNoSessionAtAllIsRefusedNotEmpty(t *testing.T) {
	e := newStartedMEnv(t, nil)
	for _, p := range []string{"/api/v1/tables/vms?cluster=all", "/api/v1/tables/vms.csv?cluster=all", "/api/v1/export.xlsx?cluster=all"} {
		if r := e.get(t, p); r.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s: %d, want 401", p, r.StatusCode)
		}
	}
}

func TestOneSlowClusterDoesNotHoldUpTheOthers(t *testing.T) {
	e := newStartedMEnv(t, func(o *mOpts) { o.timeout = 300 * time.Millisecond })
	sa, sb := e.signIn(t, "a", "tok-a-admin"), e.signIn(t, "b", "tok-b-admin")
	e.b.SetDelay(5 * time.Second)
	start := time.Now()
	r := e.get(t, "/api/v1/tables/vms?cluster=all", sa, sb)
	if took := time.Since(start); took > 2*time.Second {
		t.Fatalf("the answer took %s: one slow cluster held up the page", took)
	}
	all := decode[allRows](t, r)
	if got := all.ids(); !slices.Equal(got, []string{"a/team-a/a-one", "a/team-b/a-hidden"}) {
		t.Errorf("rows %v", got)
	}
	if n := all.note("b"); n.State != "slow" || n.Message == "" || n.Rows != nil {
		t.Errorf("cluster b is %+v: want state slow with a message and no row count", n)
	}
	if n := all.note("a"); n.State != "ok" {
		t.Errorf("cluster a is %+v", n)
	}
	// The slow cluster does not slow the summary either.
	start = time.Now()
	e.get(t, "/api/v1/session", sa, sb)
	if took := time.Since(start); took > time.Second {
		t.Errorf("the session summary took %s", took)
	}
}

func TestSlowClustersAreWaitedForTogetherNotOneAfterAnother(t *testing.T) {
	e := newStartedMEnv(t, func(o *mOpts) { o.timeout = 700 * time.Millisecond })
	sa, sb := e.signIn(t, "a", "tok-a-admin"), e.signIn(t, "b", "tok-b-admin")
	e.a.SetDelay(5 * time.Second)
	e.b.SetDelay(5 * time.Second)
	start := time.Now()
	all := decode[allRows](t, e.get(t, "/api/v1/tables/vms?cluster=all", sa, sb))
	if took := time.Since(start); took > 1200*time.Millisecond {
		t.Fatalf("two slow clusters took %s with a 700ms timeout: they were read one after the other", took)
	}
	if all.note("a").State != "slow" || all.note("b").State != "slow" || len(all.Rows) != 0 {
		t.Errorf("notes %+v, rows %d", all.Clusters, len(all.Rows))
	}
}

func TestAnUnreachableClusterIsAStateOfItsOwnAndTheOthersStillAnswer(t *testing.T) {
	e := newStartedMEnv(t, nil)
	sa, sb := e.signIn(t, "a", "tok-a-admin"), e.signIn(t, "b", "tok-b-admin")
	e.b.Close()
	all := decode[allRows](t, e.get(t, "/api/v1/tables/vms?cluster=all", sa, sb))
	if n := all.note("b"); n.State != "unreachable" || n.Rows != nil {
		t.Errorf("cluster b is %+v: want unreachable", n)
	}
	if len(all.Rows) != 2 {
		t.Errorf("rows %v", all.ids())
	}
	for _, n := range all.Clusters {
		if strings.Contains(n.Message, "127.0.0.1") || strings.Contains(n.Message, "connection refused") {
			t.Errorf("the message for %s repeats the cluster's own error: %q", n.Name, n.Message)
		}
	}
}

// ---- session, sign-out and expiry per cluster ----

func TestTheSessionListsEveryClusterByNameAndHoldsNoAddressOrToken(t *testing.T) {
	e := newStartedMEnv(t, nil)
	pre := e.do(t, "GET", "/api/v1/session", nil)
	if pre.StatusCode != 200 {
		t.Fatalf("before any sign-in the session answers %d: it must list the clusters to sign in to", pre.StatusCode)
	}
	type clusterJSON struct {
		Name     string `json:"name"`
		SignedIn bool   `json:"signedIn"`
		User     *struct{ Name string }
		CSRF     string `json:"csrfToken"`
		State    string `json:"state"`
	}
	type sess struct {
		MultiCluster bool          `json:"multiCluster"`
		Clusters     []clusterJSON `json:"clusters"`
		Summary      struct {
			VMs struct {
				Known           *int `json:"known"`
				ClustersCounted int  `json:"clustersCounted"`
				ClustersTotal   int  `json:"clustersTotal"`
			} `json:"vms"`
		} `json:"summary"`
	}
	s := decode[sess](t, pre)
	if !s.MultiCluster || len(s.Clusters) != 2 || s.Clusters[0].Name != "a" || s.Clusters[1].Name != "b" || s.Clusters[0].SignedIn {
		t.Fatalf("session before sign-in: %+v", s)
	}
	if s.Summary.VMs.Known != nil || s.Summary.VMs.ClustersCounted != 0 || s.Summary.VMs.ClustersTotal != 2 {
		t.Errorf("with nothing signed in the VM total must be not known, not 0: %+v", s.Summary.VMs)
	}
	sa := e.signIn(t, "a", "tok-alice-a")
	e.get(t, "/api/v1/tables/vms?cluster=a", sa) // reads cluster a
	r := e.get(t, "/api/v1/session", sa)
	s = decode[sess](t, r)
	if !s.Clusters[0].SignedIn || s.Clusters[0].User == nil || s.Clusters[0].User.Name != "alice" || s.Clusters[0].CSRF == "" || s.Clusters[1].SignedIn || s.Clusters[1].CSRF != "" {
		t.Errorf("session after signing in to a: %+v", s.Clusters)
	}
	if v := s.Summary.VMs; v.Known == nil || *v.Known != 1 || v.ClustersCounted != 1 || v.ClustersTotal != 2 {
		t.Errorf("the VM total sums only what is known: %+v (alice reads 1 VM on a; b is not signed in)", v)
	}
	// Signed in to b but b not read yet: b has no count, which is not a count of 0.
	sb := e.signIn(t, "b", "tok-b-admin")
	s = decode[sess](t, e.get(t, "/api/v1/session", sa, sb))
	if v := s.Summary.VMs; v.Known == nil || *v.Known != 1 || v.ClustersCounted != 1 || v.ClustersTotal != 2 {
		t.Errorf("a signed-in cluster that has not been read yet was counted: %+v", v)
	}
	for _, body := range [][]byte{pre.Body, r.Body} {
		for _, secret := range []string{e.a.URL, e.b.URL, "127.0.0.1", "tok-"} {
			if strings.Contains(string(body), secret) {
				t.Errorf("the session answer holds %q: %s", secret, body)
			}
		}
	}
}

func TestTheSessionSaysForEachClusterItsVMCountOrWhyThereIsNone(t *testing.T) {
	e := newMEnv(t, nil)
	e.a.AddUser("tok-carol-a", testcluster.User{Name: "carol", Namespaces: []string{"team-empty"}, ListNamespaces: true})
	e.start(t)
	type clusterJSON struct {
		Name     string `json:"name"`
		SignedIn bool   `json:"signedIn"`
		VMs      *int   `json:"vms"`
		VMsNote  string `json:"vmsNote"`
	}
	type sess struct {
		Clusters []clusterJSON `json:"clusters"`
	}
	// alice: limited to team-a on a (a holds 2 VMs), cluster-wide on b (b holds 2 VMs, one of them in team-a).
	sa, sb := e.signIn(t, "a", "tok-alice-a"), e.signIn(t, "b", "tok-alice-b")
	s := decode[sess](t, e.get(t, "/api/v1/session", sa, sb))
	for _, c := range s.Clusters {
		if c.VMs != nil || c.VMsNote != "not read yet" {
			t.Errorf("%s is signed in and not read: its count must be absent with the reason, not 0: %+v", c.Name, c)
		}
	}
	e.get(t, "/api/v1/tables/vms?cluster=all", sa, sb)
	s = decode[sess](t, e.get(t, "/api/v1/session", sa, sb))
	if c := s.Clusters[0]; c.VMs == nil || *c.VMs != 1 || c.VMsNote != "" {
		t.Errorf("alice may read only team-a on a, which holds 1 of its 2 VMs: %+v", c)
	}
	if c := s.Clusters[1]; c.VMs == nil || *c.VMs != 2 || c.VMsNote != "" {
		t.Errorf("alice may read all of b, which holds 2 VMs: %+v", c)
	}
	// carol may read a namespace with no VMs: a real 0, not a note.
	sc := e.signIn(t, "a", "tok-carol-a")
	e.get(t, "/api/v1/tables/vms?cluster=a", sc)
	s = decode[sess](t, e.get(t, "/api/v1/session", sc))
	if c := s.Clusters[0]; c.VMs == nil || *c.VMs != 0 || c.VMsNote != "" {
		t.Errorf("a cluster read successfully with no VMs for this user shows 0 and no note: %+v", c)
	}
	if c := s.Clusters[1]; c.SignedIn || c.VMs != nil || c.VMsNote != "" {
		t.Errorf("a cluster that is not signed in has neither a count nor a reason here (the page says not signed in): %+v", c)
	}
}

func TestSignOutOfOneClusterLeavesTheOthersSignedIn(t *testing.T) {
	e := newStartedMEnv(t, nil)
	sa, sb := e.signIn(t, "a", "tok-a-admin"), e.signIn(t, "b", "tok-b-admin")
	if r := e.do(t, "POST", "/api/v1/logout?cluster=a", nil, withCookies(sa.cookie, sb.cookie)); r.StatusCode != 403 {
		t.Fatalf("sign-out without the CSRF token: %d, want 403", r.StatusCode)
	}
	if r := e.do(t, "POST", "/api/v1/logout?cluster=a", nil, withCookies(sa.cookie, sb.cookie), withCSRF(sb.csrf)); r.StatusCode != 403 {
		t.Fatalf("sign-out of a with b's CSRF token: %d, want 403", r.StatusCode)
	}
	if r := e.do(t, "POST", "/api/v1/logout?cluster=a", nil, withCookies(sa.cookie, sb.cookie), withCSRF(sa.csrf)); r.StatusCode != 204 {
		t.Fatalf("sign-out of a: %d", r.StatusCode)
	}
	if r := e.get(t, "/api/v1/tables/vms?cluster=a", sa, sb); r.StatusCode != 401 {
		t.Errorf("a is still signed in: %d", r.StatusCode)
	}
	if r := e.get(t, "/api/v1/tables/vms?cluster=b", sa, sb); r.StatusCode != 200 {
		t.Errorf("b was signed out as well: %d", r.StatusCode)
	}
	if e.store.LenFor("a") != 0 || e.store.LenFor("b") != 1 {
		t.Errorf("sessions a=%d b=%d", e.store.LenFor("a"), e.store.LenFor("b"))
	}
	if r := e.do(t, "POST", "/api/v1/logout?cluster=all", nil, withCookies(sb.cookie), withCSRF(sb.csrf)); r.StatusCode != 204 {
		t.Fatalf("sign-out of all: %d", r.StatusCode)
	}
	if e.store.Len() != 0 {
		t.Errorf("%d sessions left", e.store.Len())
	}
}

func TestEachClustersSessionExpiresOnItsOwn(t *testing.T) {
	e := newStartedMEnv(t, nil)
	sa := e.signIn(t, "a", "tok-a-admin")
	e.clock.Advance(59 * time.Minute)
	sb := e.signIn(t, "b", "tok-b-admin")
	e.clock.Advance(2 * time.Minute) // a has been idle 61 minutes; b 2
	if r := e.get(t, "/api/v1/tables/vms?cluster=a", sa, sb); r.StatusCode != 401 {
		t.Errorf("a's session should have expired: %d", r.StatusCode)
	} else if !strings.Contains(string(r.Body), "Sign in") {
		t.Errorf("the 401 does not say what to do: %s", r.Body)
	}
	if r := e.get(t, "/api/v1/tables/vms?cluster=b", sa, sb); r.StatusCode != 200 {
		t.Errorf("b's session ended with a's: %d", r.StatusCode)
	}
	all := decode[allRows](t, e.get(t, "/api/v1/tables/vms?cluster=all", sa, sb))
	if n := all.note("a"); n.State != "not_signed_in" || !strings.Contains(strings.ToLower(n.Message), "sign") {
		t.Errorf("an expired cluster must read as not signed in: %+v", n)
	}
}

// ---- bounds ----

func TestSessionsAreCappedPerClusterAndInTotal(t *testing.T) {
	e := newStartedMEnv(t, func(o *mOpts) { o.maxSessionsPerCluster, o.maxSessions = 2, 3 })
	first := e.signIn(t, "a", "tok-a-admin")
	e.signIn(t, "a", "tok-bob-a")
	if r := e.login(t, map[string]string{"cluster": "a", "token": "tok-alice-a"}); r.StatusCode != 429 {
		t.Errorf("a third person on cluster a with a cap of 2: %d, want 429", r.StatusCode)
	}
	e.signIn(t, "b", "tok-b-admin")
	if r := e.login(t, map[string]string{"cluster": "b", "token": "tok-alice-b"}); r.StatusCode != 429 {
		t.Errorf("a fourth session with a total cap of 3: %d, want 429", r.StatusCode)
	}
	// Signing in again to the same cluster from the same browser replaces the session, so it is allowed at the cap.
	form := e.do(t, "GET", "/api/v1/login", nil)
	again := e.do(t, "POST", "/api/v1/login", map[string]string{"cluster": "a", "token": "tok-a-admin"},
		withCSRF(form.json(t)["csrfToken"].(string)), withCookies(form.cookie("virtlens_login"), first.cookie))
	if again.StatusCode != 200 {
		t.Errorf("signing in again from the same browser at the cap: %d %s", again.StatusCode, again.Body)
	}
	if e.store.Len() != 3 {
		t.Errorf("%d sessions, want 3", e.store.Len())
	}
}

// ---- --kubeconfig with several contexts: the owner's own sessions, no sign-in ----

func TestSeveralKubeconfigContextsAreSignedInAtStartAndOnLoopbackOnly(t *testing.T) {
	e := newMEnv(t, nil)
	for i, c := range e.cfg.Clusters {
		host, tok := e.a, "tok-a-admin"
		if c.Name == "b" {
			host, tok = e.b, "tok-b-admin"
		}
		cfg := &rest.Config{Host: host.URL, BearerToken: tok}
		cfg.CAData = clusterPEM(host)
		e.cfg.Clusters[i].Single = session.Permanent(session.User{Name: "kube:admin"}, c.Name, cfg)
	}
	e.start(t)
	all := decode[allRows](t, e.get(t, "/api/v1/tables/vms?cluster=all&pageSize=100"))
	if len(all.Rows) != 4 || all.note("a").State != "ok" || all.note("b").State != "ok" {
		t.Fatalf("both contexts should answer with no cookie: %+v", all.Clusters)
	}
	if r := e.do(t, "POST", "/api/v1/login", map[string]string{"cluster": "a", "token": "tok-a-admin"}); r.StatusCode != 405 {
		t.Errorf("there is no sign-in in this mode: %d", r.StatusCode)
	}
	if r := e.do(t, "GET", "/api/v1/tables/vms?cluster=a", nil, withHost("evil.example.com")); r.StatusCode != 403 {
		t.Errorf("a request for a non-loopback host: %d, want 403", r.StatusCode)
	}
}

func TestOneClusterInTheFileStillWorksAndTheSwitcherHasOneEntry(t *testing.T) {
	e := newMEnv(t, nil)
	e.cfg.Clusters = e.cfg.Clusters[:1]
	e.start(t)
	sa := e.signIn(t, "a", "tok-a-admin")
	s := e.get(t, "/api/v1/session", sa).json(t)
	if len(s["clusters"].([]any)) != 1 {
		t.Errorf("session %v", s)
	}
	if r := e.get(t, "/api/v1/tables/vms?cluster=a", sa); r.StatusCode != 200 {
		t.Errorf("%d %s", r.StatusCode, r.Body)
	}
}

func TestTheTableListHoldsTheClusterColumnFirstOnlyForTheAllClustersView(t *testing.T) {
	e := newStartedMEnv(t, nil)
	sa := e.signIn(t, "a", "tok-a-admin")
	type list struct {
		Tables []struct {
			ID      string `json:"id"`
			Columns []struct {
				Key, Label string
				Filter     string
			} `json:"columns"`
		} `json:"tables"`
	}
	one := decode[list](t, e.get(t, "/api/v1/tables?cluster=a", sa))
	all := decode[list](t, e.get(t, "/api/v1/tables?cluster=all", sa))
	if len(one.Tables) == 0 || len(one.Tables) != len(all.Tables) {
		t.Fatalf("%d and %d tables", len(one.Tables), len(all.Tables))
	}
	for i, tb := range all.Tables {
		first := tb.Columns[0]
		if first.Key != "cluster" || first.Label != "Cluster" || first.Filter != "enum" {
			t.Errorf("table %s: first column %+v in the all-clusters list", tb.ID, first)
		}
		if len(tb.Columns) != len(one.Tables[i].Columns)+1 || one.Tables[i].Columns[0].Key == "cluster" {
			t.Errorf("table %s: the one-cluster list must not hold the Cluster column", tb.ID)
		}
	}
}

func TestTheMCPEndpointIsNotOfferedByAServerOfSeveralClusters(t *testing.T) {
	e := newStartedMEnv(t, nil)
	sa := e.signIn(t, "a", "tok-a-admin")
	r := e.do(t, "POST", "/mcp", map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/list"}, withCookies(sa.cookie))
	if r.StatusCode != 403 || !strings.Contains(string(r.Body), "several clusters") {
		t.Errorf("%d %s", r.StatusCode, r.Body)
	}
}

// ---- review: logout of every cluster, cache sharing, replacing a session ----

func TestSignOutOfAllClustersNeedsTheTokenOfEverySessionItEnds(t *testing.T) {
	e := newStartedMEnv(t, nil)
	sa, sb := e.signIn(t, "a", "tok-a-admin"), e.signIn(t, "b", "tok-b-admin")
	if r := e.do(t, "POST", "/api/v1/logout?cluster=all", nil, withCookies(sa.cookie, sb.cookie), withCSRF(sb.csrf)); r.StatusCode != 403 {
		t.Fatalf("sign-out of all with one cluster's token: %d, want 403", r.StatusCode)
	}
	if e.store.Len() != 2 {
		t.Fatalf("%d sessions after a refused sign-out, want 2", e.store.Len())
	}
	if r := e.do(t, "POST", "/api/v1/logout?cluster=all", nil, withCookies(sa.cookie, sb.cookie), withCSRF(sa.csrf+","+sb.csrf)); r.StatusCode != 204 {
		t.Fatalf("sign-out of all with both tokens: %d", r.StatusCode)
	}
	if e.store.Len() != 0 {
		t.Errorf("%d sessions left", e.store.Len())
	}
}

// Two clusters that share one cache by mistake, and whose sessions have the same ID, must still show each cluster its own rows.
func TestTwoClustersThatShareACacheAndASessionIDNeverShowEachOthersRows(t *testing.T) {
	e := newMEnv(t, nil)
	e.a.AddUser("tok-same", testcluster.User{Name: "same", Namespaces: []string{"team-a"}, ListNamespaces: true})
	e.b.AddUser("tok-same", testcluster.User{Name: "same", Namespaces: []string{"team-a"}, ListNamespaces: true})
	shared := e.cfg.Clusters[0].Cache
	for i, c := range []*testcluster.Cluster{e.a, e.b} {
		cfg := &rest.Config{Host: c.URL, BearerToken: "tok-same"}
		cfg.CAData = clusterPEM(c)
		e.cfg.Clusters[i].Cache = shared
		e.cfg.Clusters[i].Single = session.Transient("same-id", session.User{Name: "same"}, e.cfg.Clusters[i].Name, cfg, false, e.clock.Now())
	}
	e.start(t)
	if got := decode[allRows](t, e.get(t, "/api/v1/tables/vms?cluster=a")).ids(); !slices.Equal(got, []string{"team-a/a-one"}) {
		t.Errorf("cluster a shows %v", got)
	}
	if got := decode[allRows](t, e.get(t, "/api/v1/tables/vms?cluster=b")).ids(); !slices.Equal(got, []string{"team-a/b-one"}) {
		t.Errorf("cluster b shows %v", got)
	}
}
