package snapshot_test

import (
	"testing"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

func TestNodesAreRegisteredClusterScopedAndNeededForTheFullReadCheck(t *testing.T) {
	k, ok := find(snapshot.ResNodes)
	if !ok || k.Group != "" || k.Version != "v1" || k.Resource != "nodes" || k.Namespaced {
		t.Fatalf("%+v registered %v: nodes are core v1, cluster-scoped, and a user who cannot list them must not share the cluster snapshot", k, ok)
	}
}

func TestAFixedNamespaceKindIsRefusedWhenAnyOfItsReadsIsRefused(t *testing.T) {
	// A limited user has three namespaces; the one read of openshift-cnv failing
	// must not be read as "refused in one of three, so mostly readable".
	defer snapshot.Register(snapshot.Kind{Group: "example.com", Version: "v1", Resource: "fixedns", Namespaced: true, Namespace: "x"})()
	s := &snapshot.Snapshot{Scope: snapshot.Scope{
		Namespaces: []string{"a", "b", "c"},
		Refusals:   []snapshot.Refusal{{Resource: "fixedns.example.com", Namespace: "x", Verb: "list"}},
	}}
	if !s.Refused("fixedns.example.com") {
		t.Fatal("a fixed-namespace kind was refused but Refused says no")
	}
}

func TestNodesAndPodsHaveAccessors(t *testing.T) {
	s := &snapshot.Snapshot{Objects: map[string][]snapshot.Object{
		snapshot.ResNodes: {{"metadata": map[string]any{"name": "n1"}}},
		snapshot.ResPods:  {{"metadata": map[string]any{"name": "p1"}}},
	}}
	if len(s.Nodes()) != 1 || len(s.Pods()) != 1 {
		t.Fatal("accessors do not return the kinds' objects")
	}
}
