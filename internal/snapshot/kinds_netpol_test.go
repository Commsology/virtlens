package snapshot_test

import (
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// The ids are written out, so a misspelt plural or group fails. The multi-network policy's resource
// name has a hyphen (measured on a ROVS cluster, see the ROVS networking notes); its version and the
// network operator's are cited from the CRDs, not seen on a cluster.
func TestTheNetworkPolicyKindsAreRegisteredWithTheirGroupsAndScopes(t *testing.T) {
	for _, want := range []struct {
		id, group, version, resource string
		namespaced                   bool
	}{
		{"networkpolicies.networking.k8s.io", "networking.k8s.io", "v1", "networkpolicies", true},
		{"multi-networkpolicies.k8s.cni.cncf.io", "k8s.cni.cncf.io", "v1beta1", "multi-networkpolicies", true},
		{"networks.operator.openshift.io", "operator.openshift.io", "v1", "networks", false},
	} {
		k, ok := find(want.id)
		if !ok {
			t.Errorf("%s is not registered", want.id)
			continue
		}
		if k.Group != want.group || k.Version != want.version || k.Resource != want.resource || k.Namespaced != want.namespaced || k.Namespace != "" || k.Project == nil {
			t.Errorf("%s registered as %+v", want.id, k)
		}
	}
	if snapshot.ResNetworkPolicies != "networkpolicies.networking.k8s.io" || snapshot.ResMultiNetworkPolicies != "multi-networkpolicies.k8s.cni.cncf.io" || snapshot.ResNetworkConfig != "networks.operator.openshift.io" {
		t.Error("a constant names another kind")
	}
}

func TestAPolicyKeepsItsSelectorItsTypesAndHowManyRulesItHasButNotWhatTheyAllow(t *testing.T) {
	for _, id := range []string{"networkpolicies.networking.k8s.io", "multi-networkpolicies.k8s.cni.cncf.io"} {
		out := catProject(t, id, snapshot.Object{
			"metadata": map[string]any{"name": "web-only", "namespace": "prod", "uid": "u", "creationTimestamp": "2026-11-01T10:00:00Z", "managedFields": []any{"x"},
				"annotations": map[string]any{"k8s.v1.cni.cncf.io/policy-for": "prod/vlan-205, vlan-300", "note": "secret-note"},
				"labels":      map[string]any{"owner": "somebody"}},
			"spec": map[string]any{
				"podSelector": map[string]any{"matchLabels": map[string]any{"app": "web"},
					"matchExpressions": []any{map[string]any{"key": "tier", "operator": "NotIn", "values": []any{"db"}}}},
				"policyTypes": []any{"Ingress", "Egress"},
				"ingress": []any{map[string]any{"from": []any{map[string]any{"ipBlock": map[string]any{"cidr": "203.0.113.0/24"}}}, "ports": []any{map[string]any{"port": 443}}},
					map[string]any{}},
				"egress": []any{map[string]any{"to": []any{map[string]any{"ipBlock": map[string]any{"cidr": "198.51.100.0/24"}}}}},
			},
		})
		if out.Str("metadata", "name") != "web-only" || out.Str("metadata", "namespace") != "prod" {
			t.Fatalf("%s: lost the name or namespace: %v", id, out)
		}
		if out.Map("spec", "podSelector", "matchLabels")["app"] != "web" || len(out.List("spec", "podSelector", "matchExpressions")) != 1 {
			t.Errorf("%s: the pod selector was not kept whole: %v", id, out.Map("spec", "podSelector"))
		}
		if types, _ := out.Map("spec")["policyTypes"].([]any); len(types) != 2 {
			t.Errorf("%s: the policy types were not kept: %v", id, out.Map("spec"))
		}
		if n := len(out.List("spec", "ingress")); n != 2 {
			t.Errorf("%s: %d ingress rules kept, want a count of 2", id, n)
		}
		if n := len(out.List("spec", "egress")); n != 1 {
			t.Errorf("%s: %d egress rules kept, want a count of 1", id, n)
		}
		if got := out.Str("metadata", "annotations", "k8s.v1.cni.cncf.io/policy-for"); got != "prod/vlan-205, vlan-300" {
			t.Errorf("%s: the policy-for annotation, which names the networks a multi-network policy covers, is %q", id, got)
		}
		text := strings.ToLower(jsonString(out))
		for _, bad := range []string{"203.0.113", "198.51.100", "ipblock", "443", "secret-note", "somebody", "managedfields", "uid"} {
			if strings.Contains(text, bad) {
				t.Errorf("%s: %q survived the projection: %s", id, bad, text)
			}
		}
	}
}

func TestAPolicyWithNoRulesKeepsNoRulesAndOneWithoutTypesKeepsNone(t *testing.T) {
	out := catProject(t, "networkpolicies.networking.k8s.io", snapshot.Object{
		"metadata": map[string]any{"name": "deny", "namespace": "prod"},
		"spec":     map[string]any{"podSelector": map[string]any{}},
	})
	if out.Has("spec", "ingress") || out.Has("spec", "egress") || out.Has("spec", "policyTypes") {
		t.Errorf("a field the policy lacks was invented: %v", out)
	}
	if !out.Has("spec", "podSelector") {
		t.Errorf("the empty selector, which selects every pod, was dropped: %v", out)
	}
}

func TestTheNetworkConfigurationKeepsOnlyWhetherMultiNetworkPolicyIsOn(t *testing.T) {
	out := catProject(t, "networks.operator.openshift.io", snapshot.Object{
		"metadata": map[string]any{"name": "cluster", "uid": "u"},
		"spec": map[string]any{"useMultiNetworkPolicy": true, "disableMultiNetwork": false, "clusterNetwork": []any{map[string]any{"cidr": "10.128.0.0/14"}},
			"defaultNetwork": map[string]any{"ovnKubernetesConfig": map[string]any{"mtu": 1400}}},
	})
	if out.Str("metadata", "name") != "cluster" || out.Map("spec")["useMultiNetworkPolicy"] != true {
		t.Fatalf("lost the name or the switch: %v", out)
	}
	text := jsonString(out)
	for _, bad := range []string{"10.128.0.0", "1400", "disableMultiNetwork", "uid"} {
		if strings.Contains(text, bad) {
			t.Errorf("%q survived the projection: %s", bad, text)
		}
	}
	off := catProject(t, "networks.operator.openshift.io", snapshot.Object{"metadata": map[string]any{"name": "cluster"}, "spec": map[string]any{}})
	if off.Has("spec", "useMultiNetworkPolicy") {
		t.Errorf("a switch the object does not set was invented: %v", off)
	}
}
