package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTheLokiFlagsBecomeAuditReaderOptions(t *testing.T) {
	got, err := lokiOptions(serveOptions{lokiURL: "https://loki.example.com:8080"})
	if err != nil || got.URL != "https://loki.example.com:8080" {
		t.Fatalf("%+v %v", got, err)
	}
	if _, err := lokiOptions(serveOptions{lokiCAFile: "/does/not/exist"}); err == nil {
		t.Error("a missing CA file was accepted")
	}
	bad := filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(bad, []byte("not a certificate"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := lokiOptions(serveOptions{lokiCAFile: bad}); err == nil || !strings.Contains(err.Error(), "--loki-ca-file") {
		t.Errorf("%v", err)
	}
}

func TestInClusterTheDefaultIsTheLokiStackGatewayServiceAndOutOfClusterNothingIsAssumed(t *testing.T) {
	got, err := lokiOptions(serveOptions{inCluster: true})
	if err != nil || got.URL != "https://logging-loki-gateway-http.openshift-logging.svc:8080" {
		t.Fatalf("%+v %v", got, err)
	}
	if got, _ = lokiOptions(serveOptions{}); got.URL != "" {
		t.Errorf("%+v", got)
	}
}

func TestSeveralClustersDoNotReadTheAuditLogAndSayWhy(t *testing.T) {
	file := filepath.Join(t.TempDir(), "clusters.yaml")
	if err := os.WriteFile(file, []byte("clusters:\n  - {name: a, apiUrl: 'https://a.example.com'}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, flag := range [][]string{{"--loki-url", "https://l.example.com"}, {"--loki-ca-file", "ca.pem"}} {
		err := runServe(append([]string{"--login", "--clusters-file", file}, flag...)...)
		if err == nil || !strings.Contains(err.Error(), flag[0]) || !strings.Contains(err.Error(), "audit log") {
			t.Errorf("%v: %v", flag, err)
		}
	}
}
