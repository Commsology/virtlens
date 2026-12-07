package collector_test

import (
	"context"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/collector"
)

func TestAFullReadUserReadsThePodsOfEveryNamespaceReducedToTheirClaims(t *testing.T) {
	c := newCluster(t)
	c.Define("", "v1", "pods", "Pod", true)
	pod := func() map[string]any {
		return map[string]any{
			"spec": map[string]any{"nodeName": "n1", "containers": []any{map[string]any{"name": "c", "env": []any{map[string]any{"name": "T", "value": "s3cret"}}}},
				"volumes": []any{map[string]any{"name": "d", "persistentVolumeClaim": map[string]any{"claimName": "data"}}}},
			"status": map[string]any{"phase": "Running", "podIP": "10.0.0.9"},
		}
	}
	c.Add("pods", "a", "app-0", pod())
	c.Add("pods", "b", "app-1", pod())
	c.Add("pods", "openshift-cnv", "virt-handler-x", pod())
	snap, err := collector.New(collector.Options{}).Collect(context.Background(), cfgFor(t, c, "tok-admin"), true)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(names(snap.Pods()), ","); got != "a/app-0,b/app-1,openshift-cnv/virt-handler-x" {
		t.Fatalf("pods %s: every namespace is read", got)
	}
	for _, p := range snap.Pods() {
		if p.Has("spec", "containers") || p.Has("status", "podIP") || p.List("spec", "volumes")[0].Str("persistentVolumeClaim", "claimName") != "data" {
			t.Errorf("a pod was stored beyond its claims: %v", p)
		}
	}
}

func TestALimitedUserReadsPodsOnlyInTheirNamespaces(t *testing.T) {
	c := newCluster(t)
	c.Define("", "v1", "pods", "Pod", true)
	for _, ns := range []string{"a", "b", "c", "openshift-cnv"} {
		c.Add("pods", ns, "p-"+ns, map[string]any{"spec": map[string]any{"nodeName": "n1"}})
	}
	snap, err := collector.New(collector.Options{}).Collect(context.Background(), cfgFor(t, c, "tok-alice"), false)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(names(snap.Pods()), ","); got != "a/p-a,b/p-b" {
		t.Fatalf("pods %s", got)
	}
}
