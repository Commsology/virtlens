package topology_test

import (
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
	"github.com/neil1taylor/virtlens/internal/topology"
)

var (
	bigOnce sync.Once
	bigSnap *snapshot.Snapshot
)

// big is the demo cluster grown to 2 000 VMs over 40 more namespaces.
func big() *snapshot.Snapshot {
	bigOnce.Do(func() { bigSnap = demo.BundleWithVMs(1, 2000).Snapshot() })
	return bigSnap
}

func rows(s *snapshot.Snapshot, table string) []tables.Row {
	t, _ := tables.Get(table)
	return t.Rows(s)
}

func build(t *testing.T, s *snapshot.Snapshot, view, focus, ns string) *topology.Graph {
	t.Helper()
	g, err := topology.Build(s, view, focus, ns)
	if err != nil {
		t.Fatalf("%s focus %q namespace %q: %v", view, focus, ns, err)
	}
	return g
}

func kinds(g *topology.Graph) map[string]int {
	out := map[string]int{}
	for _, n := range g.Nodes {
		out[n.Kind]++
	}
	return out
}

// Objects no table lists: they are drawn and open nothing.
var noTable = map[string]bool{"secret": true, "configMap": true, "serviceAccount": true, "containerDisk": true, "object": true}

func checkWellFormed(t *testing.T, name string, g *topology.Graph) {
	t.Helper()
	ids := map[string]bool{}
	for _, n := range g.Nodes {
		if ids[n.ID] {
			t.Errorf("%s: node %s appears twice", name, n.ID)
		}
		ids[n.ID] = true
		if n.Label == "" || n.Kind == "" || n.Status == "" {
			t.Errorf("%s: node %+v lacks a label, kind or status", name, n)
		}
		if n.Link == nil && n.Drill == nil && !noTable[n.Kind] {
			t.Errorf("%s: node %s opens nothing", name, n.ID)
		}
	}
	edges := map[string]bool{}
	for _, e := range g.Edges {
		if !ids[e.Source] || !ids[e.Target] {
			t.Errorf("%s: edge %s joins a node that is not drawn (%s to %s)", name, e.ID, e.Source, e.Target)
		}
		if edges[e.ID] {
			t.Errorf("%s: edge %s appears twice", name, e.ID)
		}
		edges[e.ID] = true
	}
}

var allViews = []string{topology.Overview, topology.ByNode, topology.ByStorage, topology.ByNS, topology.ByNetwork}

func TestNoViewDrawsMoreThanThreeHundredNodes(t *testing.T) {
	for name, s := range map[string]*snapshot.Snapshot{"demo": demo.Snapshot(), "2000 VMs": big()} {
		for _, v := range allViews {
			g := build(t, s, v, "", "")
			if len(g.Nodes) > topology.MaxNodes {
				t.Errorf("%s %s: %d nodes", name, v, len(g.Nodes))
			}
			checkWellFormed(t, name+" "+v, g)
		}
	}
}

func TestAViewOfAFocusedObjectAlsoStaysUnderTheLimit(t *testing.T) {
	s := big()
	for _, c := range []struct{ view, focus string }{
		{topology.ByNode, "node-1"}, {topology.ByStorage, "ocs-storagecluster-ceph-rbd-virtualization"},
		{topology.ByNS, "prod"}, {topology.ByNS, "ns-03"},
	} {
		g := build(t, s, c.view, c.focus, "")
		if len(g.Nodes) > topology.MaxNodes || len(g.Nodes) < 2 {
			t.Errorf("%s %s: %d nodes", c.view, c.focus, len(g.Nodes))
		}
		checkWellFormed(t, c.view+" "+c.focus, g)
	}
}

func TestASmallClusterIsDrawnWithEveryObjectAndNoGrouping(t *testing.T) {
	s := demo.Snapshot()
	g := build(t, s, topology.ByNode, "", "")
	placed := 0
	for _, r := range rows(s, "vms") {
		if r.Cells["node"] != nil {
			placed++
		}
	}
	k := kinds(g)
	if k["node"] != 6 || k["vm"] != placed || k["group"] != 0 || k["more"] != 0 || g.Grouped {
		t.Fatalf("kinds %v (%d VMs are on a node), grouped %v", k, placed, g.Grouped)
	}
	if g.TotalObjects != len(g.Nodes) {
		t.Fatalf("total %d, drawn %d", g.TotalObjects, len(g.Nodes))
	}
	onNode := map[string]string{}
	for _, r := range rows(s, "vms") {
		if n, ok := r.Cells["node"].(string); ok {
			onNode["vm:"+r.ID] = "node:" + n
		}
	}
	for _, e := range g.Edges {
		if want, ok := onNode[e.Target]; ok && want != e.Source {
			t.Errorf("%s is joined to %s, it runs on %s", e.Target, e.Source, want)
		}
	}
	if len(g.Edges) != placed {
		t.Errorf("%d edges for %d placed VMs", len(g.Edges), placed)
	}
}

// Every VM that runs is either drawn, inside a group, or inside a "+N more": none vanishes.
func TestGroupingAccountsForEveryVMOnANode(t *testing.T) {
	s := big()
	placed := map[string]int{}
	for _, r := range rows(s, "vms") {
		if n, ok := r.Cells["node"].(string); ok {
			placed[n]++
		}
	}
	for _, focus := range []string{"", "node-1", "node-3"} {
		g := build(t, s, topology.ByNode, focus, "")
		if !g.Grouped {
			t.Fatalf("focus %q: %d VMs on nodes and nothing was grouped", focus, len(placed))
		}
		got, want := 0, 0
		for _, n := range g.Nodes {
			switch n.Kind {
			case "vm":
				got++
			case "group", "more":
				got += n.Count
			}
		}
		for node, c := range placed {
			if focus == "" || focus == node {
				want += c
			}
		}
		if got != want {
			t.Errorf("focus %q: the graph accounts for %d VMs, %d are on the nodes", focus, got, want)
		}
	}
}

// A hub with more groups than it has room for hides the smallest: the "+N more" node counts every VM in them.
func TestWhenGroupsAreHiddenTheMoreNodeCountsEveryVMInThem(t *testing.T) {
	s := demo.BundleWithVMsIn(1, 6000, 499).Snapshot()
	placed := map[string]int{}
	for _, r := range rows(s, "vms") {
		if n, ok := r.Cells["node"].(string); ok {
			placed[n]++
		}
	}
	for _, focus := range []string{"node-1", "node-4"} {
		g := build(t, s, topology.ByNode, focus, "")
		got, more := 0, 0
		for _, n := range g.Nodes {
			switch n.Kind {
			case "vm":
				got++
			case "group":
				got += n.Count
			case "more":
				got += n.Count
				more += n.Count
			}
		}
		if len(g.Nodes) > topology.MaxNodes || more == 0 || got != placed[focus] {
			t.Errorf("%s: %d nodes, %d hidden, %d of %d VMs accounted for", focus, len(g.Nodes), more, got, placed[focus])
		}
	}
}

func TestEveryGroupLinkOpensTheTableWithExactlyTheRowsItStandsFor(t *testing.T) {
	s := big()
	g := build(t, s, topology.ByNode, "", "")
	checked := map[string]int{}
	for _, n := range g.Nodes {
		if n.Link == nil || (n.Kind != "group" && n.Kind != "vm" && n.Kind != "node") {
			continue
		}
		tbl, ok := tables.Get(n.Link.Table)
		if !ok {
			t.Fatalf("%s links to a table that does not exist: %s", n.ID, n.Link.Table)
		}
		q, err := tables.ParseQuery(tbl, url.Values{"filter": n.Link.Filters, "pageSize": {"1"}})
		if err != nil {
			t.Fatalf("%s: %v (%v)", n.ID, err, n.Link.Filters)
		}
		got := tbl.Run(s, q).Total
		want := map[string]int{"vm": 1, "node": 1, "group": n.Count}[n.Kind]
		if got != want {
			t.Errorf("%s: its link %v opens %d rows, it stands for %d", n.ID, n.Link.Filters, got, want)
		}
		checked[n.Kind]++
	}
	if checked["group"] == 0 || checked["node"] != 6 {
		t.Fatalf("checked %v", checked)
	}
}

func TestAGroupDrillsToTheVMsOfThatNamespaceOnThatNode(t *testing.T) {
	s := big()
	var group *topology.Node
	for _, n := range build(t, s, topology.ByNode, "", "").Nodes {
		if n.Kind == "group" && n.Drill != nil {
			group = &n
			break
		}
	}
	if group == nil {
		t.Fatal("no group drills anywhere")
	}
	d := group.Drill
	g := build(t, s, d.View, d.Focus, d.Group)
	vms := 0
	for _, n := range g.Nodes {
		if n.Kind == "vm" {
			vms++
			if !strings.Contains(n.Link.Filters[0]+n.Link.Filters[1], d.Group) {
				t.Errorf("%s is not in %s", n.ID, d.Group)
			}
		}
		if n.Kind == "group" {
			t.Errorf("a drill into one namespace shows a group: %+v", n)
		}
	}
	if vms+moreCount(g) != group.Count {
		t.Fatalf("the group said %d VMs, its drill shows %d and %d more", group.Count, vms, moreCount(g))
	}
}

func moreCount(g *topology.Graph) int {
	c := 0
	for _, n := range g.Nodes {
		if n.Kind == "more" {
			c += n.Count
		}
	}
	return c
}

func TestANamespaceOfAThousandVMsIsGroupedByStatusAndTheBiggestGroupShowsMore(t *testing.T) {
	s := demo.BundleWithVMsIn(1, 1050, 1).Snapshot() // the 1 000 copies share ns-00
	g := build(t, s, topology.ByNS, "ns-00", "")
	total := 0
	for _, n := range g.Nodes {
		if n.Kind == "group" {
			total += n.Count
		}
	}
	if !g.Grouped || total != 1000 {
		t.Fatalf("grouped %v, the groups hold %d of 1000", g.Grouped, total)
	}
	g = build(t, s, topology.ByNS, "ns-00", "Running")
	vms, hidden := 0, 0
	for _, n := range g.Nodes {
		switch n.Kind {
		case "vm":
			vms++
		case "more":
			hidden = n.Count
			if n.Link == nil || n.Link.Table != "vms" || strings.Join(n.Link.Filters, " ") != "namespace:eq:ns-00 status:eq:Running" {
				t.Errorf("a +N more node must open the VMs table for the group: %+v", n.Link)
			}
			if n.Drill != nil {
				t.Errorf("there is nothing left to drill into: %+v", n.Drill)
			}
		}
	}
	if len(g.Nodes) > topology.MaxNodes || hidden == 0 || vms+hidden != 834 {
		t.Fatalf("%d nodes: %d VMs drawn, %d hidden, 834 running in the namespace", len(g.Nodes), vms, hidden)
	}
}

// A group is as bad as its worst member: a pending claim among bound ones makes its group a warning.
func TestAGroupTakesTheWorstStatusOfWhatItHolds(t *testing.T) {
	s := big()
	var class string
	for _, r := range rows(s, "pvcs") {
		if r.ID == "dev/pending-01-rootdisk" {
			class, _ = r.Cells["storageClass"].(string)
		}
	}
	if class == "" {
		t.Fatal("the demo has no pending claim in dev")
	}
	g := build(t, s, topology.ByStorage, class, "")
	for _, n := range g.Nodes {
		if n.Kind == "group" && n.Label == "dev" {
			if n.Status != topology.StatusWarning {
				t.Fatalf("dev's claims in %s, one of them pending, are drawn %s", class, n.Status)
			}
			return
		}
	}
	t.Fatalf("no group for dev under %s", class)
}

func TestAVMNodeDrillsToWhatItDependsOn(t *testing.T) {
	s := demo.Snapshot()
	for _, v := range []string{topology.ByNode, topology.ByStorage, topology.ByNS, topology.ByNetwork} {
		found := false
		for _, n := range build(t, s, v, "", "").Nodes {
			if n.Kind != "vm" {
				continue
			}
			found = true
			if n.Drill == nil || n.Drill.View != topology.ForVM || n.Drill.Focus != strings.TrimPrefix(n.ID, "vm:") {
				t.Errorf("%s: %s drills to %+v", v, n.ID, n.Drill)
			}
			if _, err := topology.Build(s, n.Drill.View, n.Drill.Focus, ""); err != nil {
				t.Errorf("%s: the drill of %s does not open: %v", v, n.ID, err)
			}
		}
		if !found {
			t.Errorf("%s draws no VM", v)
		}
	}
}

func TestStatusColoursComeFromTheObjectsState(t *testing.T) {
	g := build(t, demo.Snapshot(), topology.ByNode, "", "")
	want := map[string]string{"Running": "ok", "Stopped": "off", "Migrating": "warning", "DataVolumeError": "error"}
	seen := map[string]bool{}
	for _, n := range g.Nodes {
		if n.Kind != "vm" {
			continue
		}
		if w, ok := want[n.Detail]; ok {
			seen[n.Detail] = true
			if n.Status != w {
				t.Errorf("%s is %s and drawn %s, want %s", n.ID, n.Detail, n.Status, w)
			}
		}
	}
	if !seen["Running"] || !seen["Migrating"] {
		t.Fatalf("saw %v", seen)
	}
}

func TestVMsWithNoNodeAreCountedInANoteNotDropped(t *testing.T) {
	s := demo.Snapshot()
	none := 0
	for _, r := range rows(s, "vms") {
		if r.Cells["node"] == nil {
			none++
		}
	}
	g := build(t, s, topology.ByNode, "", "")
	if none == 0 || len(g.Notes) == 0 || !strings.Contains(strings.Join(g.Notes, " "), "not on a node") {
		t.Fatalf("%d VMs have no node; notes %v", none, g.Notes)
	}
}

func TestTheStorageViewJoinsClassToClaimToVM(t *testing.T) {
	s := demo.Snapshot()
	g := build(t, s, topology.ByStorage, "", "")
	k := kinds(g)
	// Four classes and the hostpath class of data/etl-01's spool disk (T50).
	if k["storageClass"] != 5 || k["pvc"] == 0 || k["vm"] == 0 {
		t.Fatalf("kinds %v", k)
	}
	byID := map[string]topology.Node{}
	for _, n := range g.Nodes {
		byID[n.ID] = n
	}
	classOf := map[string]string{}
	for _, r := range rows(s, "pvcs") {
		if sc, ok := r.Cells["storageClass"].(string); ok {
			classOf["pvc:"+r.ID] = "sc:" + sc
		}
	}
	for _, e := range g.Edges {
		if byID[e.Target].Kind == "pvc" && classOf[e.Target] != e.Source {
			t.Errorf("%s hangs under %s, its class is %s", e.Target, e.Source, classOf[e.Target])
		}
		if byID[e.Target].Kind == "vm" && byID[e.Source].Kind != "pvc" {
			t.Errorf("a VM hangs under %s", e.Source)
		}
	}
}

func TestTheNetworkViewJoinsEachNetworkToItsVMs(t *testing.T) {
	s := demo.Snapshot()
	g := build(t, s, topology.ByNetwork, "", "")
	k := kinds(g)
	if k["network"] < 2 || k["vm"] == 0 {
		t.Fatalf("kinds %v", k)
	}
	vms := map[string]bool{}
	for _, e := range g.Edges {
		vms[e.Target] = true
	}
	for _, r := range rows(s, "nics") {
		if !vms["vm:"+r.Cells["namespace"].(string)+"/"+r.Cells["vm"].(string)] {
			t.Errorf("%v has an interface and is not on any network", r.ID)
		}
	}
}

func TestTheOverviewHasOneHubPerNamespaceNodeClassAndNetwork(t *testing.T) {
	g, err := topology.Build(demo.Snapshot(), topology.Overview, "", "", topology.WithEmptyStorageClasses())
	if err != nil {
		t.Fatal(err)
	}
	k := kinds(g)
	if k["node"] != 6 || k["storageClass"] != 5 || k["namespace"] < 4 || k["network"] < 2 {
		t.Fatalf("kinds %v", k)
	}
	for _, n := range g.Nodes {
		if n.Drill == nil {
			t.Errorf("hub %s cannot be drilled into", n.ID)
		}
	}
}

func TestTheOverviewTrimsEachKindOfHubAndSaysHowManyAreHidden(t *testing.T) {
	s := big()
	g := build(t, s, topology.Overview, "", "")
	hidden := 0
	for _, n := range g.Nodes {
		if n.Kind == "more" {
			hidden += n.Count
		}
	}
	nspaces := map[string]bool{}
	for _, r := range rows(s, "vms") {
		nspaces[r.Cells["namespace"].(string)] = true
	}
	if k := kinds(g); k["namespace"]+hidden < len(nspaces) {
		t.Fatalf("%d namespaces, %d drawn, %d said to be hidden", len(nspaces), k["namespace"], hidden)
	}
}

func classesDrawn(g *topology.Graph) []string {
	var out []string
	for _, n := range g.Nodes {
		if n.Kind == "storageClass" {
			out = append(out, n.Label)
		}
	}
	return out
}

func TestTheOverviewLeavesOutStorageClassesWithNoClaimsAndSaysHowMany(t *testing.T) {
	s := demo.Snapshot()
	g := build(t, s, topology.Overview, "", "")
	for _, n := range g.Nodes {
		if n.Kind == "storageClass" && n.Detail == "0 claims" {
			t.Errorf("%s has no claims and is drawn", n.Label)
		}
	}
	all, err := topology.Build(s, topology.Overview, "", "", topology.WithEmptyStorageClasses())
	if err != nil {
		t.Fatal(err)
	}
	if g.HiddenEmpty != 1 || len(classesDrawn(g))+g.HiddenEmpty != len(classesDrawn(all)) {
		t.Fatalf("%d drawn and %d hidden; asked for all, %d are drawn", len(classesDrawn(g)), g.HiddenEmpty, len(classesDrawn(all)))
	}
}

func TestTheOverviewShowsEmptyStorageClassesOnRequestAndCountsEveryObject(t *testing.T) {
	s := demo.Snapshot()
	hidden := build(t, s, topology.Overview, "", "")
	shown, err := topology.Build(s, topology.Overview, "", "", topology.WithEmptyStorageClasses())
	if err != nil {
		t.Fatal(err)
	}
	if shown.HiddenEmpty != 0 {
		t.Errorf("all are shown and %d are said to be hidden", shown.HiddenEmpty)
	}
	if hidden.TotalObjects != len(hidden.Nodes) || shown.TotalObjects != len(shown.Nodes) || shown.TotalObjects != hidden.TotalObjects+1 {
		t.Fatalf("hidden: %d of %d objects; shown: %d of %d", len(hidden.Nodes), hidden.TotalObjects, len(shown.Nodes), shown.TotalObjects)
	}
}

func TestTheOverviewKeepsEveryStorageClassWhenClaimsCannotBeRead(t *testing.T) {
	s := *demo.Snapshot()
	s.Scope.Refusals = []snapshot.Refusal{{Resource: snapshot.ResPVCs, Verb: "list"}}
	s.Objects = map[string][]snapshot.Object{}
	for k, v := range demo.Snapshot().Objects {
		if k != snapshot.ResPVCs {
			s.Objects[k] = v
		}
	}
	g := build(t, &s, topology.Overview, "", "")
	if g.HiddenEmpty != 0 || len(classesDrawn(g)) != 5 {
		t.Fatalf("%d classes drawn, %d hidden: with no claims readable a class is not known to be empty", len(classesDrawn(g)), g.HiddenEmpty)
	}
}

func TestAVMsDependenciesAreItsNodeClaimsClassesAndNetworks(t *testing.T) {
	s := demo.Snapshot()
	g := build(t, s, topology.ForVM, "data/etl-01", "")
	byKind := map[string][]string{}
	for _, n := range g.Nodes {
		byKind[n.Kind] = append(byKind[n.Kind], n.Label)
	}
	if len(byKind["vm"]) != 1 || len(byKind["node"]) != 1 || byKind["node"][0] != "node-3" {
		t.Fatalf("nodes %v", byKind)
	}
	if len(byKind["pvc"]) == 0 || len(byKind["storageClass"]) == 0 || len(byKind["network"]) == 0 {
		t.Fatalf("nodes %v", byKind)
	}
	checkWellFormed(t, "vm", g)
	for _, n := range g.Nodes {
		if n.Kind == "vm" && (n.Link == nil || n.Link.Table != "vms") {
			t.Errorf("the VM opens %+v", n.Link)
		}
	}
}

func TestADependencyViewNeedsAVMThatExists(t *testing.T) {
	s := demo.Snapshot()
	if _, err := topology.Build(s, topology.ForVM, "", ""); err != topology.ErrFocusRequired {
		t.Errorf("no focus: %v", err)
	}
	if _, err := topology.Build(s, topology.ForVM, "data/nope", ""); err != topology.ErrNotFound {
		t.Errorf("a VM that is not there: %v", err)
	}
	if _, err := topology.Build(s, topology.ForVM, "nope", ""); err != topology.ErrNotFound {
		t.Errorf("a focus that is not namespace/name: %v", err)
	}
	if _, err := topology.Build(s, "colour", "", ""); err != topology.ErrUnknownView {
		t.Errorf("unknown view: %v", err)
	}
	if _, err := topology.Build(s, topology.ByNode, "no-such-node", ""); err != topology.ErrNotFound {
		t.Errorf("a node that is not there: %v", err)
	}
}

func TestTheDataVolumeToClaimLineSaysItIsInferredFromTheName(t *testing.T) {
	g := build(t, demo.Snapshot(), topology.ForVM, "data/etl-01", "")
	found := false
	for _, e := range g.Edges {
		if strings.HasPrefix(e.Source, "dv:") && strings.HasPrefix(e.Target, "pvc:") {
			found = true
			if !strings.Contains(e.Label, "same name") {
				t.Errorf("the line %s says %q", e.ID, e.Label)
			}
		}
	}
	if !found || !strings.Contains(strings.Join(g.Notes, " "), "joined to the claim of the same name") {
		t.Fatalf("a data volume line was found: %v; notes %v", found, g.Notes)
	}
}

func TestAStopedVMsDependenciesDoNotInventANode(t *testing.T) {
	g := build(t, demo.Snapshot(), topology.ForVM, "data/archive-01", "")
	for _, n := range g.Nodes {
		if n.Kind == "node" {
			t.Fatalf("a stopped VM is drawn on %s", n.Label)
		}
	}
	if !strings.Contains(strings.Join(g.Notes, " "), "not running") {
		t.Fatalf("notes %v", g.Notes)
	}
}

func TestAClaimNobodyMayReadIsDrawnAsNotKnownNotAsHealthy(t *testing.T) {
	s := *demo.Snapshot()
	s.Scope.Refusals = append(append([]snapshot.Refusal(nil), s.Scope.Refusals...), snapshot.Refusal{Resource: snapshot.ResPVCs, Verb: "list"})
	s.Objects = map[string][]snapshot.Object{}
	for k, v := range demo.Snapshot().Objects {
		if k != snapshot.ResPVCs {
			s.Objects[k] = v
		}
	}
	g := build(t, &s, topology.ForVM, "data/etl-01", "")
	claims := 0
	for _, n := range g.Nodes {
		if n.Kind == "storageClass" {
			t.Errorf("%s is drawn although claims cannot be read", n.ID)
		}
		if n.Kind == "pvc" {
			claims++
			if n.Status != topology.StatusUnknown || n.Detail != "not known" {
				t.Errorf("%s is drawn %s, %q although it could not be read", n.ID, n.Status, n.Detail)
			}
		}
	}
	if claims == 0 {
		t.Error("the VM's own spec names a claim and it is not drawn")
	}
	if !strings.Contains(strings.Join(g.Notes, " "), "persistentvolumeclaims") {
		t.Fatalf("notes %v", g.Notes)
	}
}

func TestAViewWhoseKindIsRefusedSaysSoAndDrawsNothing(t *testing.T) {
	s := *demo.Snapshot()
	s.Scope.Refusals = []snapshot.Refusal{{Resource: snapshot.ResStorageClasses, Verb: "list"}}
	s.Objects = map[string][]snapshot.Object{}
	for k, v := range demo.Snapshot().Objects {
		if k != snapshot.ResStorageClasses {
			s.Objects[k] = v
		}
	}
	g := build(t, &s, topology.ByStorage, "", "")
	if g.State != "refused" || len(g.Nodes) != 0 || g.Message == "" {
		t.Fatalf("state %q, %d nodes, message %q", g.State, len(g.Nodes), g.Message)
	}
}

func TestTheMoreHubsBoxIsCountedInTheThreeHundred(t *testing.T) {
	s := demo.BundleWithVMsIn(1, 2000, 400).Snapshot() // about 400 namespaces: more hubs than fit
	g := build(t, s, topology.ByNS, "", "")
	spaces := map[string]bool{}
	for _, r := range rows(s, "vms") {
		spaces[r.Cells["namespace"].(string)] = true
	}
	hubs, hidden := 0, 0
	for _, n := range g.Nodes {
		switch n.Kind {
		case "namespace":
			hubs++
		case "more":
			if n.ID == "more:hubs" {
				hidden = n.Count
			}
		}
	}
	if len(g.Nodes) > topology.MaxNodes || hidden == 0 || hubs+hidden != len(spaces) {
		t.Fatalf("%d nodes: %d namespaces drawn and %d said to be hidden, %d in the cluster", len(g.Nodes), hubs, hidden, len(spaces))
	}
}

func TestAGroupNeedsAFocus(t *testing.T) {
	if _, err := topology.Build(demo.Snapshot(), topology.ByNode, "", "prod"); err != topology.ErrGroupNeedsFocus {
		t.Fatalf("%v", err)
	}
}

func TestAnEmptyClusterIsNotAnError(t *testing.T) {
	g := build(t, &snapshot.Snapshot{Scope: snapshot.Scope{FullRead: true}}, topology.ByNode, "", "")
	if len(g.Nodes) != 0 || g.State != "ok" {
		t.Fatalf("state %q, %d nodes", g.State, len(g.Nodes))
	}
}

func TestBuildingEveryViewOfA2000VMClusterIsFast(t *testing.T) {
	s := big()
	for _, v := range allViews {
		build(t, s, v, "", "") // fills the memoised table rows, which other requests share
	}
	start := time.Now()
	for _, v := range allViews {
		if g := build(t, s, v, "", ""); len(g.Nodes) == 0 {
			t.Fatalf("%s is empty", v)
		}
	}
	// About 0.6 s without the race detector and about 2 s with it on a shared machine: the bound is
	// five times that, enough to catch a walk that grew with the square of the VMs.
	if d := time.Since(start); d > 10*time.Second {
		t.Fatalf("five views took %v", d)
	}
}
