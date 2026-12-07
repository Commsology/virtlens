package tables_test

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

func TestTheCertificatesTableMatchesItsGoldenFilesOnTheDemoAndTheLab(t *testing.T) {
	for name, path := range map[string]string{"demo": "../../fixtures/demo/demo.tar.gz", "lab": "../../fixtures/lab-2026-11-21.tar.gz"} {
		b, err := fixtures.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		golden := filepath.Join("testdata", "golden", "certificates-"+name+".json")
		got := catGolden(t, "certificates", b.Snapshot())
		if os.Getenv("UPDATE_GOLDEN") != "" {
			if err := os.WriteFile(golden, got, 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		want, err := os.ReadFile(golden)
		if err != nil {
			t.Errorf("%s: %v (run UPDATE_GOLDEN=1 go test ./internal/tables, and review the file)", golden, err)
			continue
		}
		if !bytes.Equal(got, want) {
			t.Errorf("certificates on %s differs from %s; if the change is intended run UPDATE_GOLDEN=1 go test ./internal/tables and review the diff", name, golden)
		}
	}
}

func statusCounts(s *snapshot.Snapshot) map[string]int {
	out := map[string]int{}
	for _, r := range catTable2("certificates").Rows(s) {
		out[r.Cells["status"].(string)]++
	}
	return out
}

func catTable2(id string) tables.Table { t, _ := tables.Get(id); return t }

// Hand count from the demo's own comment (internal/demo/certificates.go): five cert-manager Certificates, the
// kubelets' client and serving certificates of six nodes and the API server's client certificates, and the three
// that are only in Secrets: 21 rows. Valid are web-tls, five kubelet client and six serving certificates (12); the
// API server's is Valid and an estimate (1); api-tls has its renewal scheduled (1); node-3's kubelet client
// certificate is within 3 days (1); legacy-tls is within 7 days (1); reports-tls is within 30 days (1); new-tls and
// the three Secret-held are not known (4).
func TestTheDemoCertificatesAreCountedByHand(t *testing.T) {
	b, err := fixtures.ReadFile("../../fixtures/demo/demo.tar.gz")
	if err != nil {
		t.Fatal(err)
	}
	got := statusCounts(b.Snapshot())
	want := map[string]int{"Valid": 12, "Valid (estimate)": 1, "Renewal scheduled": 1, "Expires within 3 days": 1, "Expires within 7 days": 1, "Expires within 30 days": 1, "Not known": 4}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: %d, want %d (all: %v)", k, got[k], v, got)
		}
	}
	if len(got) != len(want) {
		t.Errorf("statuses %v", got)
	}
}

// The lab (21 November 2026) holds no cert-manager object (the cluster does not serve it) and no Secret is read,
// so the three Secret-held rows are Not known. The three kubelets' client and serving certificates and the API
// server's client certificates come from Prometheus, hand-worked from prometheus/m20, m21 and m22:
// the remaining lifetime in seconds divided by 86400, rounded down, and the capture time (2026-11-21T13:02:28Z)
// plus those seconds for the expiry. The API server's row is an estimate: 31104000 s is 360 days.
func TestTheLabCertificatesAreThreeNotKnownSecretsSixKubeletsAndOneEstimate(t *testing.T) {
	b, err := fixtures.ReadFile("../../fixtures/lab-2026-11-21.tar.gz")
	if err != nil {
		t.Fatal(err)
	}
	s := b.Snapshot()
	got := statusCounts(s)
	if got["Not known"] != 3 || got["Valid"] != 6 || got["Valid (estimate)"] != 1 || len(got) != 3 {
		t.Errorf("%v", got)
	}
	rows := map[string]map[string]tables.Cell{}
	for _, r := range catTable2("certificates").Rows(s) {
		rows[r.ID] = r.Cells
	}
	for id, w := range map[string]struct {
		days     int64
		notAfter string
	}{
		"kubelet-client/ibm-worker-001":  {674, "2028-09-26T11:31:48Z"},
		"kubelet-serving/ibm-worker-001": {674, "2028-09-26T11:32:19Z"},
		"kubelet-client/ibm-worker-002":  {707, "2028-10-29T07:17:48Z"},
		"kubelet-client/ibm-worker-003":  {714, "2028-11-05T08:06:48Z"},
	} {
		if c := rows[id]; c["daysLeft"] != w.days || c["notAfter"] != w.notAfter || c["status"] != "Valid" {
			t.Errorf("%s: %v", id, c)
		}
	}
	if c := rows["apiserver-client"]; c["daysLeft"] != int64(360) || c["status"] != "Valid (estimate)" || c["notAfter"] != nil {
		t.Errorf("apiserver-client: %v", c)
	}
	for _, id := range []string{"apiserver-serving", "ingress-default", "kubevirt"} {
		if c := rows[id]; c["status"] != "Not known" || c["daysLeft"] != nil || c["notAfter"] != nil || c["reason"] == nil {
			t.Errorf("%s: %v", id, c)
		}
	}
}
