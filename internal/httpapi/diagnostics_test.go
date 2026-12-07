package httpapi_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/neil1taylor/virtlens/internal/collector"
	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/diagnostics"
	"github.com/neil1taylor/virtlens/internal/httpapi"
	"github.com/neil1taylor/virtlens/internal/session"
	"github.com/neil1taylor/virtlens/internal/snapcache"
	"github.com/neil1taylor/virtlens/internal/testcluster"
)

const (
	diagUserData = "SECRET-USERDATA-for-a-vm-1c9e"
	diagLogLine  = "launcher says hello"
)

// newDiagEnv is a signed-in server reading a fake cluster with pods, nodes and
// launcher logs: team-a's VM a-vm (with cloud-init in its spec), team-b's b-vm,
// and virt-handler on each node.
func newDiagEnv(t *testing.T) *invEnv {
	t.Helper()
	e := &invEnv{clock: &testClock{now: time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC)}, logs: &bytes.Buffer{}}
	e.cluster = testcluster.New(t)
	e.cluster.Define("", "v1", "nodes", "Node", false).Define("", "v1", "pods", "Pod", true)
	e.cluster.AddUser("tok-admin", testcluster.User{Name: "kube:admin", Groups: []string{"system:cluster-admins"}, All: true})
	e.cluster.AddUser("tok-alice", testcluster.User{Name: "alice", Namespaces: []string{"team-a"}, ListNamespaces: true})
	e.cluster.AddUser("tok-nolog", testcluster.User{Name: "nora", Namespaces: []string{"team-a"}, ListNamespaces: true, Forbidden: []string{"pods/log"}})
	e.cluster.AddVM("team-a", "a-vm", "node-a")
	e.cluster.AddVM("team-b", "b-vm", "node-b")
	e.cluster.Add(testcluster.VMs, "team-a", "a-vm", map[string]any{
		"apiVersion": "kubevirt.io/v1", "kind": "VirtualMachine",
		"spec": map[string]any{"runStrategy": "Always", "template": map[string]any{"spec": map[string]any{"volumes": []any{
			map[string]any{"name": "ci", "cloudInitNoCloud": map[string]any{"userData": diagUserData}},
		}}}},
		"status": map[string]any{"printableStatus": "Running"},
	})
	for _, n := range []string{"node-a", "node-b"} {
		e.cluster.Add("nodes", "", n, map[string]any{"status": map[string]any{"conditions": []any{map[string]any{"type": "Ready", "status": "True"}}}})
	}
	pod := func(ns, name, node, label string) {
		e.cluster.Add("pods", ns, name, map[string]any{
			"metadata": map[string]any{"labels": map[string]any{"kubevirt.io": label}},
			"spec":     map[string]any{"nodeName": node},
			"status":   map[string]any{"phase": "Running"},
		})
		e.cluster.AddPodLog(ns, name, strings.Repeat(diagLogLine+" of "+name+"\n", 3))
	}
	pod("team-a", "virt-launcher-a-vm-abcde", "node-a", "virt-launcher")
	pod("team-b", "virt-launcher-b-vm-abcde", "node-b", "virt-launcher")
	pod("openshift-cnv", "virt-handler-aaaaa", "node-a", "virt-handler")
	e.store = session.NewStore(e.clock.Now)
	log := slog.New(slog.NewTextHandler(e.logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	reader := collector.New(collector.Options{Now: e.clock.Now})
	e.cache = snapcache.New(snapcache.Options{Reader: reader, Check: reader.CanReadEverything, Interval: time.Hour, Timeout: 10 * time.Second, Logger: log, Now: e.clock.Now})
	t.Cleanup(e.cache.Close)
	e.handler, e.routes = httpapi.NewWithRoutes(httpapi.Config{
		Static: fstest.MapFS{"index.html": {Data: []byte("<!doctype html>")}}, Cluster: demo.Cluster(), Cache: e.cache, Version: "1.2.3",
		Auth: &httpapi.Auth{Sessions: e.store, Now: e.clock.Now, Logger: log},
	})
	e.srv = httptest.NewServer(e.handler)
	t.Cleanup(e.srv.Close)
	return e
}

type files map[string]string

// untar reads a tar.gz the way a careful extractor does and fails on anything it would refuse.
func untar(t *testing.T, body []byte) files {
	t.Helper()
	zr, err := gzip.NewReader(bytes.NewReader(body))
	if err != nil {
		t.Fatalf("not a gzip file: %v: %.100q", err, body)
	}
	tr := tar.NewReader(zr)
	out := files{}
	safe := regexp.MustCompile(`^[A-Za-z0-9._-]+(/[A-Za-z0-9._-]+)+$`)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return out
		}
		if err != nil {
			t.Fatalf("tar: %v", err)
		}
		if h.Typeflag != tar.TypeReg || !safe.MatchString(h.Name) || strings.Contains(h.Name, "..") {
			t.Errorf("an entry a careful extractor refuses: %q (%c)", h.Name, h.Typeflag)
		}
		b, _ := io.ReadAll(tr)
		_, rel, _ := strings.Cut(h.Name, "/")
		out[rel] = string(b)
	}
}

func (f files) all() string {
	var sb strings.Builder
	for n, b := range f {
		sb.WriteString(n + "\n" + b + "\n")
	}
	return sb.String()
}

func (f files) manifest(t *testing.T) diagnostics.Manifest {
	t.Helper()
	var m diagnostics.Manifest
	if err := json.Unmarshal([]byte(f["manifest.json"]), &m); err != nil {
		t.Fatalf("manifest: %v", err)
	}
	return m
}

func (f files) logNames() []string {
	var out []string
	for n := range f {
		if strings.HasPrefix(n, "logs/") {
			out = append(out, n)
		}
	}
	return out
}

func TestAUserDownloadsTheirVMsBundleWithTheirOwnTokenAndOnlyWithGET(t *testing.T) {
	e := newDiagEnv(t)
	alice, _ := e.signIn(t, "tok-alice")
	r := e.get(t, "/api/v1/vms/team-a/a-vm/diagnostics", alice)
	if r.StatusCode != 200 {
		t.Fatalf("%d %s", r.StatusCode, r.Body)
	}
	if ct := r.Header.Get("Content-Type"); ct != "application/gzip" {
		t.Errorf("content type %q", ct)
	}
	if cd := r.Header.Get("Content-Disposition"); !regexp.MustCompile(`^attachment; filename="virtlens-diagnostics-vm-team-a-a-vm-[A-Za-z0-9._-]+-\d{8}-\d{4}\.tar\.gz"$`).MatchString(cd) {
		t.Errorf("disposition %q", cd)
	}
	if cc := r.Header.Get("Cache-Control"); cc != "no-store" {
		t.Errorf("cache control %q", cc)
	}
	if r.Header.Get("Content-Encoding") != "" {
		t.Errorf("a tar.gz is not compressed twice, but Content-Encoding is %q", r.Header.Get("Content-Encoding"))
	}
	f := untar(t, r.Body)
	if !strings.Contains(f["objects/virtualmachine.json"], `"a-vm"`) || !strings.Contains(f["logs/virt-launcher-a-vm-abcde.log"], diagLogLine) {
		t.Errorf("the bundle holds %v", mapKeys(f))
	}
	all := f.all()
	for _, never := range []string{"team-b", "b-vm", "node-b", diagUserData, "tok-alice", "Bearer"} {
		if strings.Contains(all, never) {
			t.Errorf("the bundle holds %q", never)
		}
	}
	m := f.manifest(t)
	for _, p := range m.Parts {
		if p.Path == "objects/node.json" && (p.State != diagnostics.StateNotKnown || !strings.Contains(p.Reason, "nodes")) {
			t.Errorf("alice may not list nodes, and the bundle must say so: %+v", p)
		}
	}
	if m.Scope.FullRead || len(m.Scope.Namespaces) != 1 || m.Scope.Namespaces[0] != "team-a" {
		t.Errorf("scope %+v", m.Scope)
	}
	var logCalls int
	for _, c := range e.cluster.Calls() {
		if strings.HasSuffix(c.Path, "/log") {
			logCalls++
			if c.Method != "GET" || c.Token != "tok-alice" || !strings.Contains(c.Query, "tailLines=1000") || c.Path != "/api/v1/namespaces/team-a/pods/virt-launcher-a-vm-abcde/log" {
				t.Errorf("log call %+v", c)
			}
		}
	}
	if logCalls != 1 {
		t.Errorf("%d log calls, want 1", logCalls)
	}
	if v := e.cluster.Violations(); len(v) != 0 {
		t.Errorf("writes: %v", v)
	}
}

func TestAUserWhoMayNotReadLogsGetsTheBundleWithoutThemAndANote(t *testing.T) {
	e := newDiagEnv(t)
	nora, _ := e.signIn(t, "tok-nolog")
	r := e.get(t, "/api/v1/vms/team-a/a-vm/diagnostics", nora)
	if r.StatusCode != 200 {
		t.Fatalf("%d %s", r.StatusCode, r.Body)
	}
	f := untar(t, r.Body)
	if len(f.logNames()) != 0 || strings.Contains(f.all(), diagLogLine) {
		t.Errorf("a log although the cluster refused it: %v", f.logNames())
	}
	if !strings.Contains(f["README.txt"], "pods/log") || !strings.Contains(f["README.txt"], "Logs: none") {
		t.Errorf("README.txt\n%s", f["README.txt"])
	}
	if !strings.Contains(f["objects/virtualmachine.json"], `"a-vm"`) {
		t.Errorf("the rest of the bundle is missing")
	}
}

func TestAFullReadUserDownloadsANodesBundleWithTheVirtHandlerLog(t *testing.T) {
	e := newDiagEnv(t)
	admin, _ := e.signIn(t, "tok-admin")
	r := e.get(t, "/api/v1/nodes/node-a/diagnostics", admin)
	if r.StatusCode != 200 {
		t.Fatalf("%d %s", r.StatusCode, r.Body)
	}
	if cd := r.Header.Get("Content-Disposition"); !strings.Contains(cd, "virtlens-diagnostics-node-node-a-") {
		t.Errorf("disposition %q", cd)
	}
	f := untar(t, r.Body)
	for _, rel := range []string{"objects/node.json", "objects/virt-handler-pods.json", "conditions.json", "findings.json", "logs/virt-handler-aaaaa.log", "manifest.json"} {
		if _, ok := f[rel]; !ok {
			t.Errorf("no %s in %v", rel, mapKeys(f))
		}
	}
	if !f.manifest(t).Scope.FullRead {
		t.Errorf("scope")
	}
	for _, c := range e.cluster.Calls() {
		if strings.HasSuffix(c.Path, "/log") && (c.Method != "GET" || c.Token != "tok-admin" || c.Path != "/api/v1/namespaces/openshift-cnv/pods/virt-handler-aaaaa/log") {
			t.Errorf("log call %+v", c)
		}
	}
	if v := e.cluster.Violations(); len(v) != 0 {
		t.Errorf("writes: %v", v)
	}
}

func TestAnotherTeamsVMAndANodeALimitedUserCannotListAreTheSame404AsAMissingOne(t *testing.T) {
	e := newDiagEnv(t)
	alice, _ := e.signIn(t, "tok-alice")
	for _, c := range []struct{ foreign, missing string }{
		{"/api/v1/vms/team-b/b-vm/diagnostics", "/api/v1/vms/team-a/nothing/diagnostics"},
		{"/api/v1/nodes/node-a/diagnostics", "/api/v1/nodes/nothing/diagnostics"},
	} {
		f, m := e.get(t, c.foreign, alice), e.get(t, c.missing, alice)
		if f.StatusCode != 404 || m.StatusCode != 404 || withoutRequestID(f.Body) != withoutRequestID(m.Body) {
			t.Errorf("%s: %d %s; a missing one: %d %s", c.foreign, f.StatusCode, f.Body, m.StatusCode, m.Body)
		}
	}
}

func TestADiagnosticsRequestNeedsASession(t *testing.T) {
	e := newDiagEnv(t)
	for _, p := range []string{"/api/v1/vms/team-a/a-vm/diagnostics", "/api/v1/nodes/node-a/diagnostics"} {
		if r := e.do(t, "GET", p, nil); r.StatusCode != 401 {
			t.Errorf("%s: %d", p, r.StatusCode)
		}
	}
}

func TestANameThatIsNotAKubernetesNameIsA404NotAFileName(t *testing.T) {
	e := newDiagEnv(t)
	admin, _ := e.signIn(t, "tok-admin")
	for _, p := range []string{"/api/v1/vms/team-a/..%2f..%2fetc/diagnostics", "/api/v1/vms/Team_A/a-vm/diagnostics", "/api/v1/nodes/%2e%2e/diagnostics", "/api/v1/nodes/a%0ab/diagnostics"} {
		if r := e.get(t, p, admin); r.StatusCode != 404 {
			t.Errorf("%s: %d", p, r.StatusCode)
		}
	}
}

func TestTheBundleIsNotCompressedAgainWhenTheBrowserAsksForGzip(t *testing.T) {
	e := newDiagEnv(t)
	admin, _ := e.signIn(t, "tok-admin")
	r := e.do(t, "GET", "/api/v1/vms/team-a/a-vm/diagnostics", nil, withCookies(admin), func(r *http.Request) { r.Header.Set("Accept-Encoding", "gzip") })
	if r.StatusCode != 200 || r.Header.Get("Content-Encoding") != "" {
		t.Fatalf("%d, Content-Encoding %q", r.StatusCode, r.Header.Get("Content-Encoding"))
	}
	if f := untar(t, r.Body); f["manifest.json"] == "" {
		t.Errorf("no manifest")
	}
}

func TestDemoModeServesABundleWhoseLogsAreNotKnownBecauseThereIsNoCluster(t *testing.T) {
	h := httpapi.New(httpapi.Config{Static: fstest.MapFS{"index.html": {Data: []byte("x")}}, Cluster: demo.Cluster(), Snapshot: demo.Snapshot(), Version: "1.2.3"})
	for _, path := range []string{"/api/v1/vms/prod/web-01/diagnostics", "/api/v1/nodes/node-1/diagnostics"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if rec.Code != 200 {
			t.Fatalf("%s: %d %s", path, rec.Code, rec.Body.String())
		}
		f := untar(t, rec.Body.Bytes())
		if len(f.logNames()) != 0 || !strings.Contains(f["README.txt"], "no cluster") {
			t.Errorf("%s: %v\n%s", path, f.logNames(), f["README.txt"])
		}
	}
}

func mapKeys(f files) []string {
	var out []string
	for k := range f {
		out = append(out, k)
	}
	return out
}
