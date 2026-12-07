package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/testcluster"
)

func runMCP(t *testing.T, in string, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	var out, errb bytes.Buffer
	err = mcpCommand(args, strings.NewReader(in), &out, &errb)
	return out.String(), errb.String(), err
}

const mcpInit = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}` + "\n"

func mcpToolLine(id int, tool, args string) string {
	return `{"jsonrpc":"2.0","id":` + strconv.Itoa(id) + `,"method":"tools/call","params":{"name":"` + tool + `","arguments":` + args + `}}` + "\n"
}

// lines parses stdout, which must hold one JSON message per line and nothing else.
func mcpLines(t *testing.T, stdout string) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, l := range strings.Split(strings.TrimSuffix(stdout, "\n"), "\n") {
		var m map[string]any
		if err := json.Unmarshal([]byte(l), &m); err != nil {
			t.Fatalf("stdout holds a line that is not a message: %q", l)
		}
		out = append(out, m)
	}
	return out
}

func mcpRows(t *testing.T, msg map[string]any) []string {
	t.Helper()
	res, _ := msg["result"].(map[string]any)
	sc, _ := res["structuredContent"].(map[string]any)
	data, _ := sc["data"].(map[string]any)
	if data == nil {
		t.Fatalf("no data in %v", msg)
	}
	var ids []string
	for _, r := range data["rows"].([]any) {
		ids = append(ids, r.(map[string]any)["id"].(string))
	}
	return ids
}

func TestMCPOnDemoAnswersOverStdio(t *testing.T) {
	stdout, stderr, err := runMCP(t, mcpInit+mcpToolLine(2, "query_table", `{"table":"vms","pageSize":5}`), "--demo")
	if err != nil {
		t.Fatal(err, stderr)
	}
	msgs := mcpLines(t, stdout)
	if len(msgs) != 2 || len(mcpRows(t, msgs[1])) != 5 {
		t.Fatalf("%s", stdout)
	}
}

func TestMCPOnTheLabBundleShowsNotKnownAsNullAndNeverZero(t *testing.T) {
	stdout, stderr, err := runMCP(t, mcpToolLine(2, "get_report", `{"report":"backups"}`), "--fixture", filepath.Join("..", "..", "fixtures", "lab-2026-11-21.tar.gz"))
	if err != nil {
		t.Fatal(err, stderr)
	}
	res := mcpLines(t, stdout)[0]["result"].(map[string]any)
	sc := res["structuredContent"].(map[string]any)
	if res["isError"] == true || sc["untrusted"] != true || sc["data"] == nil {
		t.Fatalf("%s", stdout)
	}
	if !strings.Contains(stdout, "not known") && !strings.Contains(stdout, "Not known") {
		t.Errorf("the lab has no backup data and the answer does not say it is not known: %.600s", stdout)
	}
}

func TestMCPReadsAsTheKubeconfigsOwnUserAndNobodyElse(t *testing.T) {
	c := testcluster.New(t)
	c.AddUser("tok-admin", testcluster.User{Name: "kube:admin", All: true})
	c.AddUser("tok-alice", testcluster.User{Name: "alice", Namespaces: []string{"team-a"}, ListNamespaces: true})
	c.AddVM("team-a", "a-vm", "node-a")
	c.AddVM("team-b", "b-vm", "node-b")
	q := mcpToolLine(2, "query_table", `{"table":"vms","pageSize":100}`)
	for _, tc := range []struct {
		token string
		want  int
	}{{"tok-admin", 2}, {"tok-alice", 1}} {
		stdout, stderr, err := runMCP(t, q, "--kubeconfig", kubeconfigFor(t, c, tc.token))
		if err != nil {
			t.Fatal(err, stderr)
		}
		if got := mcpRows(t, mcpLines(t, stdout)[0]); len(got) != tc.want {
			t.Errorf("%s sees %v", tc.token, got)
		}
		if strings.Contains(stdout+stderr, tc.token) {
			t.Errorf("the token is in the output")
		}
	}
	if v := c.Violations(); len(v) != 0 {
		t.Fatalf("writes: %v", v)
	}
}

func TestMCPTakesATokenFromTheEnvironmentNeverFromAFlag(t *testing.T) {
	c := testcluster.New(t)
	c.AddUser("tok-alice", testcluster.User{Name: "alice", Namespaces: []string{"team-a"}, ListNamespaces: true})
	c.AddVM("team-a", "a-vm", "node-a")
	c.AddVM("team-b", "b-vm", "node-b")
	ca := filepath.Join(t.TempDir(), "ca.pem")
	if err := writeFile(ca, caPEM(c)); err != nil {
		t.Fatal(err)
	}
	t.Setenv("VIRTLENS_API_URL", c.URL)
	t.Setenv("VIRTLENS_TOKEN", "tok-alice")
	t.Setenv("VIRTLENS_CA_FILE", ca)
	stdout, stderr, err := runMCP(t, mcpToolLine(2, "query_table", `{"table":"vms"}`))
	if err != nil {
		t.Fatal(err, stderr)
	}
	if got := mcpRows(t, mcpLines(t, stdout)[0]); len(got) != 1 || got[0] != "team-a/a-vm" {
		t.Errorf("alice sees %v", got)
	}
	if strings.Contains(stdout+stderr, "tok-alice") {
		t.Error("the token is in the output")
	}
	if _, _, err := runMCP(t, "", "--token", "tok-alice"); err == nil {
		t.Error("a --token flag was accepted: it would show in the process list")
	}
}

func TestMCPNeedsAnExplicitWayToSignIn(t *testing.T) {
	t.Setenv("VIRTLENS_TOKEN", "")
	t.Setenv("VIRTLENS_API_URL", "")
	t.Setenv("KUBECONFIG", filepath.Join(t.TempDir(), "none"))
	t.Setenv("HOME", t.TempDir())
	for name, tc := range map[string]struct {
		args []string
		env  map[string]string
		want string
	}{
		"nothing":          {nil, nil, "kubeconfig"},
		"token, no API":    {nil, map[string]string{"VIRTLENS_TOKEN": "secret-tok"}, "VIRTLENS_API_URL"},
		"demo and fixture": {[]string{"--demo", "--fixture", "x"}, nil, "only one"},
		"demo and kubecfg": {[]string{"--demo", "--kubeconfig", "x"}, nil, "only one"},
		"missing bundle":   {[]string{"--fixture", filepath.Join(t.TempDir(), "no.tar.gz")}, nil, "--fixture"},
		"extra argument":   {[]string{"--demo", "serve"}, nil, "serve"},
	} {
		t.Run(name, func(t *testing.T) {
			for k, v := range tc.env {
				t.Setenv(k, v)
			}
			_, stderr, err := runMCP(t, "", tc.args...)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want an error that mentions %q, got %v", tc.want, err)
			}
			if strings.Contains(err.Error()+stderr, "secret-tok") {
				t.Error("the token is in the error")
			}
		})
	}
}

func TestMCPAnswersAnEndedInputWithoutError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "b.tar.gz")
	if err := fixtures.WriteFile(path, demo.Bundle(demo.DefaultSeed)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := runMCP(t, "", "--fixture", path); err != nil {
		t.Fatal(err)
	}
}

func writeFile(path string, b []byte) error { return os.WriteFile(path, b, 0o600) }
