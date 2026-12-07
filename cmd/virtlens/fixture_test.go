package main

import (
	"bytes"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/httpapi"
)

func TestFixtureServesABundleLikeDemoModeOnLoopbackOnly(t *testing.T) {
	path := filepath.Join(t.TempDir(), "b.tar.gz")
	if err := fixtures.WriteFile(path, demo.Bundle(demo.DefaultSeed)); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"serve", "--fixture", path, "--bind", "0.0.0.0"},
		{"serve", "--fixture", path, "--demo"},
		{"serve", "--fixture", path, "--login"},
		{"serve", "--fixture", path, "--kubeconfig", "x"},
		{"serve", "--fixture", filepath.Join(t.TempDir(), "missing.tar.gz")},
	} {
		if err := run(args, &bytes.Buffer{}, &bytes.Buffer{}); err == nil {
			t.Errorf("%v was accepted", args)
		}
	}
	h, err := fixtureHandler(path)
	if err != nil {
		t.Fatal(err)
	}
	rec := newRecorder()
	h.ServeHTTP(rec, mustGet(t, "/api/v1/tables/vms?pageSize=500"))
	body, _ := io.ReadAll(rec.Body)
	if rec.Code != http.StatusOK || !strings.Contains(string(body), `"id":"prod/web-01"`) {
		t.Fatalf("%d %.300s", rec.Code, body)
	}
	rec = newRecorder()
	h.ServeHTTP(rec, mustGet(t, "/api/v1/session"))
	if !strings.Contains(rec.Body.String(), "demo-cluster") {
		t.Fatalf("session did not name the bundle's cluster: %s", rec.Body.String())
	}
}

func hostRefused(t *testing.T, h http.Handler, host string) int {
	t.Helper()
	req := mustGet(t, "/api/v1/tables/vms")
	req.Host = host
	rec := newRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code
}

// A bundle served with no sign-in must not be readable by a page on another site that rebinds its name to loopback.
func TestFixtureAndLoopbackDemoRefuseARequestForAnyOtherHost(t *testing.T) {
	path := filepath.Join(t.TempDir(), "b.tar.gz")
	if err := fixtures.WriteFile(path, demo.Bundle(demo.DefaultSeed)); err != nil {
		t.Fatal(err)
	}
	fixture, err := fixtureHandler(path)
	if err != nil {
		t.Fatal(err)
	}
	loopbackDemo := httpapi.New(demoConfig(serveOptions{bind: "127.0.0.1"}))
	publicDemo := httpapi.New(demoConfig(serveOptions{bind: "0.0.0.0"}))
	for name, h := range map[string]http.Handler{"fixture": fixture, "demo on loopback": loopbackDemo} {
		for host, want := range map[string]int{"attacker.example:8080": 403, "127.0.0.1:8080": 200, "localhost:8080": 200, "[::1]:8080": 200} {
			if got := hostRefused(t, h, host); got != want {
				t.Errorf("%s, Host %s: %d, want %d", name, host, got, want)
			}
		}
	}
	if got := hostRefused(t, publicDemo, "demo.example.com"); got != 200 {
		t.Errorf("a demo on a public address refused its own host name: %d", got)
	}
}
