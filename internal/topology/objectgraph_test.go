package topology_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/objectgraph"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/topology"
)

const focusVM = "data/etl-01"

func withGraph(t *testing.T, r *objectgraph.Result) *topology.Graph {
	t.Helper()
	g, err := topology.Build(demo.Snapshot(), topology.ForVM, focusVM, "", topology.WithObjectGraph(r))
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func obj(kind, ns, name string, children ...objectgraph.Object) objectgraph.Object {
	return objectgraph.Object{Kind: kind, Namespace: ns, Name: name, Children: children}
}

func vmRoot(children ...objectgraph.Object) *objectgraph.Result {
	root := obj("VirtualMachine", "data", "etl-01", children...)
	root.Group = "kubevirt.io"
	return &objectgraph.Result{State: objectgraph.OK, Root: &root}
}

func nodeByID(g *topology.Graph, id string) *topology.Node {
	for i := range g.Nodes {
		if g.Nodes[i].ID == id {
			return &g.Nodes[i]
		}
	}
	return nil
}

func edgeIDs(g *topology.Graph) map[string]string {
	out := map[string]string{}
	for _, e := range g.Edges {
		out[e.Source+">"+e.Target] = e.Label
	}
	return out
}

func asJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func notes(g *topology.Graph) string { return strings.Join(g.Notes, " ") }

func TestAGraphTheClusterReturnsAddsWhatTheSpecDoesNotName(t *testing.T) {
	base := build(t, demo.Snapshot(), topology.ForVM, focusVM, "")
	var claim string
	for _, n := range base.Nodes {
		if n.Kind == "pvc" {
			claim = n.Label
		}
	}
	if claim == "" {
		t.Fatal("the demo VM has no claim in its spec view")
	}
	_, claimName, _ := strings.Cut(claim, "/")
	g := withGraph(t, vmRoot(
		obj("VirtualMachineInstance", "data", "etl-01", obj("Pod", "data", "virt-launcher-etl-01-x7k2p")),
		obj("PersistentVolumeClaim", "data", claimName),
		obj("Secret", "data", "access-key"),
		obj("NetworkAttachmentDefinition", "data", "vlan-10"),
		obj("ControllerRevision", "data", "etl-01-revision"),
	))
	checkWellFormed(t, "object graph", g)

	for id, want := range map[string]struct{ kind, label, detail string }{
		"obj:VirtualMachineInstance:data/etl-01":      {"object", "data/etl-01", "VirtualMachineInstance"},
		"obj:Pod:data/virt-launcher-etl-01-x7k2p":     {"object", "data/virt-launcher-etl-01-x7k2p", "Pod"},
		"secret:data/access-key":                      {"secret", "data/access-key", "secret"},
		"obj:ControllerRevision:data/etl-01-revision": {"object", "data/etl-01-revision", "ControllerRevision"},
	} {
		n := nodeByID(g, id)
		if n == nil {
			t.Errorf("%s is not drawn", id)
			continue
		}
		if n.Kind != want.kind || n.Label != want.label || n.Detail != want.detail || n.Status != topology.StatusNeutral {
			t.Errorf("%s = %+v, want %+v", id, *n, want)
		}
	}
	if n := nodeByID(g, "net:data/vlan-10"); n == nil || n.Kind != "network" || n.Link == nil || n.Link.Table != "nics" {
		t.Errorf("a network attachment definition is the box the spec view draws for a network: %+v", n)
	}
	edges := edgeIDs(g)
	if _, ok := edges["vm:data/etl-01>obj:VirtualMachineInstance:data/etl-01"]; !ok {
		t.Errorf("the instance hangs from the VM: %v", edges)
	}
	if _, ok := edges["obj:VirtualMachineInstance:data/etl-01>obj:Pod:data/virt-launcher-etl-01-x7k2p"]; !ok {
		t.Errorf("the pod hangs from the instance: %v", edges)
	}
	// A claim the spec view already draws is the same box, not a second one.
	count := 0
	for _, n := range g.Nodes {
		if n.ID == "pvc:"+claim {
			count++
		}
	}
	if count != 1 {
		t.Errorf("the claim %s is drawn %d times", claim, count)
	}
	if g.ObjectGraph == nil || g.ObjectGraph.State != "ok" || g.ObjectGraph.Added != 5 {
		t.Errorf("object graph info = %+v, want ok and 5 added", g.ObjectGraph)
	}
	if !strings.Contains(notes(g), "read from the cluster's object graph") || strings.Contains(notes(g), "is not read") {
		t.Errorf("notes %v", g.Notes)
	}
	// What the spec drew is still drawn.
	for _, n := range base.Nodes {
		if nodeByID(g, n.ID) == nil {
			t.Errorf("%s was in the spec view and is gone", n.ID)
		}
	}
}

func TestAnOptionalObjectIsSaidToBeOptional(t *testing.T) {
	o := obj("ControllerRevision", "data", "rev-1")
	o.Optional = true
	s := obj("Secret", "data", "maybe")
	s.Optional = true
	g := withGraph(t, vmRoot(o, s))
	if n := nodeByID(g, "obj:ControllerRevision:data/rev-1"); n == nil || !strings.Contains(n.Detail, "optional") || !strings.Contains(n.Detail, "ControllerRevision") {
		t.Errorf("node %+v", n)
	}
	if n := nodeByID(g, "secret:data/maybe"); n == nil || n.Detail != "secret, optional" {
		t.Errorf("node %+v", n)
	}
}

func TestAClusterScopedObjectIsNamedByItsNameAlone(t *testing.T) {
	g := withGraph(t, vmRoot(obj("StorageClass", "", "fast"), obj("VirtualMachineClusterInstancetype", "", "u1.medium")))
	if n := nodeByID(g, "obj:StorageClass:fast"); n == nil || n.Label != "fast" || n.Detail != "StorageClass" {
		t.Errorf("a storage class %+v", n)
	}
	if n := nodeByID(g, "instancetype:u1.medium"); n == nil || n.Kind != "instanceType" || n.Link == nil {
		t.Errorf("an instance type is the box the spec view draws for it: %+v", n)
	}
}

func TestAClaimOnlyTheGraphNamesIsDrawnWithItsStateFromTheClaimsTable(t *testing.T) {
	var other string
	for _, r := range rows(demo.Snapshot(), "pvcs") {
		if r.Cells["namespace"] == "data" {
			other = r.Cells["name"].(string)
		}
	}
	g := withGraph(t, vmRoot(obj("PersistentVolumeClaim", "data", other), obj("PersistentVolumeClaim", "data", "claim-nobody-can-read")))
	if n := nodeByID(g, "pvc:data/"+other); n == nil || n.Detail == "not known" || n.Link == nil {
		t.Errorf("a claim in the table: %+v", n)
	}
	if n := nodeByID(g, "pvc:data/claim-nobody-can-read"); n == nil || n.Detail != "not known" || n.Status != topology.StatusUnknown {
		t.Errorf("a claim not in the table must read not known, not healthy: %+v", n)
	}
}

func TestEachWayTheGraphWasNotReadLeavesTheSpecViewAndSaysWhy(t *testing.T) {
	spec := withGraph(t, nil)
	for _, c := range []struct {
		name   string
		r      *objectgraph.Result
		state  string
		phrase string
	}{
		{"gate off", &objectgraph.Result{State: objectgraph.Off, Reason: "ObjectGraph feature gate not enabled: Unable to return object graph."}, "off", "feature gate"},
		{"not served", &objectgraph.Result{State: objectgraph.Absent, Reason: "the server could not find the requested resource"}, "absent", "does not serve"},
		{"refused", &objectgraph.Result{State: objectgraph.Refused, Reason: "your rights do not allow reading virtualmachines/objectgraph (subresources.kubevirt.io, verb get)"}, "refused", "your rights do not allow"},
		{"failed", &objectgraph.Result{State: objectgraph.Failed, Reason: "could not build"}, "failed", "could not build"},
		{"not asked", nil, "not_read", "not read"},
	} {
		g := withGraph(t, c.r)
		if asJSON(t, g.Nodes) != asJSON(t, spec.Nodes) || asJSON(t, g.Edges) != asJSON(t, spec.Edges) {
			t.Errorf("%s: the view is not the spec view", c.name)
		}
		if g.ObjectGraph == nil || g.ObjectGraph.State != c.state || g.ObjectGraph.Added != 0 {
			t.Errorf("%s: info %+v", c.name, g.ObjectGraph)
		}
		if !strings.Contains(strings.ToLower(notes(g)), c.phrase) || !strings.Contains(notes(g), "not known") {
			t.Errorf("%s: notes %v", c.name, g.Notes)
		}
		if c.r != nil && c.r.Reason != "" && (g.ObjectGraph == nil || g.ObjectGraph.Reason != c.r.Reason) {
			t.Errorf("%s: the reason is %+v", c.name, g.ObjectGraph)
		}
	}
}

func TestAGraphForAnotherObjectIsNotDrawnAsThisVMs(t *testing.T) {
	other := obj("VirtualMachine", "data", "someone-else", obj("Secret", "data", "theirs"))
	g := withGraph(t, &objectgraph.Result{State: objectgraph.OK, Root: &other})
	if nodeByID(g, "secret:data/theirs") != nil {
		t.Error("another VM's secret is drawn")
	}
	if g.ObjectGraph == nil || g.ObjectGraph.State != "failed" || !strings.Contains(g.ObjectGraph.Reason, "another object") {
		t.Errorf("info %+v", g.ObjectGraph)
	}
}

func TestAGraphLargerThanTheViewCanDrawIsCutAndSaysHowMuchWasLeftOut(t *testing.T) {
	var kids []objectgraph.Object
	for i := 0; i < topology.MaxNodes+50; i++ {
		kids = append(kids, obj("Secret", "data", fmt.Sprintf("s-%d", i)))
	}
	g := withGraph(t, vmRoot(kids...))
	if len(g.Nodes) > topology.MaxNodes {
		t.Fatalf("%d nodes", len(g.Nodes))
	}
	if !strings.Contains(notes(g), "not drawn") {
		t.Errorf("notes %v", g.Notes)
	}
	if g.TotalObjects <= topology.MaxNodes {
		t.Errorf("the total %d does not count what was left out", g.TotalObjects)
	}
	checkWellFormed(t, "cut graph", g)
}

func TestAnObjectTheGraphNamesTwiceIsOneBox(t *testing.T) {
	g := withGraph(t, vmRoot(
		obj("Secret", "data", "k", obj("Pod", "data", "p")),
		obj("ConfigMap", "data", "c", obj("Pod", "data", "p")),
	))
	checkWellFormed(t, "shared child", g)
	e := edgeIDs(g)
	if _, ok := e["secret:data/k>obj:Pod:data/p"]; !ok {
		t.Errorf("edges %v", e)
	}
	if _, ok := e["configMap:data/c>obj:Pod:data/p"]; !ok {
		t.Errorf("edges %v", e)
	}
}

func TestOtherViewsCarryNoObjectGraphState(t *testing.T) {
	g, err := topology.Build(demo.Snapshot(), topology.ByNode, "node-3", "", topology.WithObjectGraph(vmRoot()))
	if err != nil {
		t.Fatal(err)
	}
	if g.ObjectGraph != nil {
		t.Errorf("the node view has object graph info %+v", g.ObjectGraph)
	}
}

// Hand reading is in internal/demo/edge_objectgraph.go: the spec draws the VM,
// node-1, the data volume, its claim and class, the secret, the network and the
// instance type (8 boxes); the recorded graph adds the instance, the launcher pod
// and the revision, and names the other five again.
func TestTheObjectGraphEdgeBundleAddsTheInstancePodAndRevisionAndNothingElse(t *testing.T) {
	s := demo.EdgeBundles()["object-graph"].Snapshot()
	spec, err := topology.Build(s, topology.ForVM, "graph/graph-vm", "", topology.WithObjectGraph(nil))
	if err != nil {
		t.Fatal(err)
	}
	g, err := topology.Build(s, topology.ForVM, "graph/graph-vm", "", topology.WithObjectGraph(s.ObjectGraphs.Of("graph", "graph-vm")))
	if err != nil {
		t.Fatal(err)
	}
	checkWellFormed(t, "edge graph", g)
	if len(spec.Nodes) != 8 {
		t.Errorf("the spec view has %d boxes, want 8", len(spec.Nodes))
	}
	if g.ObjectGraph == nil || g.ObjectGraph.State != "ok" || g.ObjectGraph.Added != 3 || len(g.Nodes) != 11 {
		t.Fatalf("info %+v with %d boxes, want ok, 3 added and 11 boxes", g.ObjectGraph, len(g.Nodes))
	}
	for _, id := range []string{"obj:VirtualMachineInstance:graph/graph-vm", "obj:Pod:graph/virt-launcher-graph-vm-x7k2p", "obj:ControllerRevision:graph/graph-vm-u1.medium-rev1"} {
		if nodeByID(g, id) == nil {
			t.Errorf("%s is not drawn", id)
		}
	}
	// The graph's own line from the data volume to its claim is the spec view's line: one line, not two.
	n := 0
	for _, e := range g.Edges {
		if e.Source == "dv:graph/graph-vm-root" && e.Target == "pvc:graph/graph-vm-root" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("%d lines from the data volume to its claim", n)
	}
}

func TestAGraphNodeInANamespaceTheUserCannotReadIsNotDrawnAndIsCounted(t *testing.T) {
	s := *demo.Snapshot()
	s.Scope = snapshot.Scope{FullRead: false, Namespaces: []string{"data", "other-mine"}}
	hidden := obj("NetworkAttachmentDefinition", "teamx", "secret-net")
	g, err := topology.Build(&s, topology.ForVM, focusVM, "", topology.WithObjectGraph(vmRoot(
		obj("ConfigMap", "other-mine", "mine"),
		obj("Pod", "teamx", "their-pod", obj("Secret", "teamx", "their-secret")),
		hidden,
		obj("VirtualMachineClusterInstancetype", "", "u1.medium"),
	)))
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"obj:Pod:teamx/their-pod", "secret:teamx/their-secret", "net:teamx/secret-net"} {
		if nodeByID(g, id) != nil {
			t.Errorf("%s is drawn for a user who cannot read namespace teamx", id)
		}
	}
	for _, id := range []string{"configMap:other-mine/mine", "instancetype:u1.medium"} {
		if nodeByID(g, id) == nil {
			t.Errorf("%s is not drawn", id)
		}
	}
	if !strings.Contains(notes(g), "3 objects") || !strings.Contains(notes(g), "namespaces you cannot read") {
		t.Errorf("notes %v", g.Notes)
	}
	if strings.Contains(notes(g), "teamx") || strings.Contains(notes(g), "their-pod") {
		t.Errorf("the note names what the user may not read: %v", g.Notes)
	}
	if g.TotalObjects < len(g.Nodes)+3 {
		t.Errorf("total %d does not count the 3 left out", g.TotalObjects)
	}
}

func TestAFullReadUserSeesNodesInAnyNamespace(t *testing.T) {
	g := withGraph(t, vmRoot(obj("Pod", "teamx", "their-pod")))
	if nodeByID(g, "obj:Pod:teamx/their-pod") == nil {
		t.Error("a full-read user does not see the pod")
	}
}

func TestAGraphDeeperThanEightLevelsIsCutAndSaysSo(t *testing.T) {
	leaf := obj("ConfigMap", "data", "level-12")
	chain := leaf
	for i := 11; i >= 1; i-- {
		chain = obj("ConfigMap", "data", fmt.Sprintf("level-%d", i), chain)
	}
	g := withGraph(t, vmRoot(chain))
	if nodeByID(g, "configMap:data/level-8") == nil || nodeByID(g, "configMap:data/level-9") != nil {
		t.Errorf("levels 1 to 8 are drawn and no more: %v", g.Nodes)
	}
	if !strings.Contains(notes(g), "4 more objects") || !strings.Contains(notes(g), "deeper than 8 levels") {
		t.Errorf("notes %v", g.Notes)
	}
}

func TestANodeReachedTwiceIsOneBoxAndItsSubtreeIsCountedOnce(t *testing.T) {
	deep := func() objectgraph.Object {
		c := obj("ConfigMap", "data", "shared-leaf")
		for i := 9; i >= 1; i-- {
			c = obj("ConfigMap", "data", fmt.Sprintf("shared-%d", i), c)
		}
		return c
	}
	g := withGraph(t, vmRoot(obj("Secret", "data", "a", deep()), obj("Secret", "data", "b", deep())))
	checkWellFormed(t, "shared subtree", g)
	// Secret (level 1), then shared-1 to shared-7 fill levels 2 to 8; shared-8, shared-9 and the leaf are cut: 3 objects.
	// The second Secret reaches the same shared-1 and must not count them again.
	if !strings.Contains(notes(g), "3 more objects") {
		t.Errorf("notes %v", g.Notes)
	}
}

func TestEveryGraphIsSaidNotToBeAFullListAndNotToHaveBeenSeenOnACluster(t *testing.T) {
	g := withGraph(t, vmRoot())
	n := notes(g)
	for _, want := range []string{"not a full list of dependencies", "VM snapshots, exports and migrations", "not been checked against a real cluster"} {
		if !strings.Contains(n, want) {
			t.Errorf("the note lacks %q: %v", want, g.Notes)
		}
	}
}

func TestNotServedSaysTheVMMayNoLongerExist(t *testing.T) {
	g := withGraph(t, &objectgraph.Result{State: objectgraph.Absent, Reason: "not found"})
	if !strings.Contains(notes(g), "or the VM no longer exists") {
		t.Errorf("notes %v", g.Notes)
	}
}
