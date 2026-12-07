package main

import (
	"bytes"
	"encoding/base64"
	"encoding/pem"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/testcluster"
)

func captureCluster(t *testing.T) (*testcluster.Cluster, string) {
	t.Helper()
	c := testcluster.New(t)
	c.AddUser("tok-admin", testcluster.User{Name: "jsmith", All: true})
	c.AddVM("payroll-prod", "payroll-db-01", "acme-wkr-7")
	c.AddVM("finance-eu", "hr-web-02", "")
	ca := base64.StdEncoding.EncodeToString(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: c.Certificate().Raw}))
	path := filepath.Join(t.TempDir(), "config")
	cfg := fmt.Sprintf(`apiVersion: v1
kind: Config
current-context: lab
clusters:
- name: acme-prod-cluster
  cluster: {server: %s, certificate-authority-data: %s}
contexts:
- name: lab
  context: {cluster: acme-prod-cluster, user: me}
users:
- name: me
  user: {token: tok-admin}
`, c.URL, ca)
	if err := os.WriteFile(path, []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	return c, path
}

func TestCaptureWritesASanitisedBundleThatLoads(t *testing.T) {
	c, kc := captureCluster(t)
	out := filepath.Join(t.TempDir(), "lab.tar.gz")
	var stderr bytes.Buffer
	if err := run([]string{"capture", "--kubeconfig", kc, "-o", out}, &bytes.Buffer{}, &stderr); err != nil {
		t.Fatal(err)
	}
	b, err := fixtures.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if b.Meta.SanitisationVersion != fixtures.SanitisationVersion {
		t.Fatalf("the bundle on disk is not sanitised: %+v", b.Meta)
	}
	if s := b.Snapshot(); len(s.VMs()) != 2 || len(s.VMIs()) != 1 {
		t.Fatalf("%d VMs %d instances", len(s.VMs()), len(s.VMIs()))
	}
	var buf bytes.Buffer
	if err := fixtures.Write(&buf, b); err != nil {
		t.Fatal(err)
	}
	for _, real := range []string{"payroll", "finance-eu", "hr-web-02", "acme", "jsmith", c.URL} {
		for name, body := range bundleEntries(t, buf.Bytes()) {
			if strings.Contains(strings.ToLower(name+body), real) {
				t.Errorf("%q survived in %s", real, name)
			}
		}
	}
	if v := c.Violations(); len(v) != 0 {
		t.Fatalf("capture wrote to the cluster: %v", v)
	}
	if !strings.Contains(stderr.String(), "check-fixture.sh") {
		t.Errorf("the summary does not point at the grep check:\n%s", stderr.String())
	}
}

func TestCaptureNeedsAKubeconfigAndAnOutputFile(t *testing.T) {
	_, kc := captureCluster(t)
	for _, args := range [][]string{
		{"capture"}, {"capture", "-o", "x.tar.gz"}, {"capture", "--kubeconfig", kc},
	} {
		if err := run(args, &bytes.Buffer{}, &bytes.Buffer{}); err == nil {
			t.Errorf("%v was accepted", args)
		}
	}
}

func TestACaptureThatFailsLeavesNoFileBehind(t *testing.T) {
	_, kc := captureCluster(t)
	raw, _ := os.ReadFile(kc)
	bad := filepath.Join(t.TempDir(), "bad")
	_ = os.WriteFile(bad, []byte(strings.Replace(string(raw), "tok-admin", "tok-wrong", 1)), 0o600)
	out := filepath.Join(t.TempDir(), "lab.tar.gz")
	if err := run([]string{"capture", "--kubeconfig", bad, "-o", out}, &bytes.Buffer{}, &bytes.Buffer{}); err == nil {
		t.Fatal("a rejected token captured something")
	}
	if _, err := os.Stat(out); err == nil {
		t.Fatal("a half-written bundle was left on disk")
	}
	entries, _ := os.ReadDir(filepath.Dir(out))
	if len(entries) != 0 {
		t.Fatalf("temporary files left: %v", entries)
	}
}

func TestCaptureIsInTheHelp(t *testing.T) {
	var out bytes.Buffer
	_ = run([]string{"capture", "--help"}, &out, &out)
	for _, want := range []string{"-kubeconfig", "-o", "-context"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("help lacks %q:\n%s", want, out.String())
		}
	}
}

// A word of the cluster's name that no rule hides must stop the capture, loudly, and leave no file.
func TestACaptureWhoseSanitisedBundleStillHoldsAWordOfTheClustersNameFailsAndWritesNothing(t *testing.T) {
	c, kc := captureCluster(t)
	c.Add(testcluster.VMs, "payroll-prod", "tagged-vm", map[string]any{
		"apiVersion": "kubevirt.io/v1", "kind": "VirtualMachine",
		"metadata": map[string]any{"annotations": map[string]any{"team": "zorblat"}}, // a label value is now replaced; an annotation value is still kept
		"spec":     map[string]any{"runStrategy": "Always"},
	})
	raw, _ := os.ReadFile(kc)
	named := filepath.Join(t.TempDir(), "config")
	_ = os.WriteFile(named, []byte(strings.ReplaceAll(string(raw), "acme-prod-cluster", "zorblat-prod-eude")), 0o600)
	out := filepath.Join(t.TempDir(), "lab.tar.gz")
	err := run([]string{"capture", "--kubeconfig", named, "-o", out}, &bytes.Buffer{}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "zorblat") || !strings.Contains(err.Error(), "not written") {
		t.Fatalf("the capture said %v", err)
	}
	if _, statErr := os.Stat(out); statErr == nil {
		t.Fatal("a bundle was written")
	}
}
