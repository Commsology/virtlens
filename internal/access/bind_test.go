package access_test

import (
	"strings"
	"testing"

	"k8s.io/client-go/rest"

	"github.com/neil1taylor/virtlens/internal/access"
)

func TestBindToClusterKeepsTheUsersCredentialsAndNothingOfTheAddress(t *testing.T) {
	cfg := &rest.Config{
		Host: "https://evil.example.com:6443", BearerToken: "tok", Username: "u", Password: "p",
		TLSClientConfig: rest.TLSClientConfig{Insecure: true, ServerName: "evil", CAFile: "/etc/evil.crt", CAData: []byte("evil-ca"), CertData: []byte("cert"), KeyData: []byte("key")},
		Proxy:           nil,
	}
	got, _ := access.BindToCluster(cfg, "https://api.a.example.com:6443", []byte("good-ca"))
	if got.Host != "https://api.a.example.com:6443" {
		t.Errorf("host %q: a kubeconfig must not choose where the credentials go", got.Host)
	}
	if string(got.CAData) != "good-ca" || got.CAFile != "" || got.Insecure || got.ServerName != "" {
		t.Errorf("trust was not replaced by the cluster's own: %+v", got.TLSClientConfig)
	}
	if got.BearerToken != "tok" || string(got.CertData) != "cert" || string(got.KeyData) != "key" {
		t.Error("the user's own credentials were dropped")
	}
	if got.Proxy != nil {
		t.Error("a proxy was kept")
	}
}

func TestBindToClusterWithNoCAUsesTheSystemRootsNotThePastedOne(t *testing.T) {
	cfg := &rest.Config{Host: "https://x", TLSClientConfig: rest.TLSClientConfig{CAData: []byte("pasted-ca")}}
	got, _ := access.BindToCluster(cfg, "https://api.a.example.com", nil)
	if len(got.CAData) != 0 {
		t.Error("the CA that came with the credentials was kept for a cluster that has none configured")
	}
}

func TestBindToClusterRefusesCredentialsThatImpersonate(t *testing.T) {
	for field, imp := range map[string]rest.ImpersonationConfig{
		"as":            {UserName: "system:admin"},
		"as-groups":     {Groups: []string{"system:masters"}},
		"as-uid":        {UID: "1"},
		"as-user-extra": {Extra: map[string][]string{"a": {"b"}}},
	} {
		got, err := access.BindToCluster(&rest.Config{BearerToken: "tok", Impersonate: imp}, "https://api.a.example.com", nil)
		if err == nil || got != nil || !strings.Contains(err.Error(), "\""+field+"\"") {
			t.Errorf("%s: got %v, %v; want a refusal that names the field", field, got, err)
		}
	}
}
