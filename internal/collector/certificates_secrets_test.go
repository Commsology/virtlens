package collector_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/collector"
	"github.com/neil1taylor/virtlens/internal/metrics"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// Spec D23 and T47: certificate expiry is read from certificate objects and metrics, never from a Secret.
// The cluster below serves every kind VirtLens registers and also Secrets, holding a certificate and a key.
// Nothing may be requested of the secrets path, for a full-read user or a limited one, for a list, a get or a
// watch, and nothing of a Secret may be in the snapshot.
func TestNoRequestTouchesASecretAndNothingOfOneIsInTheSnapshot(t *testing.T) {
	const key = "-----BEGIN PRIVATE KEY-----MIIEvQIBADANBgkqhkiG9w0BAQEFAASC-----END PRIVATE KEY-----"
	c := newCluster(t)
	for _, k := range snapshot.Kinds() {
		if k.Group != "kubevirt.io" || (k.Resource != "virtualmachines" && k.Resource != "virtualmachineinstances") {
			c.Define(k.Group, k.Version, k.Resource, "Kind", k.Namespaced)
		}
	}
	c.Define("", "v1", "secrets", "Secret", true)
	c.Add("secrets", "a", "web-tls", map[string]any{
		"apiVersion": "v1", "kind": "Secret", "type": "kubernetes.io/tls",
		"metadata": map[string]any{"name": "web-tls", "namespace": "a", "annotations": map[string]any{"auth.openshift.io/certificate-not-after": "2026-12-01T00:00:00Z"}},
		"data":     map[string]any{"tls.crt": "Y2VydA==", "tls.key": key},
	})
	c.Add("certificates", "a", "web", map[string]any{
		"apiVersion": "cert-manager.io/v1", "kind": "Certificate",
		"metadata": map[string]any{"name": "web", "namespace": "a"},
		"spec":     map[string]any{"secretName": "web-tls", "issuerRef": map[string]any{"name": "ca"}},
		"status":   map[string]any{"notAfter": "2026-12-01T00:00:00Z"},
	})
	for _, who := range []struct {
		token string
		full  bool
	}{{"tok-admin", true}, {"tok-alice", false}} {
		snap, err := collector.New(collector.Options{}).Collect(context.Background(), cfgFor(t, c, who.token), who.full)
		if err != nil {
			t.Fatal(err)
		}
		if len(snap.Of(snapshot.ResCertificates)) != 1 {
			t.Fatalf("%s: the Certificate was not read: %v", who.token, snap.Of(snapshot.ResCertificates))
		}
		b, _ := json.Marshal(snap.Objects)
		for _, leaked := range []string{"PRIVATE KEY", "tls.key", "Y2VydA==", "certificate-not-after"} {
			if strings.Contains(string(b), leaked) {
				t.Errorf("%s: %q is in the snapshot", who.token, leaked)
			}
		}
		if ok, err := collector.New(collector.Options{}).CanReadEverything(context.Background(), cfgFor(t, c, who.token)); err != nil {
			t.Fatalf("%s: %v %v", who.token, ok, err)
		}
	}
	for _, call := range c.Calls() {
		if strings.Contains(call.Path, "secrets") || strings.Contains(call.Query, "secrets") {
			t.Errorf("a request touched the secrets: %s %s?%s", call.Method, call.Path, call.Query)
		}
	}
	if len(c.Calls()) == 0 {
		t.Fatal("the fake saw no calls, so this proves nothing")
	}
}

// No query VirtLens sends names a Secret either: the certificate figures are kubelet and API server metrics.
func TestNoQueryNamesASecretOrAnotherCertificateStore(t *testing.T) {
	for _, ns := range []string{"", "prod"} {
		sel, err := metrics.NewSelector(ns)
		if err != nil {
			t.Fatal(err)
		}
		for _, q := range metrics.Templates(sel) {
			if strings.Contains(strings.ToLower(q.PromQL), "secret") {
				t.Errorf("%s names a secret: %s", q.ID, q.PromQL)
			}
		}
	}
}
