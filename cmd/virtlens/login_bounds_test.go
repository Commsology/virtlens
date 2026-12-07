package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestPlainLoginBeyondLoopbackNeedsTheClustersFileOrAnAllowList(t *testing.T) {
	// The function that decides cannot block, so a missing refusal fails here at once instead of starting a server.
	for _, bind := range []string{"0.0.0.0", "192.168.1.5", "::", "virtlens.example.com", ""} {
		err := checkLoginBind(serveOptions{login: true, bind: bind})
		if err == nil || !strings.Contains(err.Error(), "--clusters-file") || !strings.Contains(err.Error(), "--allowed-api-hosts") {
			t.Errorf("bind %q: %v", bind, err)
		}
	}
}

// serve must call it: started with a bind beyond loopback and no list, it returns the refusal at once. If the call
// were missing the server would listen, so the test stops it with the signal serve handles and fails.
func TestServeRefusesPlainLoginBeyondLoopbackBeforeListening(t *testing.T) {
	done := make(chan error, 1)
	go func() {
		done <- run([]string{"serve", "--login", "--bind", "0.0.0.0", "--port", "0"}, &bytes.Buffer{}, &bytes.Buffer{})
	}()
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "--allowed-api-hosts") {
			t.Errorf("%v", err)
		}
	case <-time.After(5 * time.Second):
		_ = syscall.Kill(os.Getpid(), syscall.SIGTERM)
		if err := <-done; err != nil {
			t.Logf("serve ended with %v", err)
		}
		t.Fatal("serve started listening on 0.0.0.0 with plain --login and no list of addresses")
	}
}

func TestPlainLoginOnThisMachineNeedsNeitherAndTheOtherWaysAreAllowed(t *testing.T) {
	for name, o := range map[string]serveOptions{
		"loopback":                  {login: true, bind: "127.0.0.1"},
		"localhost":                 {login: true, bind: "localhost"},
		"ipv6 loopback":             {login: true, bind: "::1"},
		"ipv6 loopback in brackets": {login: true, bind: "[::1]"},
		"allow-list":                {login: true, bind: "0.0.0.0", allowedAPIHosts: "api.example.com:6443"},
		"clusters file":             {login: true, bind: "0.0.0.0", clustersFile: "clusters.yaml"},
		"demo off the laptop":       {demo: true, bind: "0.0.0.0"},
		"in-cluster":                {inCluster: true, bind: "0.0.0.0"},
	} {
		if err := checkLoginBind(o); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestTheAllowListIsOnlyForPlainLoginAndMustBeWellFormed(t *testing.T) {
	for name, o := range map[string]serveOptions{
		"not a host":           {login: true, bind: "127.0.0.1", allowedAPIHosts: "https://api.example.com"},
		"with a clusters file": {login: true, bind: "127.0.0.1", clustersFile: "c.yaml", allowedAPIHosts: "api.example.com"},
		"without login":        {demo: true, bind: "127.0.0.1", allowedAPIHosts: "api.example.com"},
	} {
		if err := checkLoginBind(o); err == nil || !strings.Contains(err.Error(), "--allowed-api-hosts") {
			t.Errorf("%s: %v", name, err)
		}
	}
	// Each wrong use is told what is wrong with it, not that "the file lists the addresses" when there is no file.
	if err := checkLoginBind(serveOptions{demo: true, bind: "127.0.0.1", allowedAPIHosts: "api.example.com"}); err == nil || strings.Contains(err.Error(), "the file lists") || !strings.Contains(err.Error(), "--login") {
		t.Errorf("--demo with an allow-list: %v", err)
	}
	if err := checkLoginBind(serveOptions{login: true, bind: "127.0.0.1", clustersFile: "c.yaml", allowedAPIHosts: "api.example.com"}); err == nil || !strings.Contains(err.Error(), "the file lists") {
		t.Errorf("--clusters-file with an allow-list: %v", err)
	}
}

func TestTheAllowListAndTheTotalRateReachTheSignInServer(t *testing.T) {
	auth, err := authFor(context.Background(), serveOptions{login: true, bind: "0.0.0.0", allowedAPIHosts: "api.example.com:6443", loginRate: 10, loginRateTotal: 25, maxSessions: 100})
	if err != nil {
		t.Fatal(err)
	}
	if auth.TotalLoginsPerMinute != 25 || !auth.AllowedAPIHosts.Allows("api.example.com:6443") || auth.AllowedAPIHosts.Allows("other.example.com:6443") {
		t.Errorf("%+v", auth)
	}
}

func TestTheTotalSignInRateIsInTheHelpAndMustBePositive(t *testing.T) {
	var out bytes.Buffer
	_ = run([]string{"serve", "--help"}, &out, &out)
	for _, want := range []string{"-login-rate-total", "(default 60)", "-allowed-api-hosts"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("help lacks %s", want)
		}
	}
	if err := run([]string{"serve", "--login", "--bind", "0.0.0.0", "--login-rate-total", "0"}, &bytes.Buffer{}, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "--login-rate-total") {
		t.Errorf("%v", err)
	}
}

func TestTheTotalSignInRateReachesTheServerOfSeveralClustersFromTheClustersFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "clusters.yaml")
	if err := os.WriteFile(file, []byte("clusters:\n  - {name: a, apiUrl: 'https://a.example.com'}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	auth, list, err := clustersFor(context.Background(), serveOptions{login: true, bind: "127.0.0.1", clustersFile: file,
		loginRate: 10, loginRateTotal: 25, maxSessions: 100, maxSessionsPerCluster: 50, maxSnapshotMemory: 64})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range list {
		c.Cache.Close()
	}
	if auth.TotalLoginsPerMinute != 25 {
		t.Errorf("--login-rate-total did not reach the several-cluster server: %d", auth.TotalLoginsPerMinute)
	}
}

func TestABracketedIPv6BindIsListenedOnAsTheAddressItNames(t *testing.T) {
	for bind, want := range map[string]string{"[::1]": "[::1]:8080", "::1": "[::1]:8080", "127.0.0.1": "127.0.0.1:8080", "0.0.0.0": "0.0.0.0:8080"} {
		if got := listenAddress(bind, 8080); got != want {
			t.Errorf("bind %q: %q, want %q", bind, got, want)
		}
	}
}
