package collector_test

import (
	"context"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/collector"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/testcluster"
)

const widgets = "widgets.example.com"

// A new kind is one registry entry. Nothing below touches the collector.
func register(t *testing.T, k snapshot.Kind) {
	t.Helper()
	t.Cleanup(snapshot.Register(k))
}

var widgetKind = snapshot.Kind{Group: "example.com", Version: "v1", Resource: "widgets", Namespaced: true}

func widgetCluster(t *testing.T) *testcluster.Cluster {
	c := newCluster(t)
	c.Define("example.com", "v1", "widgets", "Widget", true)
	for _, w := range [][2]string{{"a", "w1"}, {"b", "w2"}, {"other", "w3"}} {
		c.Add("widgets", w[0], w[1], map[string]any{
			"apiVersion": "example.com/v1", "kind": "Widget",
			"metadata": map[string]any{"managedFields": []any{map[string]any{"manager": "x"}}},
		})
	}
	return c
}

func TestANewKindIsReadAndStoredByRegisteringItAlone(t *testing.T) {
	register(t, widgetKind)
	c := widgetCluster(t)
	admin, err := collector.New(collector.Options{}).Collect(context.Background(), cfgFor(t, c, "tok-admin"), true)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(names(admin.Of(widgets)), ","); got != "a/w1,b/w2,other/w3" {
		t.Fatalf("full-read widgets %s", got)
	}
	if admin.Of(widgets)[0].Has("metadata", "managedFields") {
		t.Fatal("a registered kind is not trimmed")
	}
	alice, err := collector.New(collector.Options{}).Collect(context.Background(), cfgFor(t, c, "tok-alice"), false)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(names(alice.Of(widgets)), ","); got != "a/w1,b/w2" {
		t.Fatalf("limited user's widgets %s (never another namespace's)", got)
	}
}

func TestAnyRegisteredKindTheClusterDoesNotServeIsMissing(t *testing.T) {
	register(t, widgetKind)
	c := newCluster(t) // does not define widgets
	snap, err := collector.New(collector.Options{}).Collect(context.Background(), cfgFor(t, c, "tok-admin"), true)
	if err != nil {
		t.Fatal(err)
	}
	if !snap.IsMissing(widgets) || snap.IsMissing(snapshot.ResVMs) {
		t.Fatalf("missing %v", snap.Missing)
	}
}

func TestARefusedRegisteredKindIsARefusalNamingOnlyThatKind(t *testing.T) {
	register(t, widgetKind)
	c := widgetCluster(t)
	c.AddUser("tok-nw", testcluster.User{Name: "nw", Namespaces: []string{"a"}, ListNamespaces: true, Forbidden: []string{"widgets"}})
	snap, err := collector.New(collector.Options{}).Collect(context.Background(), cfgFor(t, c, "tok-nw"), false)
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Scope.Refusals) != 1 || snap.Scope.Refusals[0].Resource != widgets || snap.Scope.Refusals[0].Namespace != "a" {
		t.Fatalf("%+v", snap.Scope.Refusals)
	}
	if role := snap.Scope.Refusals[0].Role; !strings.Contains(role, "widgets") || strings.Contains(role, "virtualmachine") {
		t.Fatalf("role %s", role)
	}
}

func TestAClusterScopedKindIsListedOnceNeverPerNamespace(t *testing.T) {
	register(t, snapshot.Kind{Group: "example.com", Version: "v1", Resource: "gadgets"})
	c := newCluster(t)
	c.Define("example.com", "v1", "gadgets", "Gadget", false)
	c.Add("gadgets", "", "g1", map[string]any{"apiVersion": "example.com/v1", "kind": "Gadget"})
	c.AddUser("tok-cw", testcluster.User{Name: "cw", Namespaces: []string{"a", "b"}, ListNamespaces: true, ClusterWide: []string{"gadgets"}})
	snap, err := collector.New(collector.Options{}).Collect(context.Background(), cfgFor(t, c, "tok-cw"), false)
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Of("gadgets.example.com")) != 1 {
		t.Fatalf("gadgets %v", snap.Of("gadgets.example.com"))
	}
	if c.Lists("gadgets") != 1 {
		t.Fatalf("a cluster-scoped kind was listed %d times", c.Lists("gadgets"))
	}
	for _, call := range c.Calls() {
		if strings.Contains(call.Path, "gadgets") && strings.Contains(call.Path, "/namespaces/") {
			t.Fatalf("listed a cluster-scoped kind inside a namespace: %s", call.Path)
		}
	}
}
