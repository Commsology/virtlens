package fixtures_test

import (
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

// A policy names the customer's namespace, its own name, the labels of the VMs it selects, and (a
// multi-network policy) the networks it covers. They must be renamed to the same fakes as the objects
// they refer to, or a captured bundle would show a policy selecting nothing.
func TestAPolicyIsSanitisedAndStillSelectsTheSameVMAndNamesTheSameNetworks(t *testing.T) {
	const ns = "acme-payroll"
	str := func(o snapshot.Object, path ...string) string { return o.Str(path...) }
	b := &fixtures.Bundle{
		Meta: fixtures.Meta{BundleVersion: fixtures.BundleVersion, ClusterName: "example-cluster", CapturedAt: time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC), FullRead: true},
		Lists: []fixtures.List{
			{Group: "kubevirt.io", Version: "v1", Resource: "virtualmachines", Items: []snapshot.Object{{
				"apiVersion": "kubevirt.io/v1", "kind": "VirtualMachine", "metadata": map[string]any{"name": "payroll-db-01", "namespace": ns},
				"spec": map[string]any{"template": map[string]any{"metadata": map[string]any{"labels": map[string]any{"app": "payroll-db", "tier": "backend", "vm.kubevirt.io/name": "payroll-db-01"}}}},
			}}},
			{Group: "k8s.cni.cncf.io", Version: "v1", Resource: "network-attachment-definitions", Items: []snapshot.Object{{
				"apiVersion": "k8s.cni.cncf.io/v1", "kind": "NetworkAttachmentDefinition", "metadata": map[string]any{"name": "acme-vlan", "namespace": ns},
				"spec": map[string]any{"config": `{"type":"ovn-k8s-cni-overlay","topology":"layer2","role":"secondary"}`},
			}}},
			{Group: "networking.k8s.io", Version: "v1", Resource: "networkpolicies", Items: []snapshot.Object{{
				"apiVersion": "networking.k8s.io/v1", "kind": "NetworkPolicy", "metadata": map[string]any{"name": "allow-payroll-db", "namespace": ns},
				"spec": map[string]any{
					"podSelector": map[string]any{"matchLabels": map[string]any{"app": "payroll-db", "vm.kubevirt.io/name": "payroll-db-01", "kubevirt.io": "virt-launcher"},
						"matchExpressions": []any{map[string]any{"key": "tier", "operator": "In", "values": []any{"backend"}}, map[string]any{"key": "app", "operator": "NotIn", "values": []any{"payroll-web"}}}},
					"policyTypes": []any{"Ingress"},
				},
			}}},
			// A selector can name an app label no VM carries; the name is still the customer's.
			{Group: "networking.k8s.io", Version: "v1", Resource: "networkpolicies", Items: []snapshot.Object{{
				"apiVersion": "networking.k8s.io/v1", "kind": "NetworkPolicy", "metadata": map[string]any{"name": "ghost", "namespace": ns},
				"spec": map[string]any{"podSelector": map[string]any{"matchLabels": map[string]any{"app": "acme-ghost-app"}}},
			}}},
			{Group: "k8s.cni.cncf.io", Version: "v1beta1", Resource: "multi-networkpolicies", Items: []snapshot.Object{{
				"apiVersion": "k8s.cni.cncf.io/v1beta1", "kind": "MultiNetworkPolicy",
				"metadata": map[string]any{"name": "payroll-vlan", "namespace": ns, "annotations": map[string]any{"k8s.v1.cni.cncf.io/policy-for": ns + "/acme-vlan, acme-other/acme-vlan2, acme-vlan"}},
				"spec":     map[string]any{"podSelector": map[string]any{"matchLabels": map[string]any{"app": "payroll-db"}}},
			}}},
		},
	}
	out, err := fixtures.Sanitise(b, fixtures.Identity{ClusterName: "example-cluster", APIHost: "api.example-cluster.example.com:6443"})
	if err != nil {
		t.Fatal(err)
	}
	names, content := written(t, out)
	all := strings.ToLower(names + content)
	for _, s := range []string{ns, "acme", "payroll", "ghost"} {
		if strings.Contains(all, s) {
			t.Errorf("%q survived", s)
		}
	}
	got := map[string]snapshot.Object{}
	for _, l := range out.Lists {
		for _, o := range l.Items {
			if l.Resource == "networkpolicies" && len(o.List("spec", "podSelector", "matchExpressions")) == 0 {
				continue // the policy that names an app label no VM carries
			}
			got[l.Resource] = o
		}
	}
	vm, nad, np, mnp := got["virtualmachines"], got["network-attachment-definitions"], got["networkpolicies"], got["multi-networkpolicies"]
	vmNS, nadRef := str(vm, "metadata", "namespace"), str(nad, "metadata", "namespace")+"/"+str(nad, "metadata", "name")
	if str(np, "metadata", "namespace") != vmNS || str(mnp, "metadata", "namespace") != vmNS || nadRef != vmNS+"/"+str(nad, "metadata", "name") {
		t.Errorf("namespaces: vm %q, policy %q, multi-network policy %q, network %q", vmNS, str(np, "metadata", "namespace"), str(mnp, "metadata", "namespace"), nadRef)
	}
	labels := vm.Map("spec", "template", "metadata", "labels")
	sel := np.Map("spec", "podSelector")
	if sel.Map("matchLabels")["app"] != labels["app"] || sel.Map("matchLabels")["vm.kubevirt.io/name"] != labels["vm.kubevirt.io/name"] {
		t.Errorf("the selector's labels %v are not the VM's %v", sel.Map("matchLabels"), labels)
	}
	if sel.Map("matchLabels")["kubevirt.io"] != "virt-launcher" {
		t.Errorf("KubeVirt's own label on every launcher pod, which the selector names, was renamed: %v", sel.Map("matchLabels"))
	}
	exprs := sel.List("matchExpressions")
	if len(exprs) != 2 || exprs[0]["values"].([]any)[0] != labels["tier"] {
		t.Errorf("the selector's expressions %v are not the VM's labels %v", exprs, labels)
	}
	if mnp.Map("spec", "podSelector").Map("matchLabels")["app"] != labels["app"] {
		t.Errorf("the multi-network policy selects %v, not %v", mnp.Map("spec", "podSelector"), labels)
	}
	if n := strings.Count(str(mnp, "metadata", "annotations", "k8s.v1.cni.cncf.io/policy-for"), ", "); n != 2 {
		t.Errorf("the entries are not separated by a comma and a space: %q", str(mnp, "metadata", "annotations", "k8s.v1.cni.cncf.io/policy-for"))
	}
	parts := strings.Split(str(mnp, "metadata", "annotations", "k8s.v1.cni.cncf.io/policy-for"), ",")
	if len(parts) != 3 || strings.TrimSpace(parts[0]) != nadRef {
		t.Errorf("the multi-network policy names %q, want the network %q first", parts, nadRef)
	}
	if ref := strings.TrimSpace(parts[2]); ref != str(nad, "metadata", "name") {
		t.Errorf("a network named without a namespace came out as %q, not the network's name %q", ref, str(nad, "metadata", "name"))
	}
}

// What a policy selects must not change when a bundle is sanitised. The table is computed on each hand-written
// case and on the demo before and after, and the rows compared as a set (their names change, their answers must not).
func TestTheNetworkPolicyCoverageOfABundleIsTheSameAfterSanitising(t *testing.T) {
	tbl, ok := tables.Get("netPolicies")
	if !ok {
		t.Fatal("no netPolicies table is registered")
	}
	signature := func(s *snapshot.Snapshot) []string {
		var out []string
		for _, r := range tbl.Rows(s) {
			c := r.Cells
			out = append(out, strings.Join([]string{cellText(c["network"]), cellText(c["coverage"]), boolText(c["policies"] != nil), cellText(c["ingress"]), cellText(c["egress"]), cellText(c["denyAll"])}, "|"))
		}
		sort.Strings(out)
		return out
	}
	bundles := map[string]*fixtures.Bundle{"demo": demo.Bundle(demo.DefaultSeed)}
	for _, name := range []string{"netpolicy-pod-network", "netpolicy-primary-udn", "netpolicy-secondary-off", "netpolicy-secondary-on"} {
		b := demo.EdgeBundles()[name]
		b.Meta.ClusterName = "example-cluster" // the edge name has words in it that the identity check would look for
		bundles[name] = b
	}
	for name, b := range bundles {
		before := signature(b.Snapshot())
		if len(before) == 0 {
			t.Fatalf("%s: no rows", name)
		}
		out, err := fixtures.Sanitise(b, fixtures.Identity{ClusterName: "example-cluster", APIHost: "api.example-cluster.example.com:6443"})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		after := signature(out.Snapshot())
		if strings.Join(before, "\n") != strings.Join(after, "\n") {
			t.Errorf("%s: the coverage changed when the bundle was sanitised\nbefore: %v\nafter:  %v", name, before, after)
		}
	}
}

func cellText(c tables.Cell) string {
	s, _ := c.(string)
	return s
}

func boolText(b bool) string {
	if b {
		return "policies"
	}
	return "no policies"
}
