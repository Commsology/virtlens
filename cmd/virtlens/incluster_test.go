package main

import (
	"bytes"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInClusterIsOneMoreModeAndOnlyOneMayBeChosen(t *testing.T) {
	for _, args := range [][]string{
		{"serve", "--in-cluster", "--demo"},
		{"serve", "--in-cluster", "--login"},
		{"serve", "--in-cluster", "--kubeconfig", "x"},
	} {
		if err := run(args, &bytes.Buffer{}, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "only one") {
			t.Errorf("%v: %v", args, err)
		}
	}
	err := run([]string{"serve"}, &bytes.Buffer{}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "--in-cluster") {
		t.Fatalf("the mode error does not name --in-cluster: %v", err)
	}
}

func TestInClusterOutsideAPodSaysSo(t *testing.T) {
	t.Setenv("KUBERNETES_SERVICE_HOST", "")
	t.Setenv("KUBERNETES_SERVICE_PORT", "")
	err := run([]string{"serve", "--in-cluster"}, &bytes.Buffer{}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "inside a pod") {
		t.Fatalf("got %v", err)
	}
}

func TestInClusterTakesTheClusterAddressFromTheEnvironmentAndTheCAFromAFileNeverTheServiceAccountToken(t *testing.T) {
	caFile := filepath.Join(t.TempDir(), "ca.crt")
	if err := os.WriteFile(caFile, []byte("the-ca"), 0o600); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{"KUBERNETES_SERVICE_HOST": "172.30.0.1", "KUBERNETES_SERVICE_PORT": "443"}
	auth, err := inClusterAuth(serveOptions{caFile: caFile}, func(k string) string { return env[k] })
	if err != nil {
		t.Fatal(err)
	}
	ic := auth.InCluster
	if ic == nil || ic.Host != "https://172.30.0.1:443" || string(ic.CAData) != "the-ca" || ic.Name != "172.30.0.1:443" {
		t.Fatalf("%+v", ic)
	}
	if auth.Single != nil {
		t.Fatal("in a pod nobody signs in at start")
	}
	env["KUBERNETES_SERVICE_HOST"] = "fd00::1"
	auth, err = inClusterAuth(serveOptions{caFile: caFile}, func(k string) string { return env[k] })
	if err != nil || auth.InCluster.Host != "https://[fd00::1]:443" {
		t.Fatalf("an IPv6 service address: %v %+v", err, auth)
	}
	if _, err := inClusterAuth(serveOptions{caFile: filepath.Join(t.TempDir(), "missing")}, func(k string) string { return env[k] }); err == nil || !strings.Contains(err.Error(), "CA") {
		t.Fatalf("a missing CA file: %v", err)
	}
}

func TestHealthcheckSucceedsOnlyWhenTheServerAnswersOK(t *testing.T) {
	ok := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/readyz" {
			http.NotFound(w, r)
		}
	}))
	defer ok.Close()
	host, port, _ := net.SplitHostPort(strings.TrimPrefix(ok.URL, "http://"))
	if err := run([]string{"healthcheck", "--host", host, "--port", port}, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
		t.Fatalf("healthy server: %v", err)
	}
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "no", 500) }))
	defer bad.Close()
	host, port, _ = net.SplitHostPort(strings.TrimPrefix(bad.URL, "http://"))
	if err := run([]string{"healthcheck", "--host", host, "--port", port}, &bytes.Buffer{}, &bytes.Buffer{}); err == nil {
		t.Fatal("a 500 passed")
	}
	closed := httptest.NewServer(http.NotFoundHandler())
	host, port, _ = net.SplitHostPort(strings.TrimPrefix(closed.URL, "http://"))
	closed.Close()
	if err := run([]string{"healthcheck", "--host", host, "--port", port, "--timeout", "1s"}, &bytes.Buffer{}, &bytes.Buffer{}); err == nil {
		t.Fatal("a closed port passed")
	}
}

func TestInClusterHelpExists(t *testing.T) {
	var out bytes.Buffer
	_ = run([]string{"serve", "--help"}, &out, &out)
	if !strings.Contains(out.String(), "-in-cluster") || !strings.Contains(out.String(), "-ca-file") {
		t.Fatalf("help lacks -in-cluster:\n%s", out.String())
	}
}
