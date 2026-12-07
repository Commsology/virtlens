package demo_test

import (
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/tables"
)

func TestEveryDemoNodeHasANodeNetworkStateAndTheNodeInterfacesTableIsFull(t *testing.T) {
	s := demo.Generate(demo.DefaultSeed)
	states := s.Of("nodenetworkstates.nmstate.io")
	if len(states) != len(s.Nodes()) || len(states) != 6 {
		t.Fatalf("%d states for %d nodes", len(states), len(s.Nodes()))
	}
	tbl, _ := tables.Get("nodeNics")
	if got := len(tbl.Rows(s)); got != 39 {
		t.Errorf("%d interface rows, want 39: nodes 1-4 have 8, node-5 has 5, node-6 has 2", got)
	}
	// The node that the demo's failing policy fails on has no eth1 to bridge.
	for _, r := range tbl.Rows(s) {
		if r.Cells["node"] == "node-6" && r.Cells["name"] == "eth1" {
			t.Error("node-6 has an eth1, so the policy would not fail there")
		}
	}
}

func TestTheDemoBridgeAndPhysicalNetworkNamesMatchTheDemoPolicies(t *testing.T) {
	s := demo.Generate(demo.DefaultSeed)
	policyBridges := map[string]bool{}
	for _, p := range s.Of("nodenetworkconfigurationpolicies.nmstate.io") {
		for _, i := range p.List("spec", "desiredState", "interfaces") {
			if i.Str("type") == "ovs-bridge" {
				policyBridges[i.Str("name")] = true
			}
		}
	}
	found := false
	for _, st := range s.Of("nodenetworkstates.nmstate.io") {
		for _, i := range st.List("status", "currentState", "interfaces") {
			if i.Str("type") == "ovs-bridge" {
				found = true
				if !policyBridges[i.Str("name")] {
					t.Errorf("%s has bridge %s, which no demo policy builds", st.Str("metadata", "name"), i.Str("name"))
				}
			}
		}
	}
	if !found {
		t.Error("no demo node has a bridge")
	}
}

func TestTheDemoHasCDROMsAndOneOfEachKindOfDeviceThatNeedsPermission(t *testing.T) {
	s := demo.Generate(demo.DefaultSeed)
	cd, _ := tables.Get("cdroms")
	if rows := cd.Rows(s); len(rows) != 2 {
		t.Errorf("%d CD-ROMs, want 2", len(rows))
	}
	dev, _ := tables.Get("devices")
	kinds := map[string]int{}
	permitted := map[string]int{}
	for _, r := range dev.Rows(s) {
		kinds[r.Cells["kind"].(string)]++
		permitted[r.Cells["permitted"].(string)]++
	}
	if kinds["GPU"] != 2 || kinds["Host device"] != 1 || kinds["USB client passthrough"] != 1 || len(kinds) != 3 {
		t.Errorf("kinds %v", kinds)
	}
	if permitted["Yes"] != 2 || permitted["No"] != 1 || permitted["Not required"] != 1 {
		t.Errorf("permitted %v: the demo shows one device the cluster no longer permits", permitted)
	}
	if st := dev.State(s); st.Kind != "ok" || strings.Contains(st.Message, "not") {
		t.Errorf("state %+v", st)
	}
}
