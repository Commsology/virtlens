package fixtures_test

import (
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// Only the namespaces a platform or an installed operator creates are kept, by exact name. A customer can
// make a namespace that starts with the same prefix (ibm-, openshift-, kube-, kasten-io), and its name is theirs.
func namespaceBundle(namespaces []string) *fixtures.Bundle {
	rbac := "rbac.authorization.k8s.io"
	var bindings, policies, spaces []snapshot.Object
	for _, ns := range namespaces {
		spaces = append(spaces, snapshot.Object{"apiVersion": "v1", "kind": "Namespace", "metadata": map[string]any{"name": ns}})
		bindings = append(bindings, snapshot.Object{"apiVersion": rbac + "/v1", "kind": "RoleBinding",
			"metadata": map[string]any{"name": "rb-" + ns, "namespace": ns},
			"roleRef":  map[string]any{"apiGroup": rbac, "kind": "ClusterRole", "name": "view"},
			"subjects": []any{map[string]any{"kind": "ServiceAccount", "name": "default", "namespace": ns}}})
		policies = append(policies, snapshot.Object{"apiVersion": "networking.k8s.io/v1", "kind": "NetworkPolicy",
			"metadata": map[string]any{"name": "np-" + ns, "namespace": ns},
			"spec": map[string]any{"podSelector": map[string]any{}, "ingress": []any{map[string]any{"from": []any{map[string]any{
				"namespaceSelector": map[string]any{"matchLabels": map[string]any{"kubernetes.io/metadata.name": ns}}}}}}}})
	}
	return &fixtures.Bundle{
		Meta: fixtures.Meta{BundleVersion: fixtures.BundleVersion, ClusterName: "example-cluster", CapturedAt: time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC), FullRead: true},
		Lists: []fixtures.List{
			{Version: "v1", Resource: "namespaces", Items: spaces},
			{Group: rbac, Version: "v1", Resource: "rolebindings", Items: bindings},
			{Group: "networking.k8s.io", Version: "v1", Resource: "networkpolicies", Items: policies},
		},
	}
}

func TestACustomerNamespaceWithAPlatformPrefixIsReplacedEverywhere(t *testing.T) {
	customer := []string{"ibm-vpc-file-foo", "openshift-acme-team", "kube-custom", "kasten-io-copy", "ibm-vpc-file-pool-csi-browse", "ibm-vpc-file-pool-csi-monitoring"}
	out, err := fixtures.Sanitise(namespaceBundle(customer), fixtures.Identity{ClusterName: "example-cluster", APIHost: "api.example-cluster.example.com:6443"})
	if err != nil {
		t.Fatal(err)
	}
	names, content := written(t, out)
	all := strings.ToLower(names + content)
	for _, ns := range customer {
		if strings.Contains(all, ns) {
			t.Errorf("%q survived", ns)
		}
	}
	// Each reference is renamed to the same fake as the namespace itself.
	var fakes []string
	for _, l := range out.Lists {
		if l.Resource == "namespaces" {
			for _, o := range l.Items {
				fakes = append(fakes, o.Str("metadata", "name"))
			}
		}
	}
	for _, l := range out.Lists {
		for i, o := range l.Items {
			switch l.Resource {
			case "rolebindings":
				if got := o.Str("metadata", "namespace"); got != fakes[i] {
					t.Errorf("role binding namespace %q, want %q", got, fakes[i])
				}
				if got := o.List("subjects")[0]["namespace"]; got != fakes[i] {
					t.Errorf("subject namespace %v, want %q", got, fakes[i])
				}
			case "networkpolicies":
				got := o.List("spec", "ingress")[0].List("from")[0].Map("namespaceSelector", "matchLabels")["kubernetes.io/metadata.name"]
				if got != fakes[i] {
					t.Errorf("selector value %v, want %q", got, fakes[i])
				}
			}
		}
	}
}

func TestEveryPlatformNamespaceKeepsItsExactName(t *testing.T) {
	platform := []string{"ibm-system", "ibm-observe", "ibm-cert-store", "ibm-kube-audit", "ibm-openshift-virt-operator", "ibm-brs-data-source-connector",
		"kasten-io", "openshift-storage", "openshift-cnv", "openshift-monitoring", "kube-system", "kube-public", "kube-node-lease", "cert-manager", "openshift", "default"}
	out, err := fixtures.Sanitise(namespaceBundle(platform), fixtures.Identity{ClusterName: "example-cluster", APIHost: "api.example-cluster.example.com:6443"})
	if err != nil {
		t.Fatal(err)
	}
	names, content := written(t, out)
	all := names + content
	for _, ns := range platform {
		if !strings.Contains(all, `"`+ns+`"`) {
			t.Errorf("%q was replaced", ns)
		}
	}
}
