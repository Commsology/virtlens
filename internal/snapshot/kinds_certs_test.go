package snapshot_test

import (
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

func TestTheCertManagerCertificateKindIsRegisteredNamespacedAndReadWhereverTheUserMay(t *testing.T) {
	k, ok := find("certificates.cert-manager.io")
	if !ok {
		t.Fatal("certificates.cert-manager.io is not registered")
	}
	if k.Group != "cert-manager.io" || k.Version != "v1" || k.Resource != "certificates" || !k.Namespaced || k.Namespace != "" || k.Project == nil {
		t.Errorf("registered as %+v", k)
	}
	if snapshot.ResCertificates != "certificates.cert-manager.io" {
		t.Errorf("ResCertificates is %q", snapshot.ResCertificates)
	}
}

// Spec D23: VirtLens never reads a Secret, not its data and not its metadata. The registry
// is the only list of what is read, so no kind in it may be a Secret.
func TestNoRegisteredKindIsASecret(t *testing.T) {
	for _, k := range snapshot.Kinds() {
		if k.Group == "" && k.Resource == "secrets" {
			t.Errorf("secrets is registered: %+v", k)
		}
	}
}

// A certificate names hosts, a subject and the Secret that holds its key; none of it is read.
func TestACertificateIsKeptAsItsIssuerItsDatesItsRenewalAndItsConditionCodesAndNothingElse(t *testing.T) {
	out := catProject(t, "certificates.cert-manager.io", snapshot.Object{
		"metadata": map[string]any{"name": "web-tls", "namespace": "prod", "uid": "u", "creationTimestamp": "2026-09-01T00:00:00Z",
			"labels": map[string]any{"app": "web"}, "annotations": map[string]any{"cert-manager.io/issue-temporary-certificate": "true"}},
		"spec": map[string]any{
			"secretName": "web-tls-key", "commonName": "web.acme.example", "dnsNames": []any{"web.acme.example"}, "ipAddresses": []any{"10.1.2.3"},
			"uris": []any{"spiffe://acme"}, "emailAddresses": []any{"ops@acme.example"}, "subject": map[string]any{"organizations": []any{"Acme Ltd"}},
			"duration": "2160h", "renewBefore": "720h",
			"renewal":    map[string]any{"policy": "Disabled", "windows": []any{map[string]any{"cron": "0 3 * * *", "windowDuration": "1h", "timezone": "Europe/Berlin"}}},
			"issuerRef":  map[string]any{"name": "acme-issuer", "kind": "ClusterIssuer", "group": "cert-manager.io"},
			"privateKey": map[string]any{"algorithm": "RSA"},
		},
		"status": map[string]any{
			"notBefore": "2026-10-01T00:00:00Z", "notAfter": "2026-12-30T00:00:00Z", "renewalTime": "2026-11-30T00:00:00Z", "revision": int64(3),
			"nextPrivateKeySecretName": "web-tls-next",
			"conditions":               []any{map[string]any{"type": "Ready", "status": "True", "reason": "Ready", "message": "Certificate is up to date for web.acme.example", "lastTransitionTime": "2026-10-01T00:00:00Z"}},
		},
	})
	if out.Str("metadata", "name") != "web-tls" || out.Str("metadata", "namespace") != "prod" {
		t.Fatalf("lost name or namespace: %v", out)
	}
	for path, want := range map[string]string{
		"issuerRef/name": "acme-issuer", "issuerRef/kind": "ClusterIssuer", "issuerRef/group": "cert-manager.io",
	} {
		if got := out.Str("spec", "issuerRef", strings.Split(path, "/")[1]); got != want {
			t.Errorf("spec.%s is %q, want %q", path, got, want)
		}
	}
	if out.Str("spec", "renewBefore") != "720h" || out.Str("spec", "renewal", "policy") != "Disabled" || out.Str("spec", "duration") != "2160h" {
		t.Errorf("lost the renewal settings: %v", out.Map("spec"))
	}
	for _, k := range []string{"notBefore", "notAfter", "renewalTime"} {
		if out.Str("status", k) == "" {
			t.Errorf("status.%s was dropped", k)
		}
	}
	conds := out.List("status", "conditions")
	if len(conds) != 1 || conds[0].Str("type") != "Ready" || conds[0].Str("status") != "True" || conds[0].Str("reason") != "Ready" {
		t.Errorf("conditions: %v", conds)
	}
	text := strings.ToLower(jsonString(out))
	for _, bad := range []string{"web-tls-key", "web-tls-next", "acme.example", "10.1.2.3", "spiffe", "acme ltd", "uid", "labels", "annotations", "privatekey", "message", "up to date", "windows", "europe/berlin", "0 3 * * *"} {
		if strings.Contains(text, bad) {
			t.Errorf("%q survived the projection: %s", bad, text)
		}
	}
}

func TestTheHyperConvergedObjectKeepsTheCertificateRotationSettingsAndNothingElseOfItsSecuritySection(t *testing.T) {
	out := catProject(t, snapshot.ResHyperConverged, snapshot.Object{
		"metadata": map[string]any{"name": "kubevirt-hyperconverged", "namespace": "openshift-cnv"},
		"spec": map[string]any{
			"higherWorkloadDensity": map[string]any{"memoryOvercommitPercentage": int64(150)},
			"security": map[string]any{
				"certConfig": map[string]any{
					"ca":     map[string]any{"duration": "48h0m0s", "renewBefore": "24h0m0s"},
					"server": map[string]any{"duration": "24h0m0s", "renewBefore": "12h0m0s"},
				},
				"tlsSecurityProfile": map[string]any{"type": "Custom"},
			},
		},
	})
	for path, want := range map[[3]string]string{
		{"ca", "duration"}: "48h0m0s", {"ca", "renewBefore"}: "24h0m0s", {"server", "duration"}: "24h0m0s", {"server", "renewBefore"}: "12h0m0s",
	} {
		if got := out.Str("spec", "security", "certConfig", path[0], path[1]); got != want {
			t.Errorf("spec.security.certConfig.%s.%s is %q, want %q", path[0], path[1], got, want)
		}
	}
	if out.Has("spec", "security", "tlsSecurityProfile") {
		t.Errorf("the TLS profile was kept: %v", out.Map("spec", "security"))
	}
	if out.Map("spec", "higherWorkloadDensity")["memoryOvercommitPercentage"] == nil {
		t.Errorf("the memory overcommit was lost: %v", out.Map("spec"))
	}
}

// The registered HyperConverged version is v1beta1, where KubeVirt's rotation settings are at spec.certConfig;
// the v1 shape, spec.security.certConfig, is kept too.
func TestTheHyperConvergedV1beta1ObjectKeepsItsCertConfigAtTheRegisteredPath(t *testing.T) {
	out := catProject(t, snapshot.ResHyperConverged, snapshot.Object{
		"metadata": map[string]any{"name": "kubevirt-hyperconverged", "namespace": "openshift-cnv"},
		"spec": map[string]any{
			"certConfig": map[string]any{
				"ca":     map[string]any{"duration": "48h0m0s", "renewBefore": "24h0m0s"},
				"server": map[string]any{"duration": "24h0m0s", "renewBefore": "12h0m0s"},
			},
			"tlsSecurityProfile": map[string]any{"type": "Custom"},
		},
	})
	for path, want := range map[[2]string]string{{"ca", "duration"}: "48h0m0s", {"ca", "renewBefore"}: "24h0m0s", {"server", "duration"}: "24h0m0s", {"server", "renewBefore"}: "12h0m0s"} {
		if got := out.Str("spec", "certConfig", path[0], path[1]); got != want {
			t.Errorf("spec.certConfig.%s.%s is %q, want %q", path[0], path[1], got, want)
		}
	}
	if out.Has("spec", "tlsSecurityProfile") {
		t.Errorf("the TLS profile was kept: %v", out.Map("spec"))
	}
}
