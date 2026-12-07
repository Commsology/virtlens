package tables_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/metrics"
	"github.com/neil1taylor/virtlens/internal/metrics/fakeprom"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

const cCertificates = "certificates.cert-manager.io"

var certNow = time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)

func certJSON(name string, left time.Duration) string {
	return fmt.Sprintf(`{"metadata":{"name":%q,"namespace":"prod"},"spec":{"issuerRef":{"name":"ca","kind":"ClusterIssuer"}},"status":{"notAfter":%q}}`,
		name, certNow.Add(left).Format(time.RFC3339))
}

func certSnap(t *testing.T, certs []string, prom map[string]json.RawMessage, nodes ...string) *snapshot.Snapshot {
	t.Helper()
	c := catSnap{of: map[string][]string{cCertificates: certs}, takenAt: certNow}
	for _, n := range nodes {
		c.of[snapshot.ResNodes] = append(c.of[snapshot.ResNodes], fmt.Sprintf(`{"metadata":{"name":%q}}`, n))
	}
	s := c.snapshot(t)
	if prom != nil {
		s.Metrics = metrics.FromRecorded(prom, certNow)
	}
	return s
}

func TestTheCertificatesTableIsRegisteredWithItsColumnsAndNeedsNoOneKind(t *testing.T) {
	tbl := catTable(t, "certificates")
	if tbl.Title != "Certificates" || tbl.Needs != "" {
		t.Errorf("%q needs %q", tbl.Title, tbl.Needs)
	}
	want := map[string]tables.ColType{"name": tables.TypeString, "kind": tables.TypeString, "namespace": tables.TypeString, "issuer": tables.TypeString,
		"notAfter": tables.TypeTime, "daysLeft": tables.TypeInt, "source": tables.TypeString, "autoRenews": tables.TypeBadge, "status": tables.TypeBadge, "reason": tables.TypeString}
	for key, typ := range want {
		c, ok := tbl.Column(key)
		if !ok || c.Type != typ || c.Help == "" {
			t.Errorf("column %s: %+v (found %v)", key, c, ok)
		}
	}
	if c, _ := tbl.Column("daysLeft"); c.Filter != tables.FilterRange || !c.Sort || !c.Default {
		t.Errorf("days left must filter by range, sort and show by default: %+v", c)
	}
	if c, _ := tbl.Column("status"); c.Filter != tables.FilterEnum || !c.Default {
		t.Errorf("status: %+v", c)
	}
}

func TestEveryCertificateIsARowWithItsCellsAndAnUnknownDateIsNilNeverZero(t *testing.T) {
	prom := map[string]json.RawMessage{
		"m20-kubelet-client-cert":   fakeprom.Vector([]string{"node", "node-1", "172800"}),
		"m21-kubelet-serving-cert":  fakeprom.Vector(),
		"m22-apiserver-client-cert": fakeprom.Vector([]string{"3000000"}),
	}
	s := certSnap(t, []string{certJSON("web", 10*24*time.Hour)}, prom, "node-1")
	rows := map[string]tables.Row{}
	for _, r := range catTable(t, "certificates").Rows(s) {
		rows[r.ID] = r
	}
	web := rows["cert-manager/prod/web"].Cells
	for k, want := range map[string]tables.Cell{"name": "web", "kind": "cert-manager Certificate", "namespace": "prod", "issuer": "ClusterIssuer/ca",
		"notAfter": "2026-11-30T12:00:00Z", "daysLeft": int64(10), "autoRenews": "No", "status": "Expires within 30 days"} {
		if web[k] != want {
			t.Errorf("web %s = %v, want %v", k, web[k], want)
		}
	}
	if !strings.Contains(web["reason"].(string), "no renewal scheduled") || web["source"] == nil {
		t.Errorf("reason %v source %v", web["reason"], web["source"])
	}
	kc := rows["kubelet-client/node-1"].Cells
	if kc["daysLeft"] != int64(2) || kc["notAfter"] != "2026-11-22T12:00:00Z" || kc["status"] != "Expires within 3 days" || kc["namespace"] != nil {
		t.Errorf("kubelet client: %v", kc)
	}
	ks := rows["kubelet-serving/node-1"].Cells
	if ks["daysLeft"] != nil || ks["notAfter"] != nil || ks["status"] != "Not known" || ks["reason"] == nil {
		t.Errorf("a figure Prometheus does not hold is not zero: %v", ks)
	}
	api := rows["apiserver-client"].Cells
	if api["daysLeft"] != int64(34) || api["notAfter"] != nil || api["status"] != "Valid (estimate)" || !strings.Contains(api["reason"].(string), "estimate") {
		t.Errorf("api server: %v", api)
	}
	for _, id := range []string{"apiserver-serving", "ingress-default", "kubevirt"} {
		c := rows[id].Cells
		if c["status"] != "Not known" || c["daysLeft"] != nil || c["notAfter"] != nil || !strings.Contains(c["reason"].(string), "Secrets, which VirtLens does not read, so VirtLens cannot tell whether it is close to expiry") {
			t.Errorf("%s: %v", id, c)
		}
	}
}

func TestTheCertificatesTableNeverRefusesAndItsNoteSaysWhatIsNeverReadAndWhatThisUserSees(t *testing.T) {
	tbl := catTable(t, "certificates")
	full := certSnap(t, nil, nil)
	st := tbl.State(full)
	if st.Kind != tables.StateOK || !strings.Contains(st.Message, "VirtLens does not read Secrets") {
		t.Errorf("%+v", st)
	}
	if strings.Contains(st.Message, "your own namespaces") {
		t.Errorf("a full-read user is told they see only their namespaces: %s", st.Message)
	}
	limited := certSnap(t, nil, nil)
	limited.Scope = snapshot.Scope{Namespaces: []string{"prod"}}
	if m := tbl.State(limited).Message; !strings.Contains(m, "your own namespaces") || !strings.Contains(m, "cluster-wide metrics") {
		t.Errorf("a limited user is not told what they miss: %s", m)
	}
	refused := certSnap(t, nil, nil)
	refused.Scope.Refusals = []snapshot.Refusal{{Resource: cCertificates}}
	if st := tbl.State(refused); st.Kind != tables.StateOK {
		t.Errorf("a refused kind is a row that says so, not a refused table: %+v", st)
	}
}

func TestTheCertificatesTableAsksTheSampleItsProblemLikeEveryTableWithMetricColumns(t *testing.T) {
	s := certSnap(t, nil, nil)
	s.Metrics = metrics.NewUnreachable("no route")
	if m := catTable(t, "certificates").State(s).Message; !strings.Contains(m, "no route") {
		t.Errorf("the table does not say Prometheus could not be read: %s", m)
	}
}
