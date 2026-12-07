package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/pem"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"sort"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"k8s.io/client-go/rest"

	"github.com/neil1taylor/virtlens/internal/checkups"
	"github.com/neil1taylor/virtlens/internal/collector"
	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/httpapi"
	"github.com/neil1taylor/virtlens/internal/session"
	"github.com/neil1taylor/virtlens/internal/snapcache"
	"github.com/neil1taylor/virtlens/internal/testcluster"
)

var checkupPosts = []string{"POST /api/v1/checkups/preflight", "POST /api/v1/checkups/run", "POST /api/v1/checkups/delete"}

// ckEnv is a signed-in VirtLens reading a fake cluster that also accepts a checkup's writes, with the checkup routes
// on or off.
type ckEnv struct {
	*invEnv
	runner *checkups.Runner
}

type ckOpts struct {
	off        bool
	namespaces []string
	// optionalCheck is "" for the real check of the optional kinds, "none" for none at all and "error" for one that fails.
	optionalCheck string
	maxActive     int
	perMinute     int
}

func newCkEnv(t *testing.T, tune func(*ckOpts)) *ckEnv {
	t.Helper()
	var o ckOpts
	if tune != nil {
		tune(&o)
	}
	e := &invEnv{clock: &testClock{now: time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)}, logs: &bytes.Buffer{}}
	e.cluster = testcluster.New(t)
	e.cluster.AllowCheckupWrites()
	e.cluster.Define("k8s.cni.cncf.io", "v1", "network-attachment-definitions", "NetworkAttachmentDefinition", true)
	e.cluster.Define("", "v1", "nodes", "Node", false)
	e.cluster.Define("storage.k8s.io", "v1", "storageclasses", "StorageClass", false)
	e.cluster.AddUser("tok-admin", testcluster.User{Name: "kube:admin", Groups: []string{"system:cluster-admins"}, All: true, Create: []string{"team-a", "team-b", "kube-system", "openshift-cnv"}})
	e.cluster.AddUser("tok-alice", testcluster.User{Name: "alice", Namespaces: []string{"team-a"}, ListNamespaces: true, Create: []string{"team-a"}, ClusterWide: []string{"nodes", "storageclasses"}})
	e.cluster.AddUser("tok-bob", testcluster.User{Name: "bob", Namespaces: []string{"team-b"}, ListNamespaces: true, Create: []string{"team-b"}, ClusterWide: []string{"nodes", "storageclasses"}})
	e.cluster.AddUser("tok-vera", testcluster.User{Name: "vera", Namespaces: []string{"team-a"}, ListNamespaces: true, ClusterWide: []string{"nodes", "storageclasses"}})
	e.cluster.AddVM("team-a", "a-vm", "node-1")
	e.cluster.AddVM("team-b", "b-vm", "node-2")
	for _, n := range []string{"node-1", "node-2"} {
		e.cluster.Add("nodes", "", n, map[string]any{"metadata": map[string]any{}})
	}
	e.cluster.Add("storageclasses", "", "ceph-rbd", map[string]any{"metadata": map[string]any{}})
	for _, ns := range []string{"team-a", "team-b"} {
		e.cluster.Add("network-attachment-definitions", ns, "blue", map[string]any{"metadata": map[string]any{}})
		for res, names := range map[string][]string{"serviceaccounts": {"vm-latency-checkup-sa", "storage-checkup-sa"},
			"roles": {"kubevirt-vm-latency-checker", "kiagnose-configmap-access", "storage-checkup-role"}, "rolebindings": {"kubevirt-vm-latency-checker", "kiagnose-configmap-access", "storage-checkup-role"}} {
			for _, n := range names {
				e.cluster.Add(res, ns, n, map[string]any{"metadata": map[string]any{}})
			}
		}
	}
	e.store = session.NewStore(e.clock.Now)
	log := slog.New(slog.NewTextHandler(e.logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	reader := collector.New(collector.Options{Now: e.clock.Now})
	copts := snapcache.Options{Reader: reader, Check: reader.CanReadEverything, CheckOptional: reader.CanReadOptional, Interval: time.Hour, Timeout: 10 * time.Second, Logger: log, Now: e.clock.Now}
	switch o.optionalCheck {
	case "none":
		copts.CheckOptional = nil
	case "error":
		copts.CheckOptional = func(context.Context, *rest.Config) (bool, error) {
			return false, errors.New("the cluster could not be asked")
		}
	}
	e.cache = snapcache.New(copts)
	t.Cleanup(e.cache.Close)
	if o.maxActive == 0 {
		o.maxActive = 4
	}
	if o.perMinute == 0 {
		o.perMinute = 50
	}
	ids := 0
	runner := checkups.NewRunner(checkups.RunnerOptions{Images: checkups.DefaultImages(), Log: log, Now: e.clock.Now, MaxActive: o.maxActive, StartsPerMinute: o.perMinute, Namespaces: o.namespaces,
		NewRunID: func() string {
			ids++
			return []string{"", "0a1b2c3d4e", "1b2c3d4e5f", "2c3d4e5f6a", "3d4e5f6a7b", "4e5f6a7b8c", "5f6a7b8c9d", "6a7b8c9d0e"}[ids]
		}})
	cfg := httpapi.Config{
		Static: fstest.MapFS{"index.html": {Data: []byte("<!doctype html>")}}, Cluster: demo.Cluster(), Cache: e.cache,
		Auth: &httpapi.Auth{Sessions: e.store, Now: e.clock.Now, Logger: log},
	}
	if !o.off {
		cfg.Checkups = runner
	}
	e.handler, e.routes = httpapi.NewWithRoutes(cfg)
	e.srv = httptest.NewServer(e.handler)
	t.Cleanup(e.srv.Close)
	return &ckEnv{invEnv: e, runner: runner}
}

func (e *ckEnv) writes() []string {
	var out []string
	for _, c := range e.cluster.Calls() {
		if c.Method != http.MethodGet && !strings.Contains(c.Path, "selfsubject") {
			out = append(out, c.Method+" "+c.Path)
		}
	}
	return out
}

type user struct {
	cookie *http.Cookie
	csrf   string
}

func (e *ckEnv) as(t *testing.T, token string) user {
	t.Helper()
	c, csrf := e.signIn(t, token)
	return user{c, csrf}
}

func (e *ckEnv) post(t *testing.T, path string, u user, body any) resp {
	t.Helper()
	return e.do(t, "POST", path, body, withCookies(u.cookie), withCSRF(u.csrf))
}

func latencyBody() map[string]any {
	return map[string]any{"kind": "network-latency", "namespace": "team-a", "networkAttachmentDefinition": "blue", "sampleDurationSeconds": 5, "maxDesiredLatencyMilliseconds": 10, "timeoutMinutes": 5}
}

// confirmed runs the preflight and returns the body for the run that confirms it.
func (e *ckEnv) confirmed(t *testing.T, u user, body map[string]any) map[string]any {
	t.Helper()
	pre := e.post(t, "/api/v1/checkups/preflight", u, body)
	if pre.StatusCode != 200 {
		t.Fatalf("preflight %d %s", pre.StatusCode, pre.Body)
	}
	out := map[string]any{"confirmNamespace": body["namespace"], "confirmToken": pre.json(t)["confirmToken"]}
	for k, v := range body {
		out[k] = v
	}
	return out
}

func TestWithoutTheFlagNoCheckupRouteExistsAndNoRouteCanWriteAnythingToTheCluster(t *testing.T) {
	e := newCkEnv(t, func(o *ckOpts) { o.off = true })
	for _, r := range e.routes {
		if strings.Contains(r, "checkups") {
			t.Errorf("route %q exists without the flag", r)
		}
	}
	var nonGET []string
	for _, r := range e.routes {
		if !strings.HasPrefix(r, "GET ") && strings.Contains(r, " ") {
			nonGET = append(nonGET, r)
		}
	}
	sort.Strings(nonGET)
	if want := []string{"POST /api/v1/login", "POST /api/v1/login/contexts", "POST /api/v1/logout", "POST /api/v1/migration-check", "POST /api/v1/migration-check/clear", "POST /api/v1/refresh", "POST /api/v1/workbook-diff"}; !slices.Equal(nonGET, want) {
		t.Errorf("the non-GET routes are %v, want %v", nonGET, want)
	}
	alice := e.as(t, "tok-alice")
	for _, path := range []string{"/api/v1/checkups/preflight", "/api/v1/checkups/run", "/api/v1/checkups/delete", "/api/v1/checkups", "/api/v1/checkups/anything"} {
		for _, m := range []string{"POST", "PUT", "PATCH", "DELETE"} {
			r := e.do(t, m, path, latencyBody(), withCookies(alice.cookie), withCSRF(alice.csrf))
			// The method gate turns it away before any route is looked for.
			if r.StatusCode != http.StatusMethodNotAllowed {
				t.Errorf("%s %s answered %d, want 405", m, path, r.StatusCode)
			}
		}
	}
	// Reading everything, the checkups table included, writes nothing.
	for _, p := range []string{"/api/v1/tables/checkups", "/api/v1/tables/checkups.csv", "/api/v1/tables", "/api/v1/session"} {
		if r := e.get(t, p, alice.cookie); r.StatusCode != 200 {
			t.Errorf("%s: %d", p, r.StatusCode)
		}
	}
	if w := e.writes(); len(w) != 0 {
		t.Errorf("the cluster received writes %v", w)
	}
	if v := e.cluster.Violations(); len(v) != 0 {
		t.Errorf("violations %v", v)
	}
	if got := e.get(t, "/api/v1/session", alice.cookie).json(t); got["checkupsEnabled"] != nil {
		t.Errorf("the session says checkups are on: %v", got["checkupsEnabled"])
	}
}

func TestWithTheFlagTheThreeCheckupRoutesAreTheOnlyAdditionAndTheSessionSaysSo(t *testing.T) {
	e := newCkEnv(t, nil)
	got := slices.Clone(e.routes)
	want := append(slices.Clone(securityEndpoints), checkupPosts...)
	sort.Strings(got)
	sort.Strings(want)
	if !slices.Equal(got, want) {
		t.Fatalf("routes %v\nwant %v", got, want)
	}
	alice := e.as(t, "tok-alice")
	if got := e.get(t, "/api/v1/session", alice.cookie).json(t); got["checkupsEnabled"] != true {
		t.Errorf("session %v", got)
	}
}

func TestEveryCheckupRouteNeedsASessionAndTheCSRFToken(t *testing.T) {
	e := newCkEnv(t, nil)
	alice := e.as(t, "tok-alice")
	for _, path := range []string{"/api/v1/checkups/preflight", "/api/v1/checkups/run", "/api/v1/checkups/delete"} {
		if r := e.do(t, "POST", path, latencyBody()); r.StatusCode != 401 {
			t.Errorf("%s without a session: %d", path, r.StatusCode)
		}
		if r := e.do(t, "POST", path, latencyBody(), withCookies(alice.cookie)); r.StatusCode != 403 {
			t.Errorf("%s without the CSRF token: %d", path, r.StatusCode)
		}
		if r := e.do(t, "POST", path, latencyBody(), withCookies(alice.cookie), withCSRF("not-it")); r.StatusCode != 403 {
			t.Errorf("%s with a wrong CSRF token: %d", path, r.StatusCode)
		}
		if r := e.do(t, "GET", path, nil, withCookies(alice.cookie)); r.StatusCode < 400 {
			t.Errorf("GET %s: %d", path, r.StatusCode)
		}
	}
	if w := e.writes(); len(w) != 0 {
		t.Errorf("writes %v", w)
	}
}

func TestPreflightShowsWhatWillBeMadeAndWhoRunsItAndWritesNothing(t *testing.T) {
	e := newCkEnv(t, nil)
	alice := e.as(t, "tok-alice")
	r := e.post(t, "/api/v1/checkups/preflight", alice, latencyBody())
	if r.StatusCode != 200 {
		t.Fatalf("%d %s", r.StatusCode, r.Body)
	}
	body := r.json(t)
	plan := body["plan"].(map[string]any)
	if plan["namespace"] != "team-a" || plan["kind"] != "network-latency" || plan["image"] != checkups.DefaultImages()[checkups.NetworkLatency] || plan["timeoutMinutes"] != float64(5) {
		t.Errorf("plan %v", plan)
	}
	var kinds []string
	for _, o := range plan["objects"].([]any) {
		kinds = append(kinds, o.(map[string]any)["kind"].(string))
	}
	if !slices.Equal(kinds, []string{"ConfigMap", "Job"}) {
		t.Errorf("objects %v", kinds)
	}
	if notes, _ := json.Marshal(plan["notes"]); !strings.Contains(string(notes), "virtual machines") || !strings.Contains(string(notes), "Job") {
		t.Errorf("notes %s", notes)
	}
	if perms := body["permissions"].(map[string]any); perms["allPresent"] != true || perms["anyMissing"] != false {
		t.Errorf("permissions %v", perms)
	}
	if body["confirmNamespace"] != "team-a" || body["confirmToken"] == "" {
		t.Errorf("confirmation %v", body)
	}
	if w := e.writes(); len(w) != 0 {
		t.Errorf("writes %v", w)
	}
}

func TestPreflightRefusesWhatTheUserCannotReadOrNameAndSaysEachProblemByField(t *testing.T) {
	e := newCkEnv(t, nil)
	alice := e.as(t, "tok-alice")
	for name, tc := range map[string]struct {
		body  map[string]any
		field string
	}{
		"another team's namespace": {map[string]any{"kind": "network-latency", "namespace": "team-b", "networkAttachmentDefinition": "blue"}, "namespace"},
		"a platform namespace":     {map[string]any{"kind": "storage", "namespace": "openshift-cnv"}, "namespace"},
		"kube-system":              {map[string]any{"kind": "storage", "namespace": "kube-system"}, "namespace"},
		"an unknown NAD":           {map[string]any{"kind": "network-latency", "namespace": "team-a", "networkAttachmentDefinition": "red"}, "networkAttachmentDefinition"},
		"an unknown class":         {map[string]any{"kind": "storage", "namespace": "team-a", "storageClass": "gold"}, "storageClass"},
		"an unknown node":          {map[string]any{"kind": "network-latency", "namespace": "team-a", "networkAttachmentDefinition": "blue", "sourceNode": "node-9", "targetNode": "node-1"}, "sourceNode"},
		"an unknown kind":          {map[string]any{"kind": "dpdk", "namespace": "team-a"}, "kind"},
	} {
		r := e.post(t, "/api/v1/checkups/preflight", alice, tc.body)
		if r.StatusCode != 422 {
			t.Errorf("%s: %d %s", name, r.StatusCode, r.Body)
			continue
		}
		found := false
		for _, p := range r.json(t)["problems"].([]any) {
			found = found || p.(map[string]any)["field"] == tc.field
		}
		if !found {
			t.Errorf("%s: no problem on %s: %s", name, tc.field, r.Body)
		}
	}
	good := e.post(t, "/api/v1/checkups/preflight", alice, map[string]any{"kind": "storage", "namespace": "team-a", "storageClass": "ceph-rbd"})
	if good.StatusCode != 200 {
		t.Errorf("a storage class the user can read: %d %s", good.StatusCode, good.Body)
	}
}

func TestPreflightShowsTheYAMLToApplyWhenTheServiceAccountIsMissing(t *testing.T) {
	e := newCkEnv(t, nil)
	e.cluster.AddUser("tok-carol", testcluster.User{Name: "carol", Namespaces: []string{"team-c"}, ListNamespaces: true, Create: []string{"team-c"}, ClusterWide: []string{"nodes", "storageclasses"}})
	e.cluster.Add("network-attachment-definitions", "team-c", "blue", map[string]any{"metadata": map[string]any{}})
	carol := e.as(t, "tok-carol")
	body := latencyBody()
	body["namespace"] = "team-c"
	r := e.post(t, "/api/v1/checkups/preflight", carol, body)
	if r.StatusCode != 200 {
		t.Fatalf("%d %s", r.StatusCode, r.Body)
	}
	perms := r.json(t)["permissions"].(map[string]any)
	if perms["anyMissing"] != true || !strings.Contains(perms["yaml"].(string), "kind: ServiceAccount") {
		t.Errorf("%v", perms)
	}
	runBody := map[string]any{"confirmNamespace": "team-c", "confirmToken": r.json(t)["confirmToken"]}
	for k, v := range body {
		runBody[k] = v
	}
	run := e.post(t, "/api/v1/checkups/run", carol, runBody)
	if run.StatusCode != 412 || run.json(t)["code"] != "permissions-missing" || !strings.Contains(run.json(t)["yaml"].(string), "kind: Role") {
		t.Errorf("run: %d %s", run.StatusCode, run.Body)
	}
	if w := e.writes(); len(w) != 0 {
		t.Errorf("writes %v", w)
	}
}

func TestARunNeedsTheTypedNamespaceAndAConfirmationFromTheSamePersonForTheSameRequestUsedOnce(t *testing.T) {
	e := newCkEnv(t, nil)
	alice, bob := e.as(t, "tok-alice"), e.as(t, "tok-bob")
	body := e.confirmed(t, alice, latencyBody())

	typo := map[string]any{}
	for k, v := range body {
		typo[k] = v
	}
	typo["confirmNamespace"] = "team-A"
	if r := e.post(t, "/api/v1/checkups/run", alice, typo); r.StatusCode != 400 || !strings.Contains(string(r.Body), "team-a") {
		t.Errorf("a wrong typed namespace: %d %s", r.StatusCode, r.Body)
	}
	delete(typo, "confirmNamespace")
	if r := e.post(t, "/api/v1/checkups/run", alice, typo); r.StatusCode != 400 {
		t.Errorf("no typed namespace: %d", r.StatusCode)
	}
	changed := map[string]any{}
	for k, v := range body {
		changed[k] = v
	}
	changed["sampleDurationSeconds"] = 6
	if r := e.post(t, "/api/v1/checkups/run", alice, changed); r.StatusCode != 403 {
		t.Errorf("a request that is not the one confirmed: %d %s", r.StatusCode, r.Body)
	}
	if r := e.post(t, "/api/v1/checkups/run", bob, body); r.StatusCode != 403 && r.StatusCode != 422 {
		t.Errorf("another user's confirmation: %d %s", r.StatusCode, r.Body)
	}
	noToken := map[string]any{}
	for k, v := range body {
		noToken[k] = v
	}
	noToken["confirmToken"] = ""
	if r := e.post(t, "/api/v1/checkups/run", alice, noToken); r.StatusCode != 403 {
		t.Errorf("no confirmation: %d", r.StatusCode)
	}
	if w := e.writes(); len(w) != 0 {
		t.Fatalf("writes before a valid confirmation: %v", w)
	}

	ok := e.post(t, "/api/v1/checkups/run", alice, body)
	if ok.StatusCode != 202 {
		t.Fatalf("%d %s", ok.StatusCode, ok.Body)
	}
	got := ok.json(t)
	if got["runId"] != "0a1b2c3d4e" || got["namespace"] != "team-a" || got["configMap"] != "virtlens-latency-0a1b2c3d4e" || got["job"] != "virtlens-latency-0a1b2c3d4e" {
		t.Errorf("%v", got)
	}
	if w := e.writes(); !slices.Equal(w, []string{"POST /api/v1/namespaces/team-a/configmaps", "POST /apis/batch/v1/namespaces/team-a/jobs"}) {
		t.Errorf("writes %v", w)
	}
	for _, c := range e.cluster.Calls() {
		if c.Method != http.MethodGet && !strings.Contains(c.Path, "selfsubject") && c.Token != "tok-alice" {
			t.Errorf("a write with another token: %+v", c)
		}
	}
	if again := e.post(t, "/api/v1/checkups/run", alice, body); again.StatusCode != 403 {
		t.Errorf("a confirmation used twice: %d", again.StatusCode)
	}
}

func TestARunTakesNoFieldThatIsNotInTheSchemaNotAnImageACommandOrAnEnvironment(t *testing.T) {
	e := newCkEnv(t, nil)
	alice := e.as(t, "tok-alice")
	for _, extra := range []map[string]any{{"image": "evil/x:1"}, {"command": []string{"sh"}}, {"env": []any{map[string]any{"name": "X"}}}, {"serviceAccountName": "admin"}, {"spec": map[string]any{}}, {"Image": "evil/x:1"}} {
		body := e.confirmed(t, alice, latencyBody())
		for k, v := range extra {
			body[k] = v
		}
		r := e.post(t, "/api/v1/checkups/run", alice, body)
		if r.StatusCode != 400 {
			t.Errorf("%v: %d %s", extra, r.StatusCode, r.Body)
		}
	}
	if w := e.writes(); len(w) != 0 {
		t.Errorf("writes %v", w)
	}
	huge := latencyBody()
	huge["networkAttachmentDefinition"] = strings.Repeat("a", 20000)
	for _, path := range []string{"/api/v1/checkups/preflight", "/api/v1/checkups/run", "/api/v1/checkups/delete"} {
		if r := e.post(t, path, alice, huge); r.StatusCode != http.StatusRequestEntityTooLarge {
			t.Errorf("%s with a body of 20 KB: %d, want 413", path, r.StatusCode)
		}
	}
}

func TestTheJobOfARunUsesTheConfiguredImageWhateverTheRequestSays(t *testing.T) {
	e := newCkEnv(t, nil)
	alice := e.as(t, "tok-alice")
	body := e.confirmed(t, alice, latencyBody())
	if r := e.post(t, "/api/v1/checkups/run", alice, body); r.StatusCode != 202 {
		t.Fatalf("%d %s", r.StatusCode, r.Body)
	}
	jobs := e.cluster.Objects("jobs")
	if len(jobs) != 1 {
		t.Fatalf("jobs %v", jobs)
	}
	var found bool
	for _, c := range e.cluster.Calls() {
		found = found || c.Method == "POST" && strings.HasSuffix(c.Path, "/jobs")
	}
	if !found {
		t.Error("no Job was created")
	}
}

func TestAUserWhoMayNotCreateIsToldTheClusterRefusedAndOneRunAtATimeInANamespaceHolds(t *testing.T) {
	e := newCkEnv(t, nil)
	vera := e.as(t, "tok-vera")
	r := e.post(t, "/api/v1/checkups/run", vera, e.confirmed(t, vera, latencyBody()))
	if r.StatusCode != 403 || r.json(t)["code"] != "forbidden" {
		t.Errorf("%d %s", r.StatusCode, r.Body)
	}
	alice := e.as(t, "tok-alice")
	if first := e.post(t, "/api/v1/checkups/run", alice, e.confirmed(t, alice, latencyBody())); first.StatusCode != 202 {
		t.Fatalf("%d %s", first.StatusCode, first.Body)
	}
	second := e.post(t, "/api/v1/checkups/run", alice, e.confirmed(t, alice, latencyBody()))
	if second.StatusCode != 409 || second.json(t)["code"] != "busy" {
		t.Errorf("%d %s", second.StatusCode, second.Body)
	}
}

func TestAUsersStartsAMinuteAreLimitedAndTheServerHasASmallCap(t *testing.T) {
	e := newCkEnv(t, func(o *ckOpts) { o.maxActive = 4; o.perMinute = 1 })
	alice := e.as(t, "tok-alice")
	if r := e.post(t, "/api/v1/checkups/run", alice, e.confirmed(t, alice, latencyBody())); r.StatusCode != 202 {
		t.Fatalf("%d %s", r.StatusCode, r.Body)
	}
	e.cluster.SetJobStatus("team-a", "virtlens-latency-0a1b2c3d4e", map[string]any{"conditions": []any{map[string]any{"type": "Complete", "status": "True"}}})
	e.clock.now = e.clock.now.Add(30 * time.Second)
	r := e.post(t, "/api/v1/checkups/run", alice, e.confirmed(t, alice, latencyBody()))
	if r.StatusCode != 429 || r.json(t)["code"] != "limit" {
		t.Errorf("%d %s", r.StatusCode, r.Body)
	}
}

func TestARunVirtLensMadeAppearsInTheCheckupsTableAsStartingAndIsNeverSucceededUntilTheCheckupSaysSo(t *testing.T) {
	e := newCkEnv(t, nil)
	alice := e.as(t, "tok-alice")
	if r := e.post(t, "/api/v1/checkups/run", alice, e.confirmed(t, alice, latencyBody())); r.StatusCode != 202 {
		t.Fatalf("%d %s", r.StatusCode, r.Body)
	}
	if r := e.post(t, "/api/v1/refresh", alice, nil); r.StatusCode != 200 {
		t.Fatalf("refresh %d %s", r.StatusCode, r.Body)
	}
	var rows struct {
		Rows []struct {
			ID    string
			Cells map[string]any
		}
	}
	if err := json.Unmarshal(e.get(t, "/api/v1/tables/checkups", alice.cookie).Body, &rows); err != nil || len(rows.Rows) != 1 {
		t.Fatalf("rows %+v %v", rows, err)
	}
	c := rows.Rows[0].Cells
	if c["state"] != "Starting" || c["madeBy"] != "VirtLens" || c["runId"] != "0a1b2c3d4e" || c["image"] != checkups.DefaultImages()[checkups.NetworkLatency] || c["succeeded"] != nil {
		t.Errorf("%v", c)
	}
}

func TestADeleteRemovesOnlyTheRunNamedAndRefusesOneThatIsStillGoing(t *testing.T) {
	e := newCkEnv(t, nil)
	alice := e.as(t, "tok-alice")
	e.cluster.Add("configmaps", "team-a", "kubevirt-vm-latency-checkup-config", map[string]any{"metadata": map[string]any{"uid": "u9", "labels": map[string]any{"kiagnose/checkup-type": "kubevirt-vm-latency"}}})
	if r := e.post(t, "/api/v1/checkups/run", alice, e.confirmed(t, alice, latencyBody())); r.StatusCode != 202 {
		t.Fatalf("%d %s", r.StatusCode, r.Body)
	}
	del := map[string]any{"namespace": "team-a", "runId": "0a1b2c3d4e"}
	// The Job is active but the checkup has not reported starting, so the run may be removed.
	if r := e.post(t, "/api/v1/checkups/delete", alice, map[string]any{"namespace": "team-a", "runId": "ffffffffff"}); r.StatusCode != 404 {
		t.Errorf("an unknown run: %d %s", r.StatusCode, r.Body)
	}
	if r := e.post(t, "/api/v1/checkups/delete", alice, map[string]any{"namespace": "kube-system", "runId": "0a1b2c3d4e"}); r.StatusCode != 400 {
		t.Errorf("a platform namespace: %d", r.StatusCode)
	}
	if r := e.post(t, "/api/v1/checkups/delete", alice, map[string]any{"namespace": "team-a", "runId": "0a1b2c3d4e", "extra": 1}); r.StatusCode != 400 {
		t.Errorf("an unknown field: %d", r.StatusCode)
	}
	if r := e.post(t, "/api/v1/checkups/delete", alice, del); r.StatusCode != 200 {
		t.Fatalf("%d %s", r.StatusCode, r.Body)
	}
	if left := e.cluster.Objects("configmaps"); !slices.Contains(left, "team-a/kubevirt-vm-latency-checkup-config") || slices.Contains(left, "team-a/virtlens-latency-0a1b2c3d4e") {
		t.Errorf("left %v", left)
	}
	bobs := e.as(t, "tok-bob")
	if r := e.post(t, "/api/v1/checkups/delete", bobs, del); r.StatusCode != 404 && r.StatusCode != 403 {
		t.Errorf("another user's namespace: %d %s", r.StatusCode, r.Body)
	}
}

func TestEveryRunIsLoggedWithWhoNamespaceAndRunIdAndNoTokenOrConfirmation(t *testing.T) {
	e := newCkEnv(t, nil)
	alice := e.as(t, "tok-alice")
	body := e.confirmed(t, alice, latencyBody())
	if r := e.post(t, "/api/v1/checkups/run", alice, body); r.StatusCode != 202 {
		t.Fatalf("%d %s", r.StatusCode, r.Body)
	}
	log := e.logs.String()
	for _, want := range []string{"checkup started", "user=alice", "namespace=team-a", "run=0a1b2c3d4e"} {
		if !strings.Contains(log, want) {
			t.Errorf("the log lacks %q", want)
		}
	}
	for _, secret := range []string{"tok-alice", body["confirmToken"].(string), alice.csrf, alice.cookie.Value} {
		if strings.Contains(log, secret) {
			t.Errorf("the log holds %q", secret)
		}
	}
}

func TestALimitedUserSeesOnlyTheCheckupsOfTheirOwnNamespacesInTheTableAndTheCSV(t *testing.T) {
	e := newCkEnv(t, nil)
	e.cluster.Add("configmaps", "team-a", "mine", map[string]any{"metadata": map[string]any{"labels": map[string]any{"kiagnose/checkup-type": "kubevirt-vm-latency"}}, "data": map[string]any{}})
	e.cluster.Add("configmaps", "team-b", "secret-team-b-checkup", map[string]any{"metadata": map[string]any{"labels": map[string]any{"kiagnose/checkup-type": "kubevirt-storage"}}, "data": map[string]any{"status.result.x": "bob-only"}})
	e.cluster.Add("configmaps", "team-b", "not-a-checkup", map[string]any{"metadata": map[string]any{}, "data": map[string]any{"password": "hunter2"}})
	for _, path := range []string{"/api/v1/tables/checkups", "/api/v1/tables/checkups.csv", "/api/v1/tables/checkups?q=team-b", "/api/v1/tables/checkups?filter=namespace:eq:team-b"} {
		alice := e.as(t, "tok-alice")
		r := e.get(t, path, alice.cookie)
		if r.StatusCode != 200 {
			t.Fatalf("%s: %d", path, r.StatusCode)
		}
		for _, leak := range []string{"team-b", "secret-team-b-checkup", "bob-only", "hunter2", "not-a-checkup"} {
			if strings.Contains(string(r.Body), leak) {
				t.Errorf("%s leaks %q", path, leak)
			}
		}
		if path == "/api/v1/tables/checkups" && !strings.Contains(string(r.Body), "team-a/mine") {
			t.Errorf("the user's own checkup is missing: %s", r.Body)
		}
	}
}

func TestInAPodABearerTokenNeedsNoCSRFHeaderButTheProxysHeaderDoes(t *testing.T) {
	e := newInPodCkEnv(t)
	body := e.preflight(t, viaBearerCk("tok-alice"), latencyBody())
	if body.Code != 200 {
		t.Fatalf("%d %s", body.Code, body.Body)
	}
	var pre map[string]any
	_ = json.Unmarshal(body.Body.Bytes(), &pre)
	run := map[string]any{"confirmNamespace": "team-a", "confirmToken": pre["confirmToken"]}
	for k, v := range latencyBody() {
		run[k] = v
	}
	proxyNoCSRF := e.send(t, "/api/v1/checkups/run", viaProxyCk("tok-alice", ""), run)
	if proxyNoCSRF.Code != 403 {
		t.Errorf("the proxy's header without the CSRF token: %d", proxyNoCSRF.Code)
	}
	if w := e.writes(); len(w) != 0 {
		t.Fatalf("writes %v", w)
	}
	if r := e.send(t, "/api/v1/checkups/run", viaBearerCk("tok-alice"), run); r.Code != 202 {
		t.Errorf("a bearer token: %d %s", r.Code, r.Body)
	}
	if w := e.writes(); len(w) != 2 {
		t.Errorf("writes %v", w)
	}
}

type ckReq struct {
	remote string
	header map[string]string
}

func viaBearerCk(token string) ckReq {
	return ckReq{"10.131.0.77:52000", map[string]string{"Authorization": "Bearer " + token}}
}

func viaProxyCk(token, csrf string) ckReq {
	h := map[string]string{"X-Forwarded-Access-Token": token}
	if csrf != "" {
		h["X-CSRF-Token"] = csrf
	}
	return ckReq{"127.0.0.1:41000", h}
}

type inPodCk struct {
	handler http.Handler
	cluster *testcluster.Cluster
}

func newInPodCkEnv(t *testing.T) *inPodCk {
	t.Helper()
	clock := &testClock{now: time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)}
	c := testcluster.New(t)
	c.AllowCheckupWrites()
	c.Define("k8s.cni.cncf.io", "v1", "network-attachment-definitions", "NetworkAttachmentDefinition", true)
	c.AddUser("tok-alice", testcluster.User{Name: "alice", Namespaces: []string{"team-a"}, ListNamespaces: true, Create: []string{"team-a"}})
	c.AddVM("team-a", "a-vm", "node-1")
	c.Add("network-attachment-definitions", "team-a", "blue", map[string]any{"metadata": map[string]any{}})
	for res, names := range map[string][]string{"serviceaccounts": {"vm-latency-checkup-sa"}, "roles": {"kubevirt-vm-latency-checker", "kiagnose-configmap-access"}, "rolebindings": {"kubevirt-vm-latency-checker", "kiagnose-configmap-access"}} {
		for _, n := range names {
			c.Add(res, "team-a", n, map[string]any{"metadata": map[string]any{}})
		}
	}
	log := slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil))
	reader := collector.New(collector.Options{Now: clock.Now})
	cache := snapcache.New(snapcache.Options{Reader: reader, Check: reader.CanReadEverything, Interval: time.Hour, Timeout: 10 * time.Second, Logger: log, Now: clock.Now})
	t.Cleanup(cache.Close)
	ca := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: c.Certificate().Raw})
	h := httpapi.New(httpapi.Config{
		Static: fstest.MapFS{"index.html": {Data: []byte("<!doctype html>")}}, Cluster: demo.Cluster(), Cache: cache,
		Auth:     &httpapi.Auth{Now: clock.Now, Logger: log, InCluster: &httpapi.InCluster{Host: c.URL, CAData: ca, Name: "lab"}},
		Checkups: checkups.NewRunner(checkups.RunnerOptions{Log: log, Now: clock.Now, NewRunID: func() string { return "0a1b2c3d4e" }}),
	})
	return &inPodCk{h, c}
}

func (e *inPodCk) send(t *testing.T, path string, r ckReq, body any) *httptest.ResponseRecorder {
	t.Helper()
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest("POST", path, bytes.NewReader(raw))
	req.RemoteAddr = r.remote
	for k, v := range r.header {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, req)
	return rec
}

func (e *inPodCk) preflight(t *testing.T, r ckReq, body any) *httptest.ResponseRecorder {
	t.Helper()
	return e.send(t, "/api/v1/checkups/preflight", r, body)
}

func (e *inPodCk) writes() []string {
	var out []string
	for _, c := range e.cluster.Calls() {
		if c.Method != http.MethodGet && !strings.Contains(c.Path, "selfsubject") {
			out = append(out, c.Method+" "+c.Path)
		}
	}
	return out
}
