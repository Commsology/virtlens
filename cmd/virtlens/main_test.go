package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVersionPrintsVersionCommitAndDate(t *testing.T) {
	version, commit, date = "1.2.3", "abc1234", "2026-11-19T10:00:00Z"
	var out bytes.Buffer
	if err := run([]string{"version"}, &out, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"1.2.3", "abc1234", "2026-11-19T10:00:00Z"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("version output %q lacks %q", out.String(), want)
		}
	}
}

func TestUnknownCommandIsAnError(t *testing.T) {
	if err := run([]string{"frobnicate"}, &bytes.Buffer{}, &bytes.Buffer{}); err == nil {
		t.Fatal("expected an error")
	}
}

func TestServeWithoutDemoIsRefusedUntilARealSourceExists(t *testing.T) {
	err := run([]string{"serve"}, &bytes.Buffer{}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "--demo") {
		t.Fatalf("expected an error naming --demo, got %v", err)
	}
}

// A fake cluster API that knows one token and answers SelfSubjectReview.
func fakeCluster(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Header.Get("Authorization") != "Bearer tok-alice" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"kind":"Status","apiVersion":"v1","status":"Failure","reason":"Unauthorized","code":401}`))
			return
		}
		_, _ = w.Write([]byte(`{"kind":"SelfSubjectReview","apiVersion":"authentication.k8s.io/v1","status":{"userInfo":{"username":"alice@example.com","groups":["system:authenticated"]}}}`))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func writeKubeconfig(t *testing.T, server *httptest.Server, user string) string {
	t.Helper()
	ca := base64.StdEncoding.EncodeToString(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}))
	path := filepath.Join(t.TempDir(), "config")
	cfg := fmt.Sprintf(`apiVersion: v1
kind: Config
current-context: lab
clusters:
- name: lab-cluster
  cluster: {server: %s, certificate-authority-data: %s}
contexts:
- name: lab
  context: {cluster: lab-cluster, user: me}
users:
- name: me
  user: %s
`, server.URL, ca, user)
	if err := os.WriteFile(path, []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestSingleUserModeSignsInWithTheKubeconfigsOwnUser(t *testing.T) {
	path := writeKubeconfig(t, fakeCluster(t), "{token: tok-alice}")
	auth, err := authFor(context.Background(), serveOptions{bind: "127.0.0.1", kubeconfig: path})
	if err != nil {
		t.Fatal(err)
	}
	if auth.Single == nil || auth.Single.User.Name != "alice@example.com" || auth.Single.Cluster != "lab-cluster" {
		t.Fatalf("%+v", auth.Single)
	}
}

func TestSingleUserModeSaysPlainlyWhenTheKubeconfigsTokenIsRejected(t *testing.T) {
	path := writeKubeconfig(t, fakeCluster(t), "{token: tok-expired}")
	_, err := authFor(context.Background(), serveOptions{bind: "127.0.0.1", kubeconfig: path})
	if err == nil || !strings.Contains(err.Error(), "rejected") || strings.Contains(err.Error(), "tok-expired") {
		t.Fatalf("%v", err)
	}
}

func TestSingleUserModeRefusesAKubeconfigThatRunsAProgram(t *testing.T) {
	path := writeKubeconfig(t, fakeCluster(t), "{exec: {apiVersion: client.authentication.k8s.io/v1, command: oc}}")
	err := run([]string{"serve", "--kubeconfig", path}, &bytes.Buffer{}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "exec") {
		t.Fatalf("%v", err)
	}
}

func TestSingleUserModeWillNotListenBeyondThisMachine(t *testing.T) {
	path := writeKubeconfig(t, fakeCluster(t), "{token: tok-alice}")
	for _, bind := range []string{"0.0.0.0", "192.168.1.5", "::", ""} {
		err := run([]string{"serve", "--kubeconfig", path, "--bind", bind}, &bytes.Buffer{}, &bytes.Buffer{})
		if err == nil || !strings.Contains(err.Error(), "127.0.0.1") {
			t.Errorf("bind %q: %v", bind, err)
		}
	}
}

func TestOnlyOneModeAtATime(t *testing.T) {
	for _, args := range [][]string{
		{"serve", "--demo", "--login"},
		{"serve", "--demo", "--kubeconfig", "x"},
		{"serve", "--login", "--kubeconfig", "x"},
	} {
		if err := run(args, &bytes.Buffer{}, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "only one") {
			t.Errorf("%v: %v", args, err)
		}
	}
}

func TestTheModeErrorNamesEveryMode(t *testing.T) {
	err := run([]string{"serve"}, &bytes.Buffer{}, &bytes.Buffer{})
	for _, want := range []string{"--demo", "--login", "--kubeconfig"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("error %v lacks %s", err, want)
		}
	}
}

func TestSignInLimitsComeFromTheFlagsAndDefaultToTenAndOneHundred(t *testing.T) {
	auth, err := authFor(context.Background(), serveOptions{bind: "127.0.0.1", login: true, loginRate: 3, maxSessions: 7})
	if err != nil {
		t.Fatal(err)
	}
	if auth.LoginsPerMinute != 3 || auth.MaxSessions != 7 {
		t.Fatalf("%+v", auth)
	}
	for _, args := range [][]string{{"serve", "--login", "--login-rate", "0"}, {"serve", "--login", "--max-sessions", "0"}} {
		if err := run(args, &bytes.Buffer{}, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "at least 1") {
			t.Errorf("%v: %v", args, err)
		}
	}
	var out bytes.Buffer
	_ = run([]string{"serve", "--help"}, &out, &out)
	for _, want := range []string{"-login-rate", "(default 10)", "-max-sessions", "(default 100)"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("help lacks %q:\n%s", want, out.String())
		}
	}
}
