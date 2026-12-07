package main

import (
	"bytes"
	"encoding/base64"
	"encoding/pem"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"

	"github.com/neil1taylor/virtlens/internal/export"
	"github.com/neil1taylor/virtlens/internal/rbacrole"
	"github.com/neil1taylor/virtlens/internal/s3fake"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/testcluster"
)

const (
	cosAccess = "AKIDEXAMPLE0000"
	cosSecret = "s3cr3t-HMAC-key-never-in-a-log"
)

// labCluster is a fake cluster with one admin and one VM.
func labCluster(t *testing.T) *testcluster.Cluster {
	t.Helper()
	c := testcluster.New(t)
	c.AddUser("tok-admin", testcluster.User{Name: "system:serviceaccount:virtlens:virtlens-export", All: true})
	c.AddVM("prod", "web-01", "node-1")
	return c
}

func caPEM(c *testcluster.Cluster) []byte {
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: c.Certificate().Raw})
}

func kubeconfigFor(t *testing.T, c *testcluster.Cluster, token string) string {
	t.Helper()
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
  user: {token: %s}
`, c.URL, base64.StdEncoding.EncodeToString(caPEM(c)), token)
	if err := os.WriteFile(path, []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func runExport(args ...string) (stdout, stderr string, err error) {
	var out, errb bytes.Buffer
	err = run(append([]string{"export"}, args...), &out, &errb)
	return out.String(), errb.String(), err
}

func names(t *testing.T, dir string) []string {
	t.Helper()
	es, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range es {
		out = append(out, e.Name())
	}
	return out
}

func sheets(t *testing.T, path string) []string {
	t.Helper()
	f, err := excelize.OpenFile(path)
	if err != nil {
		t.Fatalf("the workbook does not open: %v", err)
	}
	defer func() { _ = f.Close() }()
	return f.GetSheetList()
}

func hasSheet(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

func noWrites(t *testing.T, c *testcluster.Cluster) {
	t.Helper()
	for _, call := range c.Calls() {
		if call.Method != "GET" && !strings.Contains(call.Path, "selfsubject") {
			t.Errorf("the export changed or tried to change the cluster: %s %s", call.Method, call.Path)
		}
	}
	if v := c.Violations(); len(v) != 0 {
		t.Errorf("violations: %v", v)
	}
}

func TestExportWritesTheNativeWorkbookToADirectoryNamedByTheFileNameRule(t *testing.T) {
	c := labCluster(t)
	dir := t.TempDir()
	if _, _, err := runExport("--kubeconfig", kubeconfigFor(t, c, "tok-admin"), "--layout", "native", "--pvc-dir", dir); err != nil {
		t.Fatal(err)
	}
	got := names(t, dir)
	if len(got) != 1 {
		t.Fatalf("%v", got)
	}
	n, ok := export.ParseFileName(got[0])
	if !ok || n.Layout != "native" || n.Cluster != "lab-cluster" {
		t.Fatalf("%q does not follow the file name rule: %+v %v", got[0], n, ok)
	}
	if s := sheets(t, filepath.Join(dir, got[0])); !hasSheet(s, "Summary") || !hasSheet(s, "Issues") {
		t.Fatalf("not the native layout: %v", s)
	}
	noWrites(t, c)
}

func TestExportWritesTheRVToolsLayoutUnderTheRVToolsName(t *testing.T) {
	c := labCluster(t)
	dir := t.TempDir()
	if _, _, err := runExport("--kubeconfig", kubeconfigFor(t, c, "tok-admin"), "--layout", "rvtools", "--pvc-dir", dir); err != nil {
		t.Fatal(err)
	}
	got := names(t, dir)
	n, ok := export.ParseFileName(got[0])
	if len(got) != 1 || !ok || n.Layout != "rvtools" {
		t.Fatalf("%v %+v", got, n)
	}
	if !hasSheet(sheets(t, filepath.Join(dir, got[0])), "vInfo") {
		t.Fatal("no vInfo sheet")
	}
}

func TestExportToAFileWritesExactlyThatPathAndReplacesAnOldOneWhole(t *testing.T) {
	c := labCluster(t)
	dir := t.TempDir()
	out := filepath.Join(dir, "report.xlsx")
	if err := os.WriteFile(out, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := runExport("--kubeconfig", kubeconfigFor(t, c, "tok-admin"), "-o", out); err != nil {
		t.Fatal(err)
	}
	if got := names(t, dir); len(got) != 1 || got[0] != "report.xlsx" {
		t.Fatalf("%v", got)
	}
	if !hasSheet(sheets(t, out), "Summary") {
		t.Fatal("the old file was not replaced")
	}
}

func TestAFailedExportWritesNothingAndKeepsWhatWasThere(t *testing.T) {
	c := labCluster(t)
	dir := t.TempDir()
	old := filepath.Join(dir, "virtlens-lab-cluster-20200101-0100.xlsx")
	_ = os.WriteFile(old, []byte("old"), 0o600)
	out := filepath.Join(t.TempDir(), "report.xlsx")
	_ = os.WriteFile(out, []byte("old"), 0o600)
	for _, target := range [][]string{{"--pvc-dir", dir, "--keep", "1"}, {"-o", out}} {
		_, stderr, err := runExport(append([]string{"--kubeconfig", kubeconfigFor(t, c, "wrong-token")}, target...)...)
		if err == nil {
			t.Fatalf("%v: a failed read exited zero", target)
		}
		if strings.Contains(err.Error()+stderr, "wrong-token") {
			t.Errorf("the token is in the message: %v %s", err, stderr)
		}
	}
	if got := names(t, dir); len(got) != 1 {
		t.Fatalf("a file was written or deleted: %v", got)
	}
	if b, _ := os.ReadFile(out); string(b) != "old" {
		t.Fatal("the old output was touched")
	}
	if got := names(t, filepath.Dir(out)); len(got) != 1 {
		t.Fatalf("a temporary file was left: %v", got)
	}
}

func TestKeepDeletesOnlyOldVirtLensExportsAfterTheNewOneIsWritten(t *testing.T) {
	c := labCluster(t)
	dir := t.TempDir()
	for _, n := range []string{
		"virtlens-lab-cluster-20200101-0100.xlsx", "virtlens-lab-cluster-20200102-0100.xlsx", "virtlens-lab-cluster-20200103-0100.xlsx",
		"notes.xlsx", "virtlens-lab-cluster.xlsx",
	} {
		_ = os.WriteFile(filepath.Join(dir, n), []byte("old"), 0o600)
	}
	if _, _, err := runExport("--kubeconfig", kubeconfigFor(t, c, "tok-admin"), "--pvc-dir", dir, "--keep", "2"); err != nil {
		t.Fatal(err)
	}
	got := names(t, dir)
	if len(got) != 4 {
		t.Fatalf("%v", got)
	}
	for _, gone := range []string{"virtlens-lab-cluster-20200101-0100.xlsx", "virtlens-lab-cluster-20200102-0100.xlsx"} {
		for _, g := range got {
			if g == gone {
				t.Errorf("%s was kept", gone)
			}
		}
	}
	for _, kept := range []string{"notes.xlsx", "virtlens-lab-cluster.xlsx", "virtlens-lab-cluster-20200103-0100.xlsx"} {
		if !hasSheetName(got, kept) {
			t.Errorf("%s was deleted", kept)
		}
	}
}

func hasSheetName(list []string, want string) bool { return hasSheet(list, want) }

func TestExportUploadsToS3AndTheCredentialsNeverAppearInOutput(t *testing.T) {
	c := labCluster(t)
	srv := s3fake.New(t, "reports", cosAccess)
	caFile := filepath.Join(t.TempDir(), "s3-ca.pem")
	_ = os.WriteFile(caFile, srv.CAPEM(), 0o600)
	t.Setenv("VIRTLENS_S3_ACCESS_KEY_ID", cosAccess)
	t.Setenv("VIRTLENS_S3_SECRET_ACCESS_KEY", cosSecret)
	srv.Put("virtlens/lab/virtlens-lab-cluster-20200101-0100-rvtools.xlsx", []byte("old"))
	srv.Put("virtlens/lab/virtlens-lab-cluster-20200102-0100-rvtools.xlsx", []byte("old"))
	stdout, stderr, err := runExport("--kubeconfig", kubeconfigFor(t, c, "tok-admin"), "--layout", "rvtools",
		"--s3-url", "s3://reports/virtlens/lab", "--s3-endpoint", srv.URL, "--s3-region", "us-east-1", "--s3-ca-file", caFile, "--keep", "2")
	if err != nil {
		t.Fatalf("%v\n%s", err, stderr)
	}
	for _, text := range []string{stdout, stderr} {
		if strings.Contains(text, cosSecret) {
			t.Fatalf("the secret key is in the output:\n%s", text)
		}
	}
	keys := srv.Keys()
	if len(keys) != 2 || keys[0] != "virtlens/lab/virtlens-lab-cluster-20200102-0100-rvtools.xlsx" {
		t.Fatalf("%v", keys)
	}
	newest := strings.TrimPrefix(keys[1], "virtlens/lab/")
	if n, ok := export.ParseFileName(newest); !ok || n.Layout != "rvtools" {
		t.Fatalf("%v", keys)
	}
	body, _ := srv.Object(keys[1])
	if _, err := excelize.OpenReader(bytes.NewReader(body)); err != nil {
		t.Fatalf("the uploaded object is not a workbook: %v", err)
	}
	noWrites(t, c)
}

func TestS3CredentialsCanComeFromAMountedSecretAndAFailureNamesNoValue(t *testing.T) {
	c := labCluster(t)
	srv := s3fake.New(t, "reports", cosAccess)
	caFile := filepath.Join(t.TempDir(), "s3-ca.pem")
	_ = os.WriteFile(caFile, srv.CAPEM(), 0o600)
	creds := t.TempDir()
	_ = os.WriteFile(filepath.Join(creds, "access_key_id"), []byte(cosAccess+"\n"), 0o600)
	_ = os.WriteFile(filepath.Join(creds, "secret_access_key"), []byte(cosSecret+"\n"), 0o600)
	t.Setenv("VIRTLENS_S3_ACCESS_KEY_ID", "")
	t.Setenv("VIRTLENS_S3_SECRET_ACCESS_KEY", "")
	args := []string{"--kubeconfig", kubeconfigFor(t, c, "tok-admin"), "--s3-url", "s3://reports", "--s3-endpoint", srv.URL, "--s3-region", "us-east-1", "--s3-ca-file", caFile}
	if _, stderr, err := runExport(append(args, "--s3-credentials-dir", creds)...); err != nil || strings.Contains(stderr, cosSecret) {
		t.Fatalf("%v\n%s", err, stderr)
	}
	if len(srv.Keys()) != 1 {
		t.Fatalf("%v", srv.Keys())
	}
	_, _, err := runExport(args...)
	if err == nil || !strings.Contains(err.Error(), "VIRTLENS_S3_ACCESS_KEY_ID") || !strings.Contains(err.Error(), "--s3-credentials-dir") {
		t.Fatalf("a missing credential should say where to put it: %v", err)
	}
	_ = os.Remove(filepath.Join(creds, "secret_access_key"))
	if _, _, err := runExport(append(args, "--s3-credentials-dir", creds)...); err == nil || strings.Contains(err.Error(), cosAccess) {
		t.Fatalf("%v", err)
	}
}

func TestAFailedUploadExitsNonZeroWithoutTheSecret(t *testing.T) {
	c := labCluster(t)
	srv := s3fake.New(t, "reports", "another-key")
	caFile := filepath.Join(t.TempDir(), "s3-ca.pem")
	_ = os.WriteFile(caFile, srv.CAPEM(), 0o600)
	t.Setenv("VIRTLENS_S3_ACCESS_KEY_ID", cosAccess)
	t.Setenv("VIRTLENS_S3_SECRET_ACCESS_KEY", cosSecret)
	stdout, stderr, err := runExport("--kubeconfig", kubeconfigFor(t, c, "tok-admin"), "--s3-url", "s3://reports", "--s3-endpoint", srv.URL, "--s3-region", "us-east-1", "--s3-ca-file", caFile)
	if err == nil {
		t.Fatal("a refused upload exited zero")
	}
	if strings.Contains(err.Error()+stdout+stderr, cosSecret) {
		t.Fatal("the secret key is in the output")
	}
	if len(srv.Keys()) != 0 {
		t.Fatalf("%v", srv.Keys())
	}
}

func TestExportInClusterReadsWithThePodsOwnTokenAndCA(t *testing.T) {
	c := labCluster(t)
	u, _ := url.Parse(c.URL)
	dir := t.TempDir()
	caFile := filepath.Join(dir, "ca.crt")
	tokenFile := filepath.Join(dir, "token")
	_ = os.WriteFile(caFile, caPEM(c), 0o600)
	_ = os.WriteFile(tokenFile, []byte("tok-admin\n"), 0o600)
	t.Setenv("KUBERNETES_SERVICE_HOST", u.Hostname())
	t.Setenv("KUBERNETES_SERVICE_PORT", u.Port())
	out := t.TempDir()
	if _, stderr, err := runExport("--in-cluster", "--ca-file", caFile, "--token-file", tokenFile, "--pvc-dir", out); err != nil {
		t.Fatalf("%v\n%s", err, stderr)
	}
	if got := names(t, out); len(got) != 1 {
		t.Fatalf("%v", got)
	}
	sawToken := false
	for _, call := range c.Calls() {
		if call.Token == "tok-admin" {
			sawToken = true
		}
	}
	if !sawToken {
		t.Fatal("the pod's token was not used")
	}
	noWrites(t, c)
}

func TestExportInClusterOutsideAPodSaysSo(t *testing.T) {
	t.Setenv("KUBERNETES_SERVICE_HOST", "")
	t.Setenv("KUBERNETES_SERVICE_PORT", "")
	_, _, err := runExport("--in-cluster", "--pvc-dir", t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "inside a pod") {
		t.Fatalf("%v", err)
	}
}

func TestExportRefusesFlagsThatCannotWork(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(t.TempDir(), "kubeconfig")
	_ = os.WriteFile(cfg, []byte("x"), 0o600)
	for name, tc := range map[string]struct {
		args []string
		want string
	}{
		"no source":            {[]string{"--pvc-dir", dir}, "--kubeconfig"},
		"two sources":          {[]string{"--kubeconfig", cfg, "--in-cluster", "--pvc-dir", dir}, "only one"},
		"no target":            {[]string{"--kubeconfig", cfg}, "-o"},
		"two targets":          {[]string{"--kubeconfig", cfg, "-o", "a.xlsx", "--pvc-dir", dir}, "only one"},
		"bad layout":           {[]string{"--kubeconfig", cfg, "--pvc-dir", dir, "--layout", "csv"}, "native or rvtools"},
		"keep zero":            {[]string{"--kubeconfig", cfg, "--pvc-dir", dir, "--keep", "0"}, "--keep"},
		"keep with a file":     {[]string{"--kubeconfig", cfg, "-o", "a.xlsx", "--keep", "3"}, "--keep"},
		"s3 without endpoint":  {[]string{"--kubeconfig", cfg, "--s3-url", "s3://b/p"}, "--s3-endpoint"},
		"s3 url not s3":        {[]string{"--kubeconfig", cfg, "--s3-url", "https://b/p", "--s3-endpoint", "https://x"}, "s3://"},
		"s3 http endpoint":     {[]string{"--kubeconfig", cfg, "--s3-url", "s3://b/p", "--s3-endpoint", "http://x"}, "https"},
		"a credential flag":    {[]string{"--kubeconfig", cfg, "--pvc-dir", dir, "--s3-secret-key", "x"}, "not defined"},
		"a missing pvc dir":    {[]string{"--kubeconfig", cfg, "--pvc-dir", filepath.Join(dir, "nope")}, "nope"},
		"output not xlsx":      {[]string{"--kubeconfig", cfg, "-o", "a.csv"}, ".xlsx"},
		"s3 flag with pvc dir": {[]string{"--kubeconfig", cfg, "--pvc-dir", dir, "--s3-endpoint", "https://x"}, "--s3-url"},
	} {
		t.Run(name, func(t *testing.T) {
			_, _, err := runExport(tc.args...)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want an error naming %q, got %v", tc.want, err)
			}
		})
	}
}

func TestRBACPrintsTheClusterRoleGeneratedFromTheKindRegistry(t *testing.T) {
	var out bytes.Buffer
	if err := run([]string{"rbac"}, &out, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	want, err := rbacrole.YAML("virtlens-report", snapshot.Kinds())
	if err != nil {
		t.Fatal(err)
	}
	if out.String() != string(want) {
		t.Fatalf("got\n%s\nwant\n%s", out.String(), want)
	}
	out.Reset()
	if err := run([]string{"rbac", "--name", "my-role"}, &out, &bytes.Buffer{}); err != nil || !strings.Contains(out.String(), "name: my-role") {
		t.Fatalf("%v\n%s", err, out.String())
	}
	out.Reset()
	if err := run([]string{"rbac", "--rules-only"}, &out, &bytes.Buffer{}); err != nil || !strings.HasPrefix(out.String(), "- apiGroups:") || strings.Contains(out.String(), "ClusterRole") {
		t.Fatalf("%v\n%s", err, out.String())
	}
}
