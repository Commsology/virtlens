package collector_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/collector"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// A kind with a Select hook is reduced after it is listed, and the hook is run
// once more over the merged lists of a limited user's namespaces, so the cap
// holds across them.
func TestASelectHookReducesTheListAfterItIsReadAndAgainAfterTheNamespacesAreMerged(t *testing.T) {
	var calls int
	k := snapshot.Kind{Group: "example.com", Version: "v1", Resource: "widgets", Namespaced: true,
		Select: func(objs []snapshot.Object, now time.Time) []snapshot.Object {
			calls++
			if len(objs) > 2 {
				objs = objs[:2]
			}
			return objs
		}}
	register(t, k)
	c := newCluster(t)
	c.Define("example.com", "v1", "widgets", "Widget", true)
	for _, n := range []string{"w1", "w2", "w3"} {
		c.Add("widgets", "a", n, map[string]any{"apiVersion": "example.com/v1", "kind": "Widget"})
		c.Add("widgets", "b", n, map[string]any{"apiVersion": "example.com/v1", "kind": "Widget"})
	}
	now := time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC)
	admin, err := collector.New(collector.Options{Now: func() time.Time { return now }}).Collect(context.Background(), cfgFor(t, c, "tok-admin"), true)
	if err != nil {
		t.Fatal(err)
	}
	if len(admin.Of(widgets)) != 2 {
		t.Errorf("full-read: %v", names(admin.Of(widgets)))
	}
	calls = 0
	alice, err := collector.New(collector.Options{Now: func() time.Time { return now }}).Collect(context.Background(), cfgFor(t, c, "tok-alice"), false)
	if err != nil {
		t.Fatal(err)
	}
	if len(alice.Of(widgets)) != 2 || calls < 3 {
		t.Errorf("limited user: %v after %d calls (two lists and the merge)", names(alice.Of(widgets)), calls)
	}
}

func TestEventsOfARealListAreReducedToWhatTheTablesShow(t *testing.T) {
	c := newCluster(t)
	c.Define("", "v1", "events", "Event", true)
	now := time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC)
	add := func(name, kind, obj string, age time.Duration) {
		c.Add("events", "a", name, map[string]any{"apiVersion": "v1", "kind": "Event", "message": "m", "uid": "x",
			"lastTimestamp": now.Add(-age).Format(time.RFC3339), "involvedObject": map[string]any{"kind": kind, "name": obj, "uid": "y"}})
	}
	add("keep", "VirtualMachineInstance", "vm1", time.Hour)
	add("old", "VirtualMachineInstance", "vm1", 30*time.Hour)
	add("pod", "Pod", "web", time.Hour)
	snap, err := collector.New(collector.Options{Now: func() time.Time { return now }}).Collect(context.Background(), cfgFor(t, c, "tok-admin"), true)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(names(snap.Of("events")), ","); got != "a/keep" {
		t.Fatalf("events %s", got)
	}
	if snap.Of("events")[0].Has("uid") || snap.Of("events")[0].Has("involvedObject", "uid") {
		t.Error("an event is stored whole")
	}
}

func TestMoreThanTheCapOfEventsKeepsTheNewest(t *testing.T) {
	c := newCluster(t)
	c.Define("", "v1", "events", "Event", true)
	now := time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC)
	for i := range snapshot.MaxEvents + 20 {
		c.Add("events", "a", fmt.Sprintf("e%05d", i), map[string]any{"apiVersion": "v1", "kind": "Event",
			"lastTimestamp": now.Add(-time.Duration(i) * time.Second).Format(time.RFC3339), "involvedObject": map[string]any{"kind": "VirtualMachine", "name": "vm1"}})
	}
	snap, err := collector.New(collector.Options{Now: func() time.Time { return now }}).Collect(context.Background(), cfgFor(t, c, "tok-admin"), true)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(snap.Of("events")); got != snapshot.MaxEvents {
		t.Fatalf("%d events kept", got)
	}
	last := snap.Of("events")[len(snap.Of("events"))-1].Str("metadata", "name")
	if first := snap.Of("events")[0].Str("metadata", "name"); first != "e00000" || last != fmt.Sprintf("e%05d", snapshot.MaxEvents-1) {
		t.Errorf("kept %s to %s", first, last)
	}
}

func TestCopiedClusterServiceVersionsAreNotListed(t *testing.T) {
	c := newCluster(t)
	c.Define("operators.coreos.com", "v1alpha1", "clusterserviceversions", "ClusterServiceVersion", true)
	c.Add("clusterserviceversions", "openshift-cnv", "hco.v1", map[string]any{"apiVersion": "operators.coreos.com/v1alpha1", "kind": "ClusterServiceVersion"})
	for _, ns := range []string{"a", "b"} {
		c.Add("clusterserviceversions", ns, "global.v1", map[string]any{"apiVersion": "operators.coreos.com/v1alpha1", "kind": "ClusterServiceVersion",
			"metadata": map[string]any{"labels": map[string]any{"olm.copiedFrom": "openshift-operators"}}})
	}
	snap, err := collector.New(collector.Options{}).Collect(context.Background(), cfgFor(t, c, "tok-admin"), true)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(names(snap.Of("clusterserviceversions.operators.coreos.com")), ","); got != "openshift-cnv/hco.v1" {
		t.Fatalf("CSVs %s", got)
	}
}
