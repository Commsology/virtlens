package access_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"k8s.io/client-go/rest"

	"github.com/neil1taylor/virtlens/internal/access"
)

func TestUserConfigKeepsTheClusterAndNeverCarriesThePodsOwnCredentials(t *testing.T) {
	pod := &rest.Config{
		Host: "https://kubernetes.default.svc", BearerToken: "service-account-token", BearerTokenFile: "/var/run/secrets/kubernetes.io/serviceaccount/token",
		Username: "u", Password: "p",
		TLSClientConfig: rest.TLSClientConfig{CAData: []byte("ca"), CertData: []byte("cert"), KeyData: []byte("key")},
	}
	got := access.UserConfig(pod, "the-users-token")
	if got.Host != pod.Host || string(got.CAData) != "ca" {
		t.Fatalf("cluster address or CA lost: %+v", got)
	}
	if got.BearerToken != "the-users-token" || got.BearerTokenFile != "" || got.Username != "" || got.Password != "" || got.CertData != nil || got.KeyData != nil {
		t.Fatalf("the config still carries something other than the user's token: %+v", got)
	}
	if pod.BearerToken != "service-account-token" || pod.BearerTokenFile == "" {
		t.Fatal("the pod's own config was changed")
	}
}

func TestUserConfigRefusesToWrite(t *testing.T) {
	var wrote bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		wrote = wrote || r.Method == http.MethodDelete
	}))
	defer srv.Close()
	client, err := access.HTTPClient(access.UserConfig(&rest.Config{Host: srv.URL}, "tok"))
	if err != nil {
		t.Fatal(err)
	}
	req, _ := http.NewRequest(http.MethodDelete, srv.URL+"/api/v1/namespaces/x", nil)
	if _, err := client.Do(req); err == nil || !strings.Contains(err.Error(), "read-only") || wrote {
		t.Fatalf("a DELETE went through: err=%v wrote=%v", err, wrote)
	}
}
