package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/neil1taylor/virtlens/internal/httpapi"
	"github.com/neil1taylor/virtlens/internal/testcluster"
)

func TestTheReadingFlagsAreInTheHelpWithTheArchitecturesDefaults(t *testing.T) {
	var out bytes.Buffer
	_ = run([]string{"serve", "--help"}, &out, &out)
	for _, want := range []string{
		"-refresh", "(default 1m0s)", "-api-timeout", "-namespaces", "-concurrency", "(default 8)",
		"-qps", "(default 50)", "-burst", "(default 100)", "-refresh-rate", "(default 6)",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("help lacks %q:\n%s", want, out.String())
		}
	}
}

func TestReadingFlagsThatCannotWorkAreRefused(t *testing.T) {
	for _, args := range [][]string{
		{"--refresh", "0s"}, {"--api-timeout", "0s"}, {"--concurrency", "0"}, {"--qps", "0"}, {"--burst", "0"}, {"--refresh-rate", "0"},
	} {
		err := run(append([]string{"serve", "--login"}, args...), &bytes.Buffer{}, &bytes.Buffer{})
		if err == nil || !strings.Contains(err.Error(), args[0]) {
			t.Errorf("%v: %v", args, err)
		}
	}
}

func TestTheCollectorIsBuiltFromTheFlags(t *testing.T) {
	o := serveOptions{concurrency: 3, qps: 12.5, burst: 20, namespaces: "prod, dev,,prod"}
	got := collectorOptions(o)
	if got.Concurrency != 3 || got.QPS != 12.5 || got.Burst != 20 || !reflect.DeepEqual(got.Namespaces, []string{"prod", "dev"}) {
		t.Fatalf("%+v", got)
	}
	if got := collectorOptions(serveOptions{}); len(got.Namespaces) != 0 {
		t.Fatalf("no --namespaces gave %v", got.Namespaces)
	}
}

// --kubeconfig reads the cluster through the same collector and cache, as the
// one user, and shares nothing because there is no one to share with.
func TestSingleUserModeReadsTheClusterThroughTheCollector(t *testing.T) {
	c := testcluster.New(t)
	c.AddUser("tok-admin", testcluster.User{Name: "kube:admin", All: true})
	c.AddVM("prod", "web-01", "node-1")
	ca := base64.StdEncoding.EncodeToString(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: c.Certificate().Raw}))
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
  user: {token: tok-admin}
`, c.URL, ca)
	if err := os.WriteFile(path, []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	o := serveOptions{bind: "127.0.0.1", kubeconfig: path, refresh: time.Hour, apiTimeout: 10 * time.Second, concurrency: 8, qps: 50, burst: 100, refreshRate: 6}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	auth, err := authFor(ctx, o)
	if err != nil {
		t.Fatal(err)
	}
	cache := inventoryFor(ctx, o, auth)
	defer cache.Close()
	srv := httptest.NewServer(httpapi.New(httpapi.Config{
		Static: fstest.MapFS{"index.html": {Data: []byte("x")}}, Auth: auth, Cache: cache,
	}))
	defer srv.Close()
	get := func(p string) map[string]any {
		res, err := http.Get(srv.URL + p)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = res.Body.Close() }()
		b, _ := io.ReadAll(res.Body)
		if res.StatusCode != 200 {
			t.Fatalf("%s: %d %s", p, res.StatusCode, b)
		}
		var m map[string]any
		_ = json.Unmarshal(b, &m)
		return m
	}
	rows := get("/api/v1/tables/vms")["rows"].([]any)
	if len(rows) != 1 || rows[0].(map[string]any)["id"] != "prod/web-01" {
		t.Fatalf("rows %v", rows)
	}
	if st := get("/api/v1/status"); st["scope"].(map[string]any)["fullRead"] != true {
		t.Fatalf("status %v", st)
	}
	for _, call := range c.Calls() {
		if call.Method != http.MethodGet && !strings.Contains(call.Path, "selfsubject") {
			t.Errorf("%s %s", call.Method, call.Path)
		}
	}
}

func TestTheAPITimeoutIsTheTimeoutOfEachRequestToTheCluster(t *testing.T) {
	if got := collectorOptions(serveOptions{apiTimeout: 7 * time.Second}).RequestTimeout; got != 7*time.Second {
		t.Fatalf("%v", got)
	}
}
