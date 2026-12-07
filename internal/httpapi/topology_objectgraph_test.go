package httpapi_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/neil1taylor/virtlens/internal/collector"
	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/httpapi"
	"github.com/neil1taylor/virtlens/internal/objectgraph"
	"github.com/neil1taylor/virtlens/internal/session"
	"github.com/neil1taylor/virtlens/internal/snapcache"
	"github.com/neil1taylor/virtlens/internal/testcluster"
)

type graphView struct {
	State       string `json:"state"`
	ObjectGraph *struct {
		State  string `json:"state"`
		Reason string `json:"reason"`
		Added  int    `json:"added"`
	} `json:"objectGraph"`
	Nodes []struct{ ID, Kind, Label, Detail string } `json:"nodes"`
	Notes []string                                   `json:"notes"`
}

func decodeGraphView(t *testing.T, body []byte) graphView {
	t.Helper()
	var g graphView
	if err := json.Unmarshal(body, &g); err != nil {
		t.Fatalf("%v: %.300s", err, body)
	}
	return g
}

func (g graphView) has(id string) bool {
	for _, n := range g.Nodes {
		if n.ID == id {
			return true
		}
	}
	return false
}

const aVMGraph = `{"objectReference":{"apiGroup":"kubevirt.io","kind":"VirtualMachine","name":"a-vm","namespace":"team-a"},
 "children":[{"objectReference":{"apiGroup":"kubevirt.io","kind":"VirtualMachineInstance","name":"a-vm","namespace":"team-a"},
   "children":[{"objectReference":{"kind":"Pod","name":"virt-launcher-a-vm-abcde","namespace":"team-a"}}]}]}`

// newGraphInvEnv is a live server over a fake cluster whose users are an
// administrator, alice (team-a), and nora (team-a, forbidden the objectgraph
// subresource). The cluster's gate is on when gateOn.
func newGraphInvEnv(t *testing.T, gateOn bool) *invEnv {
	t.Helper()
	e := &invEnv{clock: &testClock{now: time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC)}, logs: &bytes.Buffer{}}
	e.cluster = testcluster.New(t)
	e.cluster.AddUser("tok-admin", testcluster.User{Name: "kube:admin", Groups: []string{"system:cluster-admins"}, All: true})
	e.cluster.AddUser("tok-alice", testcluster.User{Name: "alice", Namespaces: []string{"team-a"}, ListNamespaces: true})
	e.cluster.AddUser("tok-nora", testcluster.User{Name: "nora", Namespaces: []string{"team-a"}, ListNamespaces: true, Forbidden: []string{"virtualmachines/objectgraph"}})
	e.cluster.AddVM("team-a", "a-vm", "node-a")
	e.cluster.AddVM("team-b", "b-vm", "node-b")
	if gateOn {
		e.cluster.AddObjectGraph("team-a", "a-vm", aVMGraph)
		e.cluster.AddObjectGraph("team-b", "b-vm", strings.ReplaceAll(strings.ReplaceAll(aVMGraph, "a-vm", "b-vm"), "team-a", "team-b"))
	}
	e.store = session.NewStore(e.clock.Now)
	log := slog.New(slog.NewTextHandler(e.logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	reader := collector.New(collector.Options{Now: e.clock.Now})
	e.cache = snapcache.New(snapcache.Options{Reader: reader, Check: reader.CanReadEverything, Interval: time.Hour, Timeout: 10 * time.Second,
		Logger: log, Now: e.clock.Now, ObjectGraph: objectgraph.Reader{}})
	t.Cleanup(e.cache.Close)
	e.handler, e.routes = httpapi.NewWithRoutes(httpapi.Config{
		Static: fstest.MapFS{"index.html": {Data: []byte("<!doctype html>")}}, Cluster: demo.Cluster(), Cache: e.cache,
		Auth: &httpapi.Auth{Sessions: e.store, Now: e.clock.Now, Logger: log},
	})
	e.srv = httptest.NewServer(e.handler)
	t.Cleanup(e.srv.Close)
	return e
}

// A graph KubeVirt builds with its own rights can name an object in a namespace
// the caller cannot read.
const leakyGraph = `{"objectReference":{"apiGroup":"kubevirt.io","kind":"VirtualMachine","name":"a-vm","namespace":"team-a"},
 "children":[
  {"objectReference":{"apiGroup":"","kind":"Pod","name":"virt-launcher-a-vm-abcde","namespace":"team-a"}},
  {"objectReference":{"apiGroup":"k8s.cni.cncf.io","kind":"NetworkAttachmentDefinition","name":"teamb-secret-net","namespace":"team-b"},
   "children":[{"objectReference":{"apiGroup":"apps","kind":"ControllerRevision","name":"teamb-rev-9","namespace":"team-b"}}]}
 ]}`

func (e *invEnv) graphCalls(token string) []string {
	var out []string
	for _, c := range e.cluster.Calls() {
		if strings.HasSuffix(c.Path, "/objectgraph") && c.Token == token {
			out = append(out, c.Method+" "+c.Path)
		}
	}
	return out
}

func TestWithTheGateOnTheDependencyViewUsesTheGraphAndReadsItWithTheUsersOwnToken(t *testing.T) {
	e := newGraphInvEnv(t, true)
	alice, _ := e.signIn(t, "tok-alice")
	r := e.get(t, "/api/v1/topology/vm?focus=team-a/a-vm", alice)
	if r.StatusCode != 200 {
		t.Fatalf("%d %s", r.StatusCode, r.Body)
	}
	g := decodeGraphView(t, r.Body)
	if g.ObjectGraph == nil || g.ObjectGraph.State != "ok" || g.ObjectGraph.Added < 2 {
		t.Fatalf("object graph %+v", g.ObjectGraph)
	}
	if !g.has("obj:Pod:team-a/virt-launcher-a-vm-abcde") {
		t.Errorf("the launcher pod the graph names is not drawn: %v", g.Nodes)
	}
	calls := e.graphCalls("tok-alice")
	if len(calls) != 1 || calls[0] != "GET /apis/subresources.kubevirt.io/v1/namespaces/team-a/virtualmachines/a-vm/objectgraph" {
		t.Errorf("calls %v", calls)
	}
	for _, c := range e.cluster.Calls() {
		if strings.HasSuffix(c.Path, "/objectgraph") && c.Token != "tok-alice" {
			t.Errorf("the graph was read with another token: %+v", c)
		}
	}
	if v := e.cluster.Violations(); len(v) != 0 {
		t.Errorf("writes attempted: %v", v)
	}
}

func TestWithTheGateOffTheViewIsTheSpecViewAndSaysTheGateIsOff(t *testing.T) {
	e := newGraphInvEnv(t, false)
	alice, _ := e.signIn(t, "tok-alice")
	r := e.get(t, "/api/v1/topology/vm?focus=team-a/a-vm", alice)
	if r.StatusCode != 200 {
		t.Fatalf("%d %s", r.StatusCode, r.Body)
	}
	g := decodeGraphView(t, r.Body)
	if g.ObjectGraph == nil || g.ObjectGraph.State != "off" || !strings.Contains(g.ObjectGraph.Reason, "feature gate") || g.ObjectGraph.Added != 0 {
		t.Fatalf("object graph %+v", g.ObjectGraph)
	}
	if !g.has("vm:team-a/a-vm") || g.has("obj:Pod:team-a/virt-launcher-a-vm-abcde") {
		t.Errorf("nodes %v", g.Nodes)
	}
	if !strings.Contains(strings.Join(g.Notes, " "), "switched off") {
		t.Errorf("notes %v", g.Notes)
	}
}

func TestAUserForbiddenTheGraphGetsTheSpecViewAndTheReason(t *testing.T) {
	e := newGraphInvEnv(t, true)
	nora, _ := e.signIn(t, "tok-nora")
	r := e.get(t, "/api/v1/topology/vm?focus=team-a/a-vm", nora)
	if r.StatusCode != 200 {
		t.Fatalf("%d %s", r.StatusCode, r.Body)
	}
	g := decodeGraphView(t, r.Body)
	if g.ObjectGraph == nil || g.ObjectGraph.State != "refused" || !strings.Contains(g.ObjectGraph.Reason, "virtualmachines/objectgraph") {
		t.Fatalf("object graph %+v", g.ObjectGraph)
	}
	if g.has("obj:Pod:team-a/virt-launcher-a-vm-abcde") || !g.has("vm:team-a/a-vm") {
		t.Errorf("nodes %v", g.Nodes)
	}
	if !strings.Contains(strings.Join(g.Notes, " "), "not known") {
		t.Errorf("notes %v", g.Notes)
	}
}

func TestAUserCannotMakeTheClusterReadAnotherNamespacesGraph(t *testing.T) {
	e := newGraphInvEnv(t, true)
	alice, _ := e.signIn(t, "tok-alice")
	r := e.get(t, "/api/v1/topology/vm?focus=team-b/b-vm", alice)
	if r.StatusCode != 404 {
		t.Fatalf("%d %s", r.StatusCode, r.Body)
	}
	if calls := e.graphCalls("tok-alice"); len(calls) != 0 {
		t.Errorf("the cluster was asked for another namespace's graph: %v", calls)
	}
	// And a focus that is not a VM name never reaches a path.
	for _, focus := range []string{"team-a/../team-b/b-vm", "team-a/a-vm/x", "team-a/"} {
		if r := e.get(t, "/api/v1/topology/vm?focus="+focus, alice); r.StatusCode != 404 {
			t.Errorf("%s: %d", focus, r.StatusCode)
		}
	}
	if calls := e.graphCalls("tok-alice"); len(calls) != 0 {
		t.Errorf("calls %v", calls)
	}
}

func TestOnlyTheVMViewAsksForTheGraph(t *testing.T) {
	e := newGraphInvEnv(t, true)
	alice, _ := e.signIn(t, "tok-alice")
	for _, v := range []string{"overview", "node", "storage", "namespace", "network"} {
		r := e.get(t, "/api/v1/topology/"+v, alice)
		if r.StatusCode != 200 {
			t.Fatalf("%s: %d", v, r.StatusCode)
		}
		var raw map[string]any
		_ = json.Unmarshal(r.Body, &raw)
		if raw["objectGraph"] != nil {
			t.Errorf("%s carries object graph state %v", v, raw["objectGraph"])
		}
	}
	if calls := e.graphCalls("tok-alice"); len(calls) != 0 {
		t.Errorf("calls %v", calls)
	}
}

func TestInDemoModeTheGraphIsTheBundlesRecordedAnswerOrSaysItWasNotRead(t *testing.T) {
	for name, c := range map[string]struct {
		cfg   httpapi.Config
		focus string
		state string
		pod   bool
	}{
		"a bundle with no recorded graph": {httpapi.Config{Snapshot: demo.Snapshot()}, "data/etl-01", "not_read", false},
		"a bundle with a recorded graph":  {httpapi.Config{Snapshot: demo.EdgeBundles()["object-graph"].Snapshot()}, "graph/graph-vm", "ok", true},
		"another VM of that bundle":       {httpapi.Config{Snapshot: demo.EdgeBundles()["object-graph"].Snapshot()}, "graph/no-record", "not_read", false},
	} {
		c.cfg.Static, c.cfg.Cluster = fstest.MapFS{"index.html": {Data: []byte("x")}}, demo.Cluster()
		srv := httptest.NewServer(httpapi.New(c.cfg))
		res := get(t, srv.URL+"/api/v1/topology/vm?focus="+c.focus, nil)
		body := activityBody(t, res)
		srv.Close()
		if res.StatusCode != 200 {
			t.Fatalf("%s: %d %s", name, res.StatusCode, body)
		}
		g := decodeGraphView(t, body)
		if g.ObjectGraph == nil || g.ObjectGraph.State != c.state {
			t.Errorf("%s: object graph %+v", name, g.ObjectGraph)
		}
		if got := g.has("obj:Pod:graph/virt-launcher-graph-vm-x7k2p"); got != c.pod {
			t.Errorf("%s: pod drawn %v", name, got)
		}
	}
}

func TestAGraphNodeInAnotherTeamsNamespaceNeverReachesALimitedUser(t *testing.T) {
	e := newGraphInvEnv(t, true)
	e.cluster.AddObjectGraph("team-a", "a-vm", leakyGraph)
	alice, _ := e.signIn(t, "tok-alice")
	r := e.get(t, "/api/v1/topology/vm?focus=team-a/a-vm", alice)
	if r.StatusCode != 200 {
		t.Fatalf("%d %s", r.StatusCode, r.Body)
	}
	body := string(r.Body)
	for _, secret := range []string{"team-b", "teamb", "NetworkAttachmentDefinition", "ControllerRevision"} {
		if strings.Contains(body, secret) {
			t.Errorf("the answer holds %q: %s", secret, body)
		}
	}
	g := decodeGraphView(t, r.Body)
	if !g.has("obj:Pod:team-a/virt-launcher-a-vm-abcde") {
		t.Errorf("the pod of the user's own namespace is not drawn: %v", g.Nodes)
	}
	if !strings.Contains(strings.Join(g.Notes, " "), "2 objects in the cluster's object graph are in namespaces you cannot read") {
		t.Errorf("notes %v", g.Notes)
	}
	// A full-read user sees them.
	admin, _ := e.signIn(t, "tok-admin")
	full := string(e.get(t, "/api/v1/topology/vm?focus=team-a/a-vm", admin).Body)
	if !strings.Contains(full, "teamb-secret-net") {
		t.Errorf("a full-read user does not see the node: %s", full)
	}
}
