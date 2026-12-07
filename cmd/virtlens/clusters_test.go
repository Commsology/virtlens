package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/pem"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func runServe(args ...string) error {
	return run(append([]string{"serve"}, args...), &bytes.Buffer{}, &bytes.Buffer{})
}

func TestTheClustersFileNeedsTheSignInPageAndSaysWhyNotInAPod(t *testing.T) {
	for _, args := range [][]string{{"--clusters-file", "x.yaml"}, {"--in-cluster", "--clusters-file", "x.yaml"}} {
		err := runServe(args...)
		if err == nil || !strings.Contains(err.Error(), "--login") || !strings.Contains(err.Error(), "--in-cluster serves only the local cluster") {
			t.Errorf("%v: %v", args, err)
		}
	}
}

func TestSeveralClustersRefuseSettingsThatWouldSendOneClustersTokenToAnother(t *testing.T) {
	file := filepath.Join(t.TempDir(), "clusters.yaml")
	if err := os.WriteFile(file, []byte("clusters:\n  - {name: a, apiUrl: 'https://a.example.com'}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, flag := range [][]string{{"--prometheus-url", "https://p.example.com:9091"}, {"--prometheus-tenancy-url", "https://p.example.com:9092"}, {"--prometheus-ca-file", "ca.pem"}} {
		err := runServe(append([]string{"--login", "--clusters-file", file}, flag...)...)
		if err == nil || !strings.Contains(err.Error(), flag[0]) || !strings.Contains(err.Error(), "each cluster in the clusters file") {
			t.Errorf("%v: %v", flag, err)
		}
	}
}

func TestABadClustersFileStopsTheStartWithItsReason(t *testing.T) {
	file := filepath.Join(t.TempDir(), "clusters.yaml")
	if err := os.WriteFile(file, []byte("clusters:\n  - {name: a, apiUrl: 'https://a.example.com', token: sha256~secret}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := runServe("--login", "--clusters-file", file)
	if err == nil || !strings.Contains(err.Error(), "credentials") || strings.Contains(err.Error(), "sha256~secret") {
		t.Fatalf("%v", err)
	}
}

func TestOtherFlagsAreRefusedWithTheClustersFile(t *testing.T) {
	for name, args := range map[string][]string{
		"--context":      {"--login", "--clusters-file", "x", "--context", "a"},
		"--all-contexts": {"--login", "--clusters-file", "x", "--all-contexts"},
	} {
		if err := runServe(args...); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := runServe("--demo", "--all-contexts"); err == nil || !strings.Contains(err.Error(), "--kubeconfig") {
		t.Errorf("--all-contexts without a kubeconfig: %v", err)
	}
}

// twoContexts writes one kubeconfig with a context for each of two fake clusters.
func twoContexts(t *testing.T, a, b *httptest.Server, nameA, nameB string) string {
	t.Helper()
	ca := func(s *httptest.Server) string {
		return base64.StdEncoding.EncodeToString(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: s.Certificate().Raw}))
	}
	path := filepath.Join(t.TempDir(), "config")
	cfg := fmt.Sprintf(`apiVersion: v1
kind: Config
current-context: %[3]s
clusters:
- name: ca
  cluster: {server: %[1]s, certificate-authority-data: %[2]s}
- name: cb
  cluster: {server: %[4]s, certificate-authority-data: %[5]s}
contexts:
- name: %[3]s
  context: {cluster: ca, user: me}
- name: %[6]s
  context: {cluster: cb, user: me}
users:
- name: me
  user: {token: tok-alice}
`, a.URL, ca(a), nameA, b.URL, ca(b), nameB)
	if err := os.WriteFile(path, []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestSeveralKubeconfigContextsEachBecomeAClusterSignedInAtStart(t *testing.T) {
	path := twoContexts(t, fakeCluster(t), fakeCluster(t), "east", "west")
	for _, o := range []serveOptions{
		{bind: "127.0.0.1", kubeconfig: path, kubeContext: "east,west"},
		{bind: "127.0.0.1", kubeconfig: path, allContexts: true},
	} {
		o.loginRate, o.maxSessions, o.maxSessionsPerCluster = 10, 100, 50
		_, list, err := clustersFor(context.Background(), o)
		if err != nil {
			t.Fatal(err)
		}
		if len(list) != 2 || list[0].Name != "east" || list[1].Name != "west" {
			t.Fatalf("clusters %+v", list)
		}
		for _, c := range list {
			if c.Single == nil || c.Single.User.Name != "alice@example.com" || c.Single.Cluster != c.Name || c.Cache == nil || c.Host == "" {
				t.Errorf("cluster %s: %+v", c.Name, c)
			}
			c.Cache.Close()
		}
		if list[0].Single.ClusterKey() == list[1].Single.ClusterKey() {
			t.Error("two clusters have one key")
		}
	}
}

func TestAContextWhoseNameIsNotAValidClusterNameIsGivenOne(t *testing.T) {
	path := twoContexts(t, fakeCluster(t), fakeCluster(t), "admin/api-east:6443", "west")
	_, _, err := clustersFor(context.Background(), serveOptions{bind: "127.0.0.1", kubeconfig: path, kubeContext: "admin/api-east:6443,west", maxSessionsPerCluster: 50})
	if err == nil || !strings.Contains(err.Error(), "--context admin/api-east:6443=<name>") {
		t.Fatalf("%v", err)
	}
	_, list, err := clustersFor(context.Background(), serveOptions{bind: "127.0.0.1", kubeconfig: path, kubeContext: "admin/api-east:6443=east,west", maxSessionsPerCluster: 50})
	if err != nil || list[0].Name != "east" {
		t.Fatalf("%v %+v", err, list)
	}
	for _, c := range list {
		c.Cache.Close()
	}
}

func TestSeveralContextsNeedTwoOrMoreAndDistinctNamesAndLoopback(t *testing.T) {
	path := twoContexts(t, fakeCluster(t), fakeCluster(t), "east", "west")
	for name, o := range map[string]serveOptions{
		"duplicate": {bind: "127.0.0.1", kubeconfig: path, kubeContext: "east=x,west=x"},
		"one":       {bind: "127.0.0.1", kubeconfig: path, kubeContext: "east,"},
		"no bind":   {bind: "0.0.0.0", kubeconfig: path, kubeContext: "east,west"},
	} {
		o.maxSessionsPerCluster = 50
		if _, _, err := clustersFor(context.Background(), o); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestTwoContextsThatPointAtTheSameAPIAreRefused(t *testing.T) {
	one := fakeCluster(t)
	path := twoContexts(t, one, one, "east", "west")
	_, _, err := clustersFor(context.Background(), serveOptions{bind: "127.0.0.1", kubeconfig: path, kubeContext: "east,west", maxSessionsPerCluster: 50})
	if err == nil || !strings.Contains(err.Error(), "same address") {
		t.Fatalf("%v", err)
	}
}
