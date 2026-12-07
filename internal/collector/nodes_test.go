package collector_test

import (
	"context"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/collector"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/testcluster"
)

func nodeCluster(t *testing.T) *testcluster.Cluster {
	c := newCluster(t)
	c.Define("", "v1", "nodes", "Node", false)
	c.Define("", "v1", "pods", "Pod", true)
	for _, n := range []string{"10.243.0.5", "10.243.0.6"} {
		c.Add("nodes", "", n, map[string]any{"apiVersion": "v1", "kind": "Node"})
	}
	handler := func() map[string]any { return map[string]any{"labels": map[string]any{"kubevirt.io": "virt-handler"}} }
	c.Add("pods", "openshift-cnv", "virt-handler-aaaaa", map[string]any{"metadata": handler(), "spec": map[string]any{"nodeName": "10.243.0.5", "containers": []any{map[string]any{"name": "virt-handler"}}},
		"status": map[string]any{"phase": "Running", "podIP": "10.128.0.9"}})
	c.Add("pods", "openshift-cnv", "hco-operator-bbbbb", map[string]any{"metadata": map[string]any{"labels": map[string]any{"name": "hyperconverged-cluster-operator"}}})
	c.Add("pods", "a", "somebody-elses-pod", map[string]any{"metadata": handler()})
	return c
}

func TestAFullReadUserReadsNodesAndThePodsOfEveryNamespace(t *testing.T) {
	c := nodeCluster(t)
	snap, err := collector.New(collector.Options{}).Collect(context.Background(), cfgFor(t, c, "tok-admin"), true)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(names(snap.Nodes()), ","); got != "/10.243.0.5,/10.243.0.6" {
		t.Fatalf("nodes %s", got)
	}
	if got := strings.Join(names(snap.Pods()), ","); got != "a/somebody-elses-pod,openshift-cnv/hco-operator-bbbbb,openshift-cnv/virt-handler-aaaaa" {
		t.Fatalf("pods %s: every namespace is read", got)
	}
	for _, p := range snap.Pods() {
		if p.Has("spec", "containers") || p.Has("status", "podIP") {
			t.Fatalf("the pod was stored whole: %v", p)
		}
	}
}

func TestALimitedUserReadsPodsInTheirNamespacesAndIsRefusedNodesNamingThePermission(t *testing.T) {
	c := nodeCluster(t)
	snap, err := collector.New(collector.Options{}).Collect(context.Background(), cfgFor(t, c, "tok-alice"), false)
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Nodes()) != 0 || !snap.Refused(snapshot.ResNodes) {
		t.Fatalf("nodes %d refused %v", len(snap.Nodes()), snap.Refused(snapshot.ResNodes))
	}
	var role string
	for _, r := range snap.Scope.Refusals {
		if r.Resource == snapshot.ResNodes {
			role = r.Role
		}
	}
	if !strings.Contains(role, "list nodes") || !strings.Contains(role, "clusterrole") {
		t.Fatalf("the refusal for nodes does not name the one permission: %q", role)
	}
	if snap.Refused(snapshot.ResPods) || strings.Join(names(snap.Pods()), ",") != "a/somebody-elses-pod" {
		t.Fatalf("pods %v refused %v: alice reads pods in a and b", names(snap.Pods()), snap.Refused(snapshot.ResPods))
	}
}

func TestAUserWhoMayReadTwoNamespacesButNotNodesGetsThosePodsAndANodesRefusal(t *testing.T) {
	c := nodeCluster(t)
	c.AddUser("tok-cnv", testcluster.User{Name: "cnv", Namespaces: []string{"a", "openshift-cnv"}, ListNamespaces: true})
	snap, err := collector.New(collector.Options{}).Collect(context.Background(), cfgFor(t, c, "tok-cnv"), false)
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Pods()) != 3 || snap.Refused(snapshot.ResPods) {
		t.Fatalf("pods %d refused %v", len(snap.Pods()), snap.Refused(snapshot.ResPods))
	}
	if !snap.Refused(snapshot.ResNodes) {
		t.Fatal("nodes were not refused")
	}
}
