package main

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"io/fs"
	"math/big"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/auditlog"
	"github.com/neil1taylor/virtlens/internal/auditlog/fakeloki"
	"github.com/neil1taylor/virtlens/internal/metrics"
	"github.com/neil1taylor/virtlens/internal/metrics/fakeprom"
	"github.com/neil1taylor/virtlens/internal/s3fake"
)

// The fake servers are signed by a certificate that no system authority holds, as a private authority's are. A client
// verifies one only when it is given that authority, and never skips the check.

func caFileOf(t *testing.T, srv *httptest.Server) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "ca.pem")
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw})
	if err := os.WriteFile(file, pemBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	return file
}

func TestMonitoringIsReadOverTLSOnlyWhenItsPrivateCAIsGiven(t *testing.T) {
	prom := fakeprom.New(nil, fakeprom.Options{TLS: true})
	defer prom.Close()
	read := func(o serveOptions) *metrics.Sample {
		o.prometheusURL = prom.URL
		opts, err := prometheusOptions(o)
		if err != nil {
			t.Fatal(err)
		}
		opts.Timeout = 5 * time.Second
		return metrics.NewFetcher(opts).Fetch(context.Background(), metrics.Request{Token: "user-token", ClusterMetrics: true})
	}
	if s := read(serveOptions{}); s.State == metrics.Connected || len(prom.Requests()) != 0 {
		t.Fatalf("an untrusted certificate was accepted: %q, %d requests", s.State, len(prom.Requests()))
	}
	if s := read(serveOptions{prometheusCAFile: caFileOf(t, prom.Server)}); len(prom.Requests()) == 0 {
		t.Fatalf("the server was not reached with its CA given: %q %s", s.State, s.Reason)
	}
}

func TestTheAuditLogIsReadOverTLSOnlyWhenItsPrivateCAIsGiven(t *testing.T) {
	loki := fakeloki.NewTLS()
	defer loki.Close()
	read := func(o serveOptions) *auditlog.Result {
		o.lokiURL = loki.URL
		opts, err := lokiOptions(o)
		if err != nil {
			t.Fatal(err)
		}
		return auditlog.NewReader(opts).Read(context.Background(), auditlog.Request{Token: "user-token", Scope: auditlog.Scope{Namespace: "shop", VM: "web"}})
	}
	if res := read(serveOptions{}); res.State == auditlog.Read || len(loki.Requests()) != 0 {
		t.Fatalf("an untrusted certificate was accepted: %q, %d requests", res.State, len(loki.Requests()))
	}
	if res := read(serveOptions{lokiCAFile: caFileOf(t, loki.Server)}); len(loki.Requests()) == 0 {
		t.Fatalf("the gateway was not reached with its CA given: %q %s", res.State, res.Reason)
	}
}

func TestACAThatDidNotSignTheServersCertificateDoesNotVerifyIt(t *testing.T) {
	loki := fakeloki.NewTLS()
	defer loki.Close()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "another private CA"}, NotBefore: time.Now().Add(-time.Hour),
		NotAfter: time.Now().Add(time.Hour), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	wrong := filepath.Join(t.TempDir(), "other.pem")
	if err := os.WriteFile(wrong, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
	opts, err := lokiOptions(serveOptions{lokiURL: loki.URL, lokiCAFile: wrong})
	if err != nil {
		t.Fatal(err)
	}
	res := auditlog.NewReader(opts).Read(context.Background(), auditlog.Request{Token: "t", Scope: auditlog.Scope{Namespace: "shop", VM: "web"}})
	if res.State == auditlog.Read || len(loki.Requests()) != 0 {
		t.Fatalf("a certificate the given CA did not sign was accepted: %q", res.State)
	}
}

func TestTheExportUploadsToS3OverTLSOnlyWhenItsPrivateCAIsGiven(t *testing.T) {
	c := labCluster(t)
	srv := s3fake.New(t, "reports", cosAccess)
	t.Setenv("VIRTLENS_S3_ACCESS_KEY_ID", cosAccess)
	t.Setenv("VIRTLENS_S3_SECRET_ACCESS_KEY", cosSecret)
	args := []string{"--kubeconfig", kubeconfigFor(t, c, "tok-admin"), "--s3-url", "s3://reports", "--s3-endpoint", srv.URL, "--s3-region", "us-east-1"}
	if _, _, err := runExport(args...); err == nil || len(srv.Keys()) != 0 {
		t.Fatalf("an untrusted certificate was accepted: %v, %v", err, srv.Keys())
	}
	caFile := filepath.Join(t.TempDir(), "s3-ca.pem")
	if err := os.WriteFile(caFile, srv.CAPEM(), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, stderr, err := runExport(append(args, "--s3-ca-file", caFile)...); err != nil || len(srv.Keys()) != 1 {
		t.Fatalf("not uploaded with the CA given: %v %v\n%s", err, srv.Keys(), stderr)
	}
}

func TestACAFileThatHoldsNoCertificateIsRefusedForEveryAddress(t *testing.T) {
	empty := filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(empty, []byte("no certificate here\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := prometheusOptions(serveOptions{prometheusCAFile: empty}); err == nil || !strings.Contains(err.Error(), "--prometheus-ca-file") {
		t.Errorf("monitoring: %v", err)
	}
	if _, err := lokiOptions(serveOptions{lokiCAFile: empty}); err == nil || !strings.Contains(err.Error(), "--loki-ca-file") {
		t.Errorf("logging: %v", err)
	}
	c := labCluster(t)
	srv := s3fake.New(t, "reports", cosAccess)
	t.Setenv("VIRTLENS_S3_ACCESS_KEY_ID", cosAccess)
	t.Setenv("VIRTLENS_S3_SECRET_ACCESS_KEY", cosSecret)
	_, _, err := runExport("--kubeconfig", kubeconfigFor(t, c, "tok-admin"), "--s3-url", "s3://reports", "--s3-endpoint", srv.URL, "--s3-region", "us-east-1", "--s3-ca-file", empty)
	if err == nil || len(srv.Keys()) != 0 {
		t.Errorf("object storage: %v %v", err, srv.Keys())
	}
}

// No flag of any command turns certificate checking off, and no code names the setting that does.
func TestNoCommandOffersToSkipCertificateChecking(t *testing.T) {
	var all bytes.Buffer
	for _, cmd := range []string{"serve", "export", "capture", "rbac"} {
		_ = run([]string{cmd, "-h"}, &all, &all)
	}
	for _, flag := range helpFlag.FindAllStringSubmatch(all.String(), -1) {
		n := strings.ToLower(flag[1])
		if strings.Contains(n, "insecure") || strings.Contains(n, "skip-verify") || strings.Contains(n, "skip-tls") || strings.Contains(n, "no-verify") {
			t.Errorf("--%s looks like a way to skip certificate checking", flag[1])
		}
	}
	if len(helpFlag.FindAllString(all.String(), -1)) < 30 {
		t.Fatal("the help listed too few flags to trust this check")
	}
}

func TestNoProgramCodeSetsInsecureSkipVerify(t *testing.T) {
	skip := regexp.MustCompile(`InsecureSkipVerify|\bInsecure\s*(:|=)\s*true`)
	checked := 0
	for _, root := range []string{"../../cmd", "../../internal"} {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			body, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			checked++
			if loc := skip.FindIndex(body); loc != nil {
				t.Errorf("%s turns certificate checking off: %q", path, body[loc[0]:loc[1]])
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if checked < 100 {
		t.Fatalf("only %d files were read", checked)
	}
}

// The scheduled export is set from the chart, so each flag its CronJob passes must be a flag of `virtlens export`, and the
// one for a private CA must be among them.
func TestTheScheduledExportTemplatePassesOnlyFlagsOfExportIncludingTheS3CA(t *testing.T) {
	var help bytes.Buffer
	_ = run([]string{"export", "-h"}, &help, &help)
	have := map[string]bool{}
	for _, m := range helpFlag.FindAllStringSubmatch(help.String(), -1) {
		have[m[1]] = true
	}
	if !have["s3-ca-file"] {
		t.Fatalf("export has no --s3-ca-file:\n%s", help.String())
	}
	raw, err := os.ReadFile("../../deploy/helm/virtlens/templates/scheduledexport.yaml")
	if err != nil {
		t.Fatal(err)
	}
	tpl := uncommented(string(raw))
	passed := regexp.MustCompile(`(?m)^\s+- (?:\{\{ printf )?"?--([a-z0-9-]+)`).FindAllStringSubmatch(tpl, -1)
	if len(passed) < 8 || !strings.Contains(tpl, "--s3-ca-file=") {
		t.Fatalf("read %d flags; --s3-ca-file in template: %v", len(passed), strings.Contains(tpl, "--s3-ca-file="))
	}
	for _, m := range passed {
		if !have[m[1]] {
			t.Errorf("the scheduled export passes --%s, which virtlens export does not have", m[1])
		}
	}
}
