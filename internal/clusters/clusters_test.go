package clusters_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/clusters"
)

func testPEM(t *testing.T) string {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "test ca"}, NotBefore: time.Now(), NotAfter: time.Now().Add(time.Hour), IsCA: true, BasicConstraintsValid: true}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
}

func noFiles(string) ([]byte, error) { return nil, os.ErrNotExist }

func indent(s string) string {
	return "      " + strings.ReplaceAll(strings.TrimSpace(s), "\n", "\n      ") + "\n"
}

func TestAFileOfClustersIsRead(t *testing.T) {
	ca := testPEM(t)
	file := "clusters:\n" +
		"  - name: prod-east\n    apiUrl: https://API.east.example.com:6443/\n    ca: |\n" + indent(ca) +
		"  - name: lab\n    apiUrl: https://api.lab.example.com:6443\n    prometheusUrl: https://thanos.lab.example.com:9091\n"
	got, err := clusters.Parse([]byte(file), noFiles)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Name != "prod-east" || got[1].Name != "lab" {
		t.Fatalf("clusters = %+v, want prod-east then lab in file order", got)
	}
	if got[0].Host != "https://api.east.example.com:6443" {
		t.Errorf("host = %q, want the address lower-cased with no trailing slash", got[0].Host)
	}
	if string(got[0].CAData) != ca {
		t.Error("the inline CA was not kept")
	}
	if len(got[1].CAData) != 0 {
		t.Error("a cluster with no CA must have none: it must not borrow another cluster's")
	}
	if got[1].PrometheusURL != "https://thanos.lab.example.com:9091" || got[0].PrometheusURL != "" {
		t.Errorf("prometheus urls = %q, %q", got[0].PrometheusURL, got[1].PrometheusURL)
	}
}

func TestACAFileIsReadRelativeToTheClustersFile(t *testing.T) {
	dir := t.TempDir()
	ca := testPEM(t)
	if err := os.WriteFile(filepath.Join(dir, "east.crt"), []byte(ca), 0o600); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "clusters.yaml")
	if err := os.WriteFile(file, []byte("clusters:\n  - {name: east, apiUrl: 'https://api.east.example.com:6443', caFile: east.crt}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := clusters.Load(file)
	if err != nil {
		t.Fatal(err)
	}
	if string(got[0].CAData) != ca {
		t.Error("the CA file was not read")
	}
}

func TestInvalidFilesAreRefusedWithAPlainReason(t *testing.T) {
	ca := testPEM(t)
	seventeen := "clusters:\n"
	for i := range 17 {
		seventeen += fmt.Sprintf("  - {name: c%d, apiUrl: 'https://api%d.example.com'}\n", i, i)
	}
	cases := []struct{ name, file, want string }{
		{"empty", "clusters: []\n", "at least one"},
		{"no name", "clusters:\n  - {apiUrl: 'https://a.example.com'}\n", "name"},
		{"upper case", "clusters:\n  - {name: Prod, apiUrl: 'https://a.example.com'}\n", "name"},
		{"slash", "clusters:\n  - {name: a/b, apiUrl: 'https://a.example.com'}\n", "name"},
		{"space", "clusters:\n  - {name: 'a b', apiUrl: 'https://a.example.com'}\n", "name"},
		{"too long", "clusters:\n  - {name: " + strings.Repeat("a", 33) + ", apiUrl: 'https://a.example.com'}\n", "name"},
		{"reserved", "clusters:\n  - {name: all, apiUrl: 'https://a.example.com'}\n", "all"},
		{"duplicate name", "clusters:\n  - {name: a, apiUrl: 'https://a.example.com'}\n  - {name: a, apiUrl: 'https://b.example.com'}\n", "twice"},
		{"duplicate address", "clusters:\n  - {name: a, apiUrl: 'https://a.example.com'}\n  - {name: b, apiUrl: 'https://A.example.com/'}\n", "same address"},
		{"http", "clusters:\n  - {name: a, apiUrl: 'http://a.example.com'}\n", "https"},
		{"no host", "clusters:\n  - {name: a, apiUrl: 'https://'}\n", "https"},
		{"user info", "clusters:\n  - {name: a, apiUrl: 'https://u:p@a.example.com'}\n", "https"},
		{"path", "clusters:\n  - {name: a, apiUrl: 'https://a.example.com/x'}\n", "https"},
		{"query", "clusters:\n  - {name: a, apiUrl: 'https://a.example.com?x=1'}\n", "https"},
		{"token", "clusters:\n  - {name: a, apiUrl: 'https://a.example.com', token: abc}\n", "credentials"},
		{"password", "clusters:\n  - {name: a, apiUrl: 'https://a.example.com', password: abc}\n", "credentials"},
		{"both CAs", "clusters:\n  - name: a\n    apiUrl: 'https://a.example.com'\n    caFile: x.crt\n    ca: |\n" + indent(ca), "either"},
		{"bad CA", "clusters:\n  - {name: a, apiUrl: 'https://a.example.com', ca: not-a-certificate}\n", "certificate"},
		{"missing CA file", "clusters:\n  - {name: a, apiUrl: 'https://a.example.com', caFile: nope.crt}\n", "nope.crt"},
		{"too many", seventeen, "16"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := clusters.Parse([]byte(c.file), noFiles)
			if err == nil {
				t.Fatal("the file was accepted")
			}
			if !strings.Contains(err.Error(), c.want) {
				t.Errorf("error %q does not mention %q", err, c.want)
			}
			if strings.Contains(err.Error(), "abc") {
				t.Errorf("error %q repeats a secret value", err)
			}
		})
	}
}

func TestNamesAreSafeInUrlsCookiesAndCSV(t *testing.T) {
	for _, ok := range []string{"a", "prod", "prod-east-1", "0lab", strings.Repeat("a", 32)} {
		if !clusters.ValidName(ok) {
			t.Errorf("%q should be a valid name", ok)
		}
	}
	for _, bad := range []string{"", "-a", "a-", "A", "a_b", "a.b", "a/b", "a b", "a;b", "a\"b", "=cmd", "all", "é", strings.Repeat("a", 33)} {
		if clusters.ValidName(bad) {
			t.Errorf("%q should not be a valid name", bad)
		}
	}
}
