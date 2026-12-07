package httpapi_test

import (
	"encoding/json"
	"strings"
	"testing"
)

type topologyResponse struct {
	View         string `json:"view"`
	Focus        string `json:"focus"`
	Title        string `json:"title"`
	State        string `json:"state"`
	TotalObjects int    `json:"totalObjects"`
	HiddenEmpty  int    `json:"hiddenEmpty"`
	Grouped      bool   `json:"grouped"`
	Nodes        []struct {
		ID, Kind, Label, Detail, Status string
		Count                           int
		Link                            *struct {
			Table   string   `json:"table"`
			Filters []string `json:"filters"`
		} `json:"link"`
		Drill *struct{ View, Focus, Namespace string } `json:"drill"`
	} `json:"nodes"`
	Edges []struct{ ID, Source, Target string } `json:"edges"`
	Notes []string                              `json:"notes"`
}

func TestTheNodeViewServesNodesWithTheirVMs(t *testing.T) {
	srv := newDemoServer(t)
	res := get(t, srv.URL+"/api/v1/topology/node", nil)
	b := activityBody(t, res)
	if res.StatusCode != 200 {
		t.Fatalf("%d %s", res.StatusCode, b)
	}
	var g topologyResponse
	if err := json.Unmarshal(b, &g); err != nil {
		t.Fatal(err)
	}
	nodes, vms := 0, 0
	for _, n := range g.Nodes {
		switch n.Kind {
		case "node":
			nodes++
		case "vm":
			vms++
			if n.Link == nil || n.Link.Table != "vms" || len(n.Link.Filters) != 2 {
				t.Errorf("%s opens %+v", n.ID, n.Link)
			}
		}
	}
	if g.View != "node" || g.State != "ok" || nodes != 6 || vms == 0 || len(g.Edges) != vms {
		t.Fatalf("view %q state %q: %d nodes, %d VMs, %d edges", g.View, g.State, nodes, vms, len(g.Edges))
	}
}

func TestTheFocusAndNamespaceParametersNarrowAView(t *testing.T) {
	srv := newDemoServer(t)
	res := get(t, srv.URL+"/api/v1/topology/node?focus=node-3", nil)
	var g topologyResponse
	if err := json.Unmarshal(activityBody(t, res), &g); err != nil {
		t.Fatal(err)
	}
	if g.Focus != "node-3" {
		t.Fatalf("focus %q", g.Focus)
	}
	for _, n := range g.Nodes {
		if n.Kind == "node" && n.Label != "node-3" {
			t.Errorf("a focus on node-3 draws %s", n.Label)
		}
	}
}

func TestTheDependencyViewOfAVM(t *testing.T) {
	srv := newDemoServer(t)
	res := get(t, srv.URL+"/api/v1/topology/vm?focus=data/etl-01", nil)
	var g topologyResponse
	b := activityBody(t, res)
	if res.StatusCode != 200 {
		t.Fatalf("%d %s", res.StatusCode, b)
	}
	if err := json.Unmarshal(b, &g); err != nil {
		t.Fatal(err)
	}
	if len(g.Nodes) < 4 {
		t.Fatalf("%d nodes", len(g.Nodes))
	}
}

func TestTopologyAnswersTheWayTheOtherRoutesDo(t *testing.T) {
	srv := newDemoServer(t)
	for path, want := range map[string]int{
		"/api/v1/topology/colour":                            404,
		"/api/v1/topology/vm":                                400,
		"/api/v1/topology/vm?focus=data/nope":                404,
		"/api/v1/topology/node?focus=nope":                   404,
		"/api/v1/topology/overview":                          200,
		"/api/v1/topology/storage":                           200,
		"/api/v1/topology/namespace?focus=prod":              200,
		"/api/v1/topology/network":                           200,
		"/api/v1/topology/node?focus=node-3&group=prod":      200,
		"/api/v1/topology/node?group=prod":                   400,
		"/api/v1/topology/node?focus=a&focus=b":              400,
		"/api/v1/topology/node?focus=node-3&group=a&group=b": 400,
	} {
		if res := get(t, srv.URL+path, nil); res.StatusCode != want {
			t.Errorf("%s: %d, want %d", path, res.StatusCode, want)
		}
	}
}

func TestALimitedUsersTopologyHoldsNothingOfAnotherTeam(t *testing.T) {
	e := newInvEnv(t, nil)
	alice, _ := e.signIn(t, "tok-alice")
	for _, v := range []string{"overview", "node", "storage", "namespace", "network"} {
		r := e.get(t, "/api/v1/topology/"+v, alice)
		if r.StatusCode != 200 {
			t.Fatalf("%s: %d %s", v, r.StatusCode, r.Body)
		}
		for _, other := range otherTeams {
			if strings.Contains(string(r.Body), other) {
				t.Errorf("%s names %q: %s", v, other, r.Body)
			}
		}
	}
	for _, p := range []string{"/api/v1/topology/vm?focus=team-b/b-vm", "/api/v1/topology/namespace?focus=team-b"} {
		if r := e.get(t, p, alice); r.StatusCode != 404 {
			t.Errorf("%s: %d, want 404", p, r.StatusCode)
		}
	}
	// A limited user cannot list nodes, so a node view is drawn empty with the reason, never with a node (the test cluster does not serve nodes at all).
	var g topologyResponse
	r := e.get(t, "/api/v1/topology/node?focus=node-b", alice)
	if err := json.Unmarshal(r.Body, &g); err != nil || r.StatusCode != 200 || (g.State != "refused" && g.State != "not_installed") || len(g.Nodes) != 0 {
		t.Errorf("a node view for a user who may not list nodes: %d %s", r.StatusCode, r.Body)
	}
}

func TestTheOverviewHidesEmptyStorageClassesUnlessAskedAndSaysHowManyAreHidden(t *testing.T) {
	srv := newDemoServer(t)
	read := func(query string) topologyResponse {
		res := get(t, srv.URL+"/api/v1/topology/overview"+query, nil)
		b := activityBody(t, res)
		if res.StatusCode != 200 {
			t.Fatalf("%s: %d %s", query, res.StatusCode, b)
		}
		var g topologyResponse
		if err := json.Unmarshal(b, &g); err != nil {
			t.Fatal(err)
		}
		return g
	}
	classes := func(g topologyResponse) int {
		n := 0
		for _, node := range g.Nodes {
			if node.Kind == "storageClass" {
				n++
			}
		}
		return n
	}
	hidden, all := read(""), read("?showEmpty=true")
	if hidden.HiddenEmpty != 1 || all.HiddenEmpty != 0 || classes(all) != classes(hidden)+1 {
		t.Fatalf("by default %d classes and %d hidden; on request %d classes and %d hidden", classes(hidden), hidden.HiddenEmpty, classes(all), all.HiddenEmpty)
	}
	res := get(t, srv.URL+"/api/v1/topology/overview?showEmpty=maybe", nil)
	if res.StatusCode != 400 {
		t.Fatalf("showEmpty=maybe answered %d", res.StatusCode)
	}
}
