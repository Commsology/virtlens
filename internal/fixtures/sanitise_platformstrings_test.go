package fixtures_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/metrics"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// vocabularyWords are words of the platform's own vocabulary (network types, alert labels, annotation keys, info
// sources) that a customer can also use as a whole name.
var vocabularyWords = []string{"kubernetes", "operator", "health", "impact", "version", "api", "observed", "kubevirt", "guest", "agent",
	"info", "cni", "overlay", "ovn", "k8s", "latest", "part", "source", "type", "topology", "role", "worker", "haswell"}

const hostileOVNName = "ovn-kubernetes-cni-overlay"

func platformStringsBundle() *fixtures.Bundle {
	m := func(kv ...any) map[string]any {
		out := map[string]any{}
		for i := 0; i < len(kv); i += 2 {
			out[kv[i].(string)] = kv[i+1]
		}
		return out
	}
	rbac := "rbac.authorization.k8s.io"
	var spaces, vms, claims, vmis []snapshot.Object
	for _, w := range append([]string{hostileOVNName}, vocabularyWords...) {
		spaces = append(spaces, snapshot.Object{"apiVersion": "v1", "kind": "Namespace", "metadata": m("name", w, "labels", m("app", w, "team", w))})
		vms = append(vms, snapshot.Object{"apiVersion": "kubevirt.io/v1", "kind": "VirtualMachine",
			"metadata": m("name", w, "namespace", w, "labels", m("app", w, "node-role.kubernetes.io/worker", "", "cpu-model.node.kubevirt.io/haswell", "true"), "annotations", m("note", w, "kubevirt.io/latest-observed-api-version", "v1", "kubevirt.io/install-strategy-version", "v1", "kubevirt.io/pci-topology-version", "v1", "kubevirt.io/storage-observed-api-version", "v1"))})
		claims = append(claims, snapshot.Object{"apiVersion": "v1", "kind": "PersistentVolumeClaim", "metadata": m("name", w, "namespace", w)})
	}
	vmis = append(vmis, snapshot.Object{"apiVersion": "kubevirt.io/v1", "kind": "VirtualMachineInstance", "metadata": m("name", "agent", "namespace", "agent"),
		"status": m("interfaces", []any{m("name", "default", "infoSource", "domain, guest-agent", "interfaceName", "eth0")})})
	b := &fixtures.Bundle{
		Meta: fixtures.Meta{BundleVersion: fixtures.BundleVersion, ClusterName: "example-cluster", CapturedAt: time.Date(2026, 11, 21, 9, 0, 0, 0, time.UTC), FullRead: true},
		Lists: []fixtures.List{
			{Version: "v1", Resource: "namespaces", Items: spaces},
			{Version: "v1", Resource: "persistentvolumeclaims", Items: claims},
			{Group: "kubevirt.io", Version: "v1", Resource: "virtualmachines", Items: vms},
			{Group: "kubevirt.io", Version: "v1", Resource: "virtualmachineinstances", Items: vmis},
			{Group: "k8s.cni.cncf.io", Version: "v1", Resource: "network-attachment-definitions", Items: []snapshot.Object{
				{"apiVersion": "k8s.cni.cncf.io/v1", "kind": "NetworkAttachmentDefinition", "metadata": m("name", "default", "namespace", "openshift-ovn-kubernetes"),
					"spec": m("config", `{"cniVersion": "1.1.0", "name": "ovn-kubernetes", "type": "ovn-k8s-cni-overlay"}`)},
				{"apiVersion": "k8s.cni.cncf.io/v1", "kind": "NetworkAttachmentDefinition", "metadata": m("name", "other", "namespace", "openshift-ovn-kubernetes"),
					"spec": m("config", `{"cniVersion":"1.1.0","name":"ovn-kubernetes","type":"`+hostileOVNName+`"}`)},
				{"apiVersion": "k8s.cni.cncf.io/v1", "kind": "NetworkAttachmentDefinition", "metadata": m("name", "mynad", "namespace", "agent"),
					"spec": m("config", `{"cniVersion":"1.0.0","name":"cluster_udn_agent","type":"ovn-k8s-cni-overlay","topology":"layer2","role":"secondary"}`)},
			}},
			{Group: rbac, Version: "v1", Resource: "clusterroles", Items: []snapshot.Object{
				{"apiVersion": rbac + "/v1", "kind": "ClusterRole", "metadata": m("name", "admin-everything"),
					"rules": []any{
						m("apiGroups", []any{"*"}, "resources", []any{"*"}, "verbs", []any{"*"}),
						m("apiGroups", []any{"k8s.cni.cncf.io", "kubevirt.io"}, "resources", []any{"network-attachment-definitions", "virtualmachineinstances/guestosinfo"},
							"verbs", []any{"get", "list", "watch", "update"}),
						m("nonResourceURLs", []any{"/version", "/api", "/healthz"}, "verbs", []any{"get"}),
						m("apiGroups", []any{""}, "resources", []any{"pods"}, "resourceNames", []any{"*", "kubernetes"}, "verbs", []any{"get"}),
					}},
			}},
		},
	}
	b.Prometheus = map[string]json.RawMessage{
		metrics.AlertsID: json.RawMessage(`[{"metric":{"alertname":"CDIStorageProfilesIncomplete","kubernetes_operator_part_of":"kubevirt","operator_health_impact":"none","severity":"info"},"state":"active"}]`),
	}
	return b
}

func sanitisedPlatformStrings(t *testing.T) (*fixtures.Bundle, string) {
	t.Helper()
	out, err := fixtures.Sanitise(platformStringsBundle(), fixtures.Identity{ClusterName: "example-cluster", APIHost: "api.example-cluster.example.com:6443"})
	if err != nil {
		t.Fatal(err)
	}
	_, content := written(t, out)
	return out, content
}

func TestAWordOfACustomerNameDoesNotChangeTheDefaultNetworkType(t *testing.T) {
	out, _ := sanitisedPlatformStrings(t)
	var configs []string
	for _, l := range out.Lists {
		if l.Resource == "network-attachment-definitions" {
			for _, o := range l.Items {
				configs = append(configs, o.Str("spec", "config"))
			}
		}
	}
	want := map[string]bool{
		`{"cniVersion": "1.1.0", "name": "ovn-kubernetes", "type": "ovn-k8s-cni-overlay"}`: false,
		`{"cniVersion":"1.1.0","name":"ovn-kubernetes","type":"` + hostileOVNName + `"}`:   false,
	}
	for _, c := range configs {
		if _, ok := want[c]; ok {
			want[c] = true
		}
	}
	for c, found := range want {
		if !found {
			t.Errorf("the network type changed: wanted %s in %q", c, configs)
		}
	}
}

func TestACustomerNetworkKeepsThePluginTopologyAndRoleAndHidesItsName(t *testing.T) {
	out, _ := sanitisedPlatformStrings(t)
	found := false
	defer func() {
		if !found {
			t.Error("the customer's network is not in the bundle")
		}
	}()
	for _, l := range out.Lists {
		for _, o := range l.Items {
			cfg := o.Str("spec", "config")
			if l.Resource != "network-attachment-definitions" || !strings.Contains(cfg, "layer2") {
				continue
			}
			found = true
			if !strings.Contains(cfg, `"cniVersion":"1.0.0"`) || !strings.Contains(cfg, `"type":"ovn-k8s-cni-overlay","topology":"layer2","role":"secondary"`) || strings.Contains(cfg, "agent") {
				t.Errorf("a customer's network config reads %s", cfg)
			}
		}
	}
}

func TestAWordOfACustomerNameDoesNotChangeAKeyTheAnnotationOrTheAlertNames(t *testing.T) {
	_, content := sanitisedPlatformStrings(t)
	for _, want := range []string{`kubevirt.io/latest-observed-api-version`, `node-role.kubernetes.io/worker`, `cpu-model.node.kubevirt.io/haswell`, `kubevirt.io/install-strategy-version`, `kubevirt.io/pci-topology-version`, `kubevirt.io/storage-observed-api-version`, `"kubernetes_operator_part_of"`, `"operator_health_impact"`, `domain, guest-agent`} {
		if !strings.Contains(content, want) {
			t.Errorf("%s was rewritten", want)
		}
	}
}

func TestAWordOfACustomerNameDoesNotChangeARoleThatGrantsEverything(t *testing.T) {
	out, _ := sanitisedPlatformStrings(t)
	var rules []any
	for _, l := range out.Lists {
		if l.Resource == "clusterroles" {
			rules, _ = l.Items[0]["rules"].([]any)
		}
	}
	got, _ := json.Marshal(rules)
	for _, want := range []string{
		`{"apiGroups":["*"],"resources":["*"],"verbs":["*"]}`,
		`"apiGroups":["k8s.cni.cncf.io","kubevirt.io"]`,
		`"resources":["network-attachment-definitions","virtualmachineinstances/guestosinfo"]`,
		`"verbs":["get","list","watch","update"]`,
		`"nonResourceURLs":["/version","/api","/healthz"]`,
		`"resourceNames":["*",`,
	} {
		if !strings.Contains(string(got), want) {
			t.Errorf("the role's rules changed: want %s in %s", want, got)
		}
	}
}

// The words still hide the names they are: a VM, a claim, a namespace or a label value made of one of them, and a
// VM called like the network type, never survive as a name.
func TestAVocabularyWordStillHidesTheCustomerNameItIs(t *testing.T) {
	out, content := sanitisedPlatformStrings(t)
	for _, l := range out.Lists {
		for _, o := range l.Items {
			if l.Resource != "virtualmachines" && l.Resource != "persistentvolumeclaims" && l.Resource != "namespaces" {
				continue
			}
			name := o.Str("metadata", "name")
			for _, w := range append([]string{hostileOVNName}, vocabularyWords...) {
				if w == "kubevirt" {
					continue // a platform namespace by exact name: public, and kept
				}
				if name == w {
					t.Errorf("%s %q was not hidden", l.Resource, w)
				}
				if ns := o.Str("metadata", "namespace"); ns == w {
					t.Errorf("a %s is still in the namespace %q", l.Resource, w)
				}
			}
			for k, v := range o.Map("metadata", "labels") {
				if k == "team" || k == "app" {
					for _, w := range vocabularyWords {
						if v == w && w != "kubevirt" {
							t.Errorf("label %s=%s survived", k, v)
						}
					}
				}
			}
			if note, _ := o.Map("metadata", "annotations")["note"].(string); note != "kubevirt" && note != "" && note != "redacted" && !strings.HasPrefix(note, "obj-") && !strings.HasPrefix(note, "vm-") && !strings.HasPrefix(note, "ns-") {
				t.Errorf("annotation value %q survived", note)
			}
		}
	}
	if strings.Count(content, hostileOVNName) != 1 {
		t.Errorf("%q should be left only in the network type that is that string: %d times", hostileOVNName, strings.Count(content, hostileOVNName))
	}
}
