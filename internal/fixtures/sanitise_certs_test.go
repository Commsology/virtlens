package fixtures_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// A cert-manager Certificate is named by the customer, in any namespace, and names an issuer, which is
// cluster-scoped. Both names, and the namespaces, must be replaced, and an issuer must stay the same
// fake wherever it is named so the table still shows which certificates share one. The kubelet
// certificate answers name nodes; they must stay the fake of the node object.
func TestACertManagerCertificateAndItsIssuerAreRenamedAndStillMatch(t *testing.T) {
	const ns, cert, cert2, issuer, node = "acme-payroll", "acme-payroll-web-tls", "acme-intranet-tls", "acme-letsencrypt-prod", "worker-acme-01"
	certificate := func(namespace, name string) snapshot.Object {
		return snapshot.Object{"apiVersion": "cert-manager.io/v1", "kind": "Certificate",
			"metadata": map[string]any{"name": name, "namespace": namespace},
			"spec":     map[string]any{"issuerRef": map[string]any{"name": issuer, "kind": "ClusterIssuer", "group": "cert-manager.io"}, "duration": "2160h"},
			"status":   map[string]any{"notAfter": "2026-12-30T00:00:00Z", "conditions": []any{map[string]any{"type": "Ready", "status": "True", "reason": "Ready"}}}}
	}
	answer := func(v string) json.RawMessage {
		b, _ := json.Marshal(map[string]any{"status": "success", "data": map[string]any{"resultType": "vector", "result": []any{
			map[string]any{"metric": map[string]any{"node": node}, "value": []any{1700000000, v}}}}})
		return b
	}
	b := &fixtures.Bundle{
		Meta: fixtures.Meta{BundleVersion: fixtures.BundleVersion, ClusterName: "example-cluster", CapturedAt: time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC), FullRead: true},
		Lists: []fixtures.List{
			{Version: "v1", Resource: "nodes", Items: []snapshot.Object{{"apiVersion": "v1", "kind": "Node", "metadata": map[string]any{"name": node}}}},
			{Group: "cert-manager.io", Version: "v1", Resource: "certificates", Items: []snapshot.Object{
				certificate(ns, cert), certificate("cert-manager", cert2)}},
		},
		Prometheus: map[string]json.RawMessage{"m20-kubelet-client-cert": answer("1000000"), "m21-kubelet-serving-cert": answer("2000000")},
	}
	out, err := fixtures.Sanitise(b, fixtures.Identity{ClusterName: "example-cluster", APIHost: "api.example-cluster.example.com:6443"})
	if err != nil {
		t.Fatal(err)
	}
	names, content := written(t, out)
	all := strings.ToLower(names + content)
	for _, s := range []string{ns, cert, cert2, issuer, node, "acme", "payroll", "letsencrypt", "intranet"} {
		if strings.Contains(all, s) {
			t.Errorf("%q survived", s)
		}
	}
	var issuers, namespaces []string
	var nodeName string
	for _, l := range out.Lists {
		for _, o := range l.Items {
			switch l.Resource {
			case "certificates":
				issuers = append(issuers, o.Str("spec", "issuerRef", "name"))
				namespaces = append(namespaces, o.Str("metadata", "namespace"))
			case "nodes":
				nodeName = o.Str("metadata", "name")
			}
		}
	}
	if len(issuers) != 2 || issuers[0] == "" || issuers[0] != issuers[1] {
		t.Errorf("one issuer must be one fake: %v", issuers)
	}
	if namespaces[0] == ns || namespaces[1] == "cert-manager" || namespaces[0] == namespaces[1] {
		t.Errorf("the namespaces are replaced, one fake each: %v", namespaces)
	}
	if !strings.Contains(string(out.Prometheus["m20-kubelet-client-cert"]), nodeName) || nodeName == "" {
		t.Errorf("the kubelet figure names %s, the node is %q", out.Prometheus["m20-kubelet-client-cert"], nodeName)
	}
	for _, k := range []string{"notAfter", "reason"} {
		if !strings.Contains(content, k) {
			t.Errorf("the sanitiser removed %s, which the table reads", k)
		}
	}
}

// A certificate in a system namespace is still named by the customer: cert-manager's name for it, and the
// customer's choice of the namespace's name, say nothing of the cluster.
func TestACertificateInASystemNamespaceIsStillRenamed(t *testing.T) {
	b := &fixtures.Bundle{
		Meta: fixtures.Meta{BundleVersion: fixtures.BundleVersion, ClusterName: "example-cluster", CapturedAt: time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC), FullRead: true},
		Lists: []fixtures.List{{Group: "cert-manager.io", Version: "v1", Resource: "certificates", Items: []snapshot.Object{{
			"apiVersion": "cert-manager.io/v1", "kind": "Certificate",
			"metadata": map[string]any{"name": "acme-wildcard-ingress", "namespace": "openshift-ingress"},
			"spec":     map[string]any{"issuerRef": map[string]any{"name": "internal-ca"}},
		}}}},
	}
	out, err := fixtures.Sanitise(b, fixtures.Identity{ClusterName: "example-cluster", APIHost: "api.example-cluster.example.com:6443"})
	if err != nil {
		t.Fatal(err)
	}
	names, content := written(t, out)
	if all := strings.ToLower(names + content); strings.Contains(all, "acme") || strings.Contains(all, "wildcard") {
		t.Errorf("the certificate's name survived: %s", content)
	}
	if !strings.Contains(content, "openshift-ingress") {
		t.Errorf("a system namespace keeps its name: %s", content)
	}
}
