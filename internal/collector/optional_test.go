package collector_test

import (
	"context"
	"testing"

	"github.com/neil1taylor/virtlens/internal/collector"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/testcluster"
)

func optionalCluster(t *testing.T) *testcluster.Cluster {
	c := newCluster(t)
	c.Define("", "v1", "configmaps", "ConfigMap", true)
	c.Define("batch", "v1", "jobs", "Job", true)
	c.Add("configmaps", "a", "run", map[string]any{"metadata": map[string]any{"labels": map[string]any{"kiagnose/checkup-type": "kubevirt-vm-latency"}}, "data": map[string]any{"status.succeeded": "true"}})
	c.AddVM("a", "vm", "node-1")
	c.AddUser("tok-nocm", testcluster.User{Name: "nora", All: true, Forbidden: []string{"configmaps", "jobs"}})
	return c
}

// A user who may read everything but ConfigMaps and Jobs is full-read; whether they may also read the optional two is a
// second question, answered on its own.
func TestAUserWithoutConfigMapsAndJobsIsStillFullReadAndTheOptionalCheckSaysNo(t *testing.T) {
	c := optionalCluster(t)
	reader := collector.New(collector.Options{})
	ctx := context.Background()
	for token, want := range map[string]bool{"tok-admin": true, "tok-nocm": false} {
		if ok, err := reader.CanReadEverything(ctx, cfgFor(t, c, token)); err != nil || !ok {
			t.Errorf("%s: full-read %v %v", token, ok, err)
		}
		if ok, err := reader.CanReadOptional(ctx, cfgFor(t, c, token)); err != nil || ok != want {
			t.Errorf("%s: optional %v %v, want %v", token, ok, err, want)
		}
	}
}

func TestAFullReadReadWithoutTheOptionalKindsReadsNoConfigMapAndSaysWhyForBoth(t *testing.T) {
	c := optionalCluster(t)
	reader := collector.New(collector.Options{})
	full, err := reader.Collect(context.Background(), cfgFor(t, c, "tok-admin"), true)
	if err != nil || len(full.Of(snapshot.ResConfigMaps)) != 1 {
		t.Fatalf("with them: %v %v", err, len(full.Of(snapshot.ResConfigMaps)))
	}
	calls := len(c.Calls())
	snap, err := reader.Collect(collector.WithoutOptional(context.Background()), cfgFor(t, c, "tok-admin"), true)
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Of(snapshot.ResConfigMaps)) != 0 || len(snap.Of(snapshot.ResJobs)) != 0 {
		t.Errorf("read what the group may not have")
	}
	for _, id := range []string{snapshot.ResConfigMaps, snapshot.ResJobs} {
		if !snap.Refused(id) {
			t.Errorf("%s is not a refusal", id)
		}
	}
	for _, call := range c.Calls()[calls:] {
		if call.Method == "GET" && (len(call.Path) > 0 && (contains(call.Path, "/configmaps") || contains(call.Path, "/jobs"))) {
			t.Errorf("the cluster was asked for %s", call.Path)
		}
	}
	if len(snap.Of(snapshot.ResVMs)) == 0 {
		t.Errorf("everything else is still read")
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
