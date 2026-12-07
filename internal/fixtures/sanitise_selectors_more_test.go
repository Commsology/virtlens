package fixtures_test

import (
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

func sanitiseKinds(t *testing.T, lists ...fixtures.List) (all string, out *fixtures.Bundle) {
	t.Helper()
	b := &fixtures.Bundle{
		Meta:  fixtures.Meta{BundleVersion: fixtures.BundleVersion, ClusterName: "example-cluster", CapturedAt: time.Date(2026, 11, 21, 9, 0, 0, 0, time.UTC), FullRead: true},
		Lists: lists,
	}
	out, err := fixtures.Sanitise(b, fixtures.Identity{ClusterName: "example-cluster", APIHost: "api.example-cluster.example.com:6443"})
	if err != nil {
		t.Fatal(err)
	}
	names, content := written(t, out)
	return strings.ToLower(names + content), out
}

func mustNotSurvive(t *testing.T, all string, words ...string) {
	t.Helper()
	for _, s := range words {
		if i := strings.Index(all, s); i >= 0 {
			t.Errorf("%q survived: ...%s...", s, all[max(0, i-70):min(len(all), i+70)])
		}
	}
}

// A taint's and a toleration's value is a label value the customer chose.
func TestTaintAndTolerationValuesAreReplaced(t *testing.T) {
	all, _ := sanitiseKinds(t,
		fixtures.List{Group: "", Version: "v1", Resource: "nodes", Items: []snapshot.Object{{
			"apiVersion": "v1", "kind": "Node", "metadata": map[string]any{"name": "node-one"},
			"spec": map[string]any{"taints": []any{
				map[string]any{"key": "zq-taint-key", "value": "zq-taint-val", "effect": "NoSchedule"},
				map[string]any{"key": "node.kubernetes.io/unschedulable", "effect": "NoSchedule"}}}}}},
		fixtures.List{Group: "kubevirt.io", Version: "v1", Resource: "virtualmachines", Items: []snapshot.Object{{
			"apiVersion": "kubevirt.io/v1", "kind": "VirtualMachine", "metadata": map[string]any{"name": "vm-one", "namespace": "ns-one"},
			"spec": map[string]any{"template": map[string]any{"spec": map[string]any{"tolerations": []any{
				map[string]any{"key": "zq-taint-key", "operator": "Equal", "value": "zq-tol-val", "effect": "NoSchedule"}}}}}}}})
	mustNotSurvive(t, all, "zq-taint-val", "zq-tol-val")
	if !strings.Contains(all, "node.kubernetes.io/unschedulable") {
		t.Error("a platform taint key was renamed")
	}
}

// A customer's own label key domain is hidden on a plain label, with no selector, no expression and no remediation
// kind to have named it first.
func TestACustomerKeyDomainIsHiddenOnAPlainNodeAndPodLabel(t *testing.T) {
	all, _ := sanitiseKinds(t,
		fixtures.List{Group: "", Version: "v1", Resource: "nodes", Items: []snapshot.Object{{
			"apiVersion": "v1", "kind": "Node", "metadata": map[string]any{"name": "node-one", "labels": map[string]any{"zuluco.example/q": "x", "topology.kubernetes.io/zone": "eu-de-1"}}}}},
		fixtures.List{Group: "", Version: "v1", Resource: "pods", Items: []snapshot.Object{{
			"apiVersion": "v1", "kind": "Pod", "metadata": map[string]any{"name": "pod-one", "namespace": "ns-one", "labels": map[string]any{"zuluco.example/q": "y"}, "annotations": map[string]any{"zulubank.example/note": "n"}}}}})
	mustNotSurvive(t, all, "zuluco", "zulubank")
	if !strings.Contains(all, "topology.kubernetes.io/zone") {
		t.Error("a platform key was renamed")
	}
}

// Each rule of the label rule that is not a replacement has a test that fails when the rule goes: a name the platform
// gives (system-) is kept, an empty value stays empty, and an annotation's value is not a label's.
func TestTheLabelRuleKeepsSystemPriorityClassesAndEmptyValuesAndLeavesAnnotationsAlone(t *testing.T) {
	_, out := sanitiseKinds(t,
		fixtures.List{Group: "", Version: "v1", Resource: "resourcequotas", Items: []snapshot.Object{{
			"apiVersion": "v1", "kind": "ResourceQuota", "metadata": map[string]any{"name": "rq", "namespace": "ns-one"},
			"spec": map[string]any{"scopeSelector": map[string]any{"matchExpressions": []any{
				map[string]any{"scopeName": "PriorityClass", "operator": "In", "values": []any{"system-cluster-critical", "zulu-prio"}}}}}}}},
		fixtures.List{Group: "", Version: "v1", Resource: "services", Items: []snapshot.Object{{
			"apiVersion": "v1", "kind": "Service", "metadata": map[string]any{"name": "svc", "namespace": "ns-one",
				"labels":      map[string]any{"marker": ""},
				"annotations": map[string]any{"note-of-the-team": "plain-annotation-text"}}}}})
	var rq, svc snapshot.Object
	for _, l := range out.Lists {
		for _, o := range l.Items {
			if l.Resource == "resourcequotas" {
				rq = o
			} else {
				svc = o
			}
		}
	}
	vals := rq.Map("spec", "scopeSelector").List("matchExpressions")[0]["values"].([]any)
	if vals[0] != "system-cluster-critical" || vals[1] == "zulu-prio" {
		t.Errorf("priority classes %v: the platform's must stay and the customer's go", vals)
	}
	if v, ok := svc.Map("metadata", "labels")["marker"]; !ok || v != "" {
		t.Errorf("an empty label value came out %q", v)
	}
	if v := svc.Map("metadata", "annotations")["note-of-the-team"]; v != "plain-annotation-text" {
		t.Errorf("an annotation's value is not a label's and stays: %v", v)
	}
}

// Other places a customer's label values, names and ports sit.
func TestOtherSelectorShapesAreReplaced(t *testing.T) {
	all, _ := sanitiseKinds(t,
		fixtures.List{Group: "", Version: "v1", Resource: "pods", Items: []snapshot.Object{{
			"apiVersion": "v1", "kind": "Pod", "metadata": map[string]any{"name": "pod-one", "namespace": "ns-one",
				"ownerReferences": []any{map[string]any{"apiVersion": "zqapps.example/v1", "kind": "ZqWidget", "name": "zq-owner-widget"}}},
			"spec": map[string]any{"affinity": map[string]any{
				"nodeAffinity": map[string]any{"requiredDuringSchedulingIgnoredDuringExecution": map[string]any{"nodeSelectorTerms": []any{map[string]any{
					"matchFields":      []any{map[string]any{"key": "metadata.name", "operator": "In", "values": []any{"zq-field-node"}}},
					"matchExpressions": []any{map[string]any{"key": "kubernetes.io/hostname", "operator": "In", "values": []any{"zq-ghost-node"}}, map[string]any{"key": "topology.kubernetes.io/zone", "operator": "In", "values": []any{"eu-de-1"}}}}}}}}}}}},
		fixtures.List{Group: "networking.k8s.io", Version: "v1", Resource: "networkpolicies", Items: []snapshot.Object{{
			"apiVersion": "networking.k8s.io/v1", "kind": "NetworkPolicy", "metadata": map[string]any{"name": "np", "namespace": "ns-one"},
			"spec": map[string]any{"ingress": []any{map[string]any{"ports": []any{map[string]any{"protocol": "TCP", "port": "zq-metrics-port"}, map[string]any{"protocol": "TCP", "port": float64(8080)}}}}}}}},
		fixtures.List{Group: "monitoring.coreos.com", Version: "v1", Resource: "servicemonitors", Items: []snapshot.Object{{
			"apiVersion": "monitoring.coreos.com/v1", "kind": "ServiceMonitor", "metadata": map[string]any{"name": "sm", "namespace": "ns-one"},
			"spec": map[string]any{"namespaceSelector": map[string]any{"matchNames": []any{"zq-mon-ns"}}}}}},
		fixtures.List{Group: "apps", Version: "v1", Resource: "deployments", Items: []snapshot.Object{{
			"apiVersion": "apps/v1", "kind": "Deployment", "metadata": map[string]any{"name": "dep", "namespace": "ns-one"},
			"status": map[string]any{"selector": "team=zq-sel-team,app.kubernetes.io/part-of=zq-sel-part"}}}})
	mustNotSurvive(t, all, "zq-owner", "zq-field-node", "zq-ghost-node", "zq-metrics-port", "zq-mon-ns", "zq-sel")
	for _, s := range []string{"eu-de-1", "8080"} {
		if !strings.Contains(all, s) {
			t.Errorf("%q must stay", s)
		}
	}
}
