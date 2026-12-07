package fixtures_test

import (
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// One rule covers every label and selector in every kind: a label value is replaced unless its key belongs to a
// platform domain, and the values of a matchExpressions entry are replaced the same way. Each object below carries
// values a customer chose (a team, a cost centre, a zone of their own, a two-letter code), under keys with and
// without the customer's own domain, in the shapes the kinds read so far use.
func TestEveryLabelAndSelectorValueOfEveryKindIsReplacedExceptUnderAPlatformDomain(t *testing.T) {
	const dom = "zuluco.example"
	// Each object gets values of its own (the tag), so that no value is hidden only because another object names it.
	labels := func(tag string) map[string]any {
		return map[string]any{dom + "/team": "zulu-payroll-team" + tag, "cost-centre": "zc-4471" + tag, "tier": "zq" + tag, "env": "zulu-staging" + tag}
	}
	exprs := func(tag string) []any {
		return []any{
			map[string]any{"key": dom + "/team", "operator": "In", "values": []any{"zulu-finance" + tag, "zf" + tag}},
			map[string]any{"key": "region", "operator": "NotIn", "values": []any{"zulu-north" + tag}},
			map[string]any{"key": "topology.kubernetes.io/zone", "operator": "In", "values": []any{"eu-de-1"}},
		}
	}
	sel := func(tag string) map[string]any {
		return map[string]any{"matchLabels": labels(tag), "matchExpressions": exprs(tag)}
	}
	item := func(api, kind, name string, spec map[string]any, labels map[string]any) snapshot.Object {
		md := map[string]any{"name": name}
		if labels != nil {
			md["labels"] = labels
		}
		return snapshot.Object{"apiVersion": api, "kind": kind, "metadata": md, "spec": spec}
	}
	list := func(group, version, resource string, items ...snapshot.Object) fixtures.List {
		return fixtures.List{Group: group, Version: version, Resource: resource, Items: items}
	}
	b := &fixtures.Bundle{
		Meta: fixtures.Meta{BundleVersion: fixtures.BundleVersion, ClusterName: "example-cluster", CapturedAt: time.Date(2026, 11, 21, 9, 0, 0, 0, time.UTC), FullRead: true},
		Lists: []fixtures.List{
			list("kubevirt.io", "v1", "virtualmachines", item("kubevirt.io/v1", "VirtualMachine", "vm-one", map[string]any{"template": map[string]any{
				"metadata": map[string]any{"labels": cp(labels(""), "kubevirt.io", "virt-launcher")},
				"spec": map[string]any{"nodeSelector": labels("15"), "affinity": map[string]any{
					"nodeAffinity":    map[string]any{"requiredDuringSchedulingIgnoredDuringExecution": map[string]any{"nodeSelectorTerms": []any{map[string]any{"matchExpressions": exprs("a")}}}},
					"podAntiAffinity": map[string]any{"requiredDuringSchedulingIgnoredDuringExecution": []any{map[string]any{"labelSelector": sel("1"), "topologyKey": "kubernetes.io/hostname"}}}},
					"topologySpreadConstraints": []any{map[string]any{"labelSelector": sel("2")}}}}}, labels("16"))),
			list("networking.k8s.io", "v1", "networkpolicies", item("networking.k8s.io/v1", "NetworkPolicy", "np", map[string]any{
				"podSelector": map[string]any{"matchLabels": labels("")},
				"ingress":     []any{map[string]any{"from": []any{map[string]any{"namespaceSelector": sel("4")}, map[string]any{"podSelector": sel("5")}}}},
				"egress":      []any{map[string]any{"to": []any{map[string]any{"namespaceSelector": sel("6")}}}}}, nil)),
			list("k8s.cni.cncf.io", "v1beta1", "multi-networkpolicies", item("k8s.cni.cncf.io/v1beta1", "MultiNetworkPolicy", "mnp", map[string]any{
				"podSelector": sel("7"), "ingress": []any{map[string]any{"from": []any{map[string]any{"namespaceSelector": sel("8")}}}}}, nil)),
			list("config.kio.kasten.io", "v1alpha1", "policies", item("config.kio.kasten.io/v1alpha1", "Policy", "kp", map[string]any{
				"selector": sel("9"), "actions": []any{map[string]any{"action": "backup"}}}, labels("17"))),
			list("rbac.authorization.k8s.io", "v1", "clusterroles", item("rbac.authorization.k8s.io/v1", "ClusterRole", "agg", map[string]any{
				"aggregationRule": map[string]any{"clusterRoleSelectors": []any{sel("10")}}}, cp(labels("r"), "rbac.authorization.k8s.io/aggregate-to-view", "true"))),
			list("cert-manager.io", "v1", "issuers", item("cert-manager.io/v1", "Issuer", "iss", map[string]any{
				"acme": map[string]any{"solvers": []any{map[string]any{"selector": sel("11"), "http01": map[string]any{"ingress": map[string]any{"podTemplate": map[string]any{"metadata": map[string]any{"labels": labels("18")}}}}}}}}, nil)),
			list("", "v1", "services", item("v1", "Service", "svc", map[string]any{"selector": labels("19")}, labels("20"))),
			list("policy", "v1", "poddisruptionbudgets", item("policy/v1", "PodDisruptionBudget", "pdb", map[string]any{"selector": sel("12")}, nil)),
			list("", "v1", "persistentvolumeclaims", item("v1", "PersistentVolumeClaim", "pvc", map[string]any{"selector": sel("13")}, labels("21"))),
			list("", "v1", "resourcequotas", item("v1", "ResourceQuota", "rq", map[string]any{"scopeSelector": map[string]any{"matchExpressions": []any{map[string]any{"scopeName": "PriorityClass", "operator": "In", "values": []any{"zulu-priority"}}}}}, nil)),
			list("", "v1", "nodes", item("v1", "Node", "node-one", nil, cp(labels("n"), "topology.kubernetes.io/zone", "eu-de-1"))),
			list("remediation.medik8s.io", "v1alpha1", "nodehealthchecks", item("remediation.medik8s.io/v1alpha1", "NodeHealthCheck", "nhc", map[string]any{"selector": sel("14")}, nil)),
		},
	}
	out, err := fixtures.Sanitise(b, fixtures.Identity{ClusterName: "example-cluster", APIHost: "api.example-cluster.example.com:6443"})
	if err != nil {
		t.Fatal(err)
	}
	names, content := written(t, out)
	all := strings.ToLower(names + content)
	for _, s := range []string{"zuluco", "zulu", "payroll", "zc-4471", "\"zq", "\"zf", "staging", "finance", "north"} {
		if i := strings.Index(all, s); i >= 0 {
			t.Errorf("%q survived: ...%s...", s, all[max(0, i-70):min(len(all), i+70)])
		}
	}
	for _, s := range []string{"virt-launcher", "eu-de-1", "aggregate-to-view", "topology.kubernetes.io/zone"} {
		if !strings.Contains(all, s) {
			t.Errorf("%q is the platform's and must stay", s)
		}
	}
	// The same real value has the same fake everywhere, so a selector still picks what it picked.
	vm := out.Snapshot().VMs()
	if len(vm) != 1 {
		t.Fatalf("%d VMs", len(vm))
	}
	var np, vmLabels map[string]any
	for _, l := range out.Lists {
		for _, o := range l.Items {
			switch l.Resource {
			case "networkpolicies":
				np = o.Map("spec", "podSelector", "matchLabels")
			case "virtualmachines":
				vmLabels = o.Map("spec", "template", "metadata", "labels")
			}
		}
	}
	for k, v := range np {
		var vk string
		for lk, lv := range vmLabels {
			if lv == v {
				vk = lk
			}
		}
		if vk == "" || vk != k {
			t.Errorf("selector label %s=%v is not the VM's label under the same key: %v", k, v, vmLabels)
		}
	}
}

func cp(m map[string]any, more ...string) map[string]any {
	out := map[string]any{}
	for k, v := range m {
		out[k] = v
	}
	for i := 0; i+1 < len(more); i += 2 {
		out[more[i]] = more[i+1]
	}
	return out
}
