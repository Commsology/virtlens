package health

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/metrics/fakeprom"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

const idCertificates = "certificates.cert-manager.io"

func certAt(name string, left time.Duration, renewal string) func(w *world) {
	return func(w *world) {
		st := M{"notAfter": taken.Add(left).Format(time.RFC3339), "conditions": L{M{"type": "Ready", "status": "True", "reason": "Ready"}}}
		if renewal != "" {
			st["renewalTime"] = renewal
		}
		w.extra[idCertificates] = append(w.extra[idCertificates], snapshot.Object{"metadata": M{"namespace": "prod", "name": name},
			"spec": M{"issuerRef": M{"name": "ca", "kind": "ClusterIssuer"}}, "status": st})
	}
}

func ttl(id string, d time.Duration) func(w *world) {
	return func(w *world) {
		if id == "m22-apiserver-client-cert" {
			w.prom[id] = fakeprom.Vector([]string{fmt.Sprint(int64(d / time.Second))})
			return
		}
		w.prom[id] = fakeprom.Vector([]string{"node", "node-1", fmt.Sprint(int64(d / time.Second))})
	}
}

func severity(want Severity) func(t *testing.T, f []Finding) {
	return func(t *testing.T, f []Finding) {
		t.Helper()
		if f[0].Severity != want {
			t.Errorf("severity %s, want %s: %s", f[0].Severity, want, f[0].Message)
		}
	}
}

const day = 24 * time.Hour

var ct001Cases = []tcase{
	{name: "a certificate with 90 days left is fine", id: "CT001", edit: certAt("web", 90*day, ""), findings: 0},
	{name: "29 days left with no renewal is a warning", id: "CT001", edit: certAt("web", 29*day, ""), findings: 1,
		in: all(severity(SevWarning), said("web", "29 days", "2026-12-19", "cert-manager has no renewal scheduled"))},
	{name: "6 days left is an error", id: "CT001", edit: certAt("web", 6*day, ""), findings: 1, in: all(severity(SevError), said("6 days"))},
	{name: "expired is an error that says so", id: "CT001", edit: certAt("web", -2*day, ""), findings: 1, in: all(severity(SevError), said("expired", "2 days ago"))},
	{name: "a renewal scheduled for later is not a finding however near the end is", id: "CT001",
		edit: certAt("web", 2*day, taken.Add(time.Hour).Format(time.RFC3339)), findings: 0},
	{name: "a renewal that is overdue is", id: "CT001", edit: certAt("web", 20*day, taken.Add(-day).Format(time.RFC3339)), findings: 1,
		in: all(severity(SevWarning), said("renewal is overdue"))},
	{name: "a kubelet client certificate with 2 days left is information only", id: "CT001", edit: ttl("m20-kubelet-client-cert", 2*day), findings: 1,
		in: all(severity(SevInfo), said("Kubelet client certificate, node-1", "2 days", "70 to 90 percent", "lifetime is not read"))},
	{name: "an expired kubelet serving certificate is still only information", id: "CT001", edit: ttl("m21-kubelet-serving-cert", -time.Hour), findings: 1, in: all(severity(SevInfo), said("has expired"))},
	{name: "a kubelet certificate with 5 days left is not a finding: the platform renews it at 70 to 90 percent of its life", id: "CT001", edit: ttl("m20-kubelet-client-cert", 5*day), findings: 0},
	{name: "API server client certificates at 2 days is information that says it is an estimate", id: "CT001", edit: ttl("m22-apiserver-client-cert", 2*day), findings: 1,
		in: all(severity(SevInfo), said("estimate", "first percentile"))},
	{name: "cannot tell: no metrics sample", id: "CT001", edit: func(w *world) { w.nosamp = true }, findings: 0, notice: true},
	{name: "cannot tell: metrics were never asked for by a limited user", id: "CT001", edit: func(w *world) {
		delete(w.prom, "m20-kubelet-client-cert")
		delete(w.prom, "m21-kubelet-serving-cert")
		delete(w.prom, "m22-apiserver-client-cert")
	}, findings: 0, notice: true},
	{name: "cannot tell: Prometheus holds no kubelet figure for the node", id: "CT001", edit: func(w *world) { w.prom["m20-kubelet-client-cert"] = fakeprom.Vector() }, findings: 0, notice: true},
	{name: "cannot tell: cert-manager Certificates are refused", id: "CT001", edit: refuse(idCertificates), findings: 0, notice: true},
	{name: "cannot tell: a certificate cert-manager has not issued", id: "CT001", findings: 0, notice: true, edit: func(w *world) {
		w.extra[idCertificates] = []snapshot.Object{{"metadata": M{"namespace": "prod", "name": "new"}, "spec": M{"issuerRef": M{"name": "ca"}}}}
	}},
}

func TestCT001JudgesCertificateExpiry(t *testing.T) { runCT001(t, ct001Cases) }

// runCT001 is runT22 for a check that always gives its standing notice: a case says whether there is any other.
func runCT001(t *testing.T, list []tcase) {
	for _, c := range list {
		t.Run(c.id+" "+c.name, func(t *testing.T) {
			fakeTables = map[string]Table{}
			old := TableSource
			TableSource = func(_ *snapshot.Snapshot, id string) Table { return fakeTables[id] }
			defer func() { TableSource = old }()
			w := healthy()
			c.edit(w)
			findings, all := w.run(t, c.id)
			var notices []string
			for _, n := range all {
				if n != StandingCT001Notice {
					notices = append(notices, n)
				}
			}
			if len(findings) != c.findings {
				t.Fatalf("%d findings, want %d: %+v", len(findings), c.findings, findings)
			}
			if c.notice != (len(notices) > 0) {
				t.Errorf("notice wanted %v, got %v", c.notice, notices)
			}
			if c.in != nil && len(findings) > 0 {
				c.in(t, findings)
			}
			for _, f := range findings {
				if f.Message == "" || f.Impact == "" || f.Fix == "" || f.DocURL == "" || f.Kind == "" {
					t.Errorf("finding of %s lacks a field: %+v", c.id, f)
				}
			}
		})
	}
}

func TestCT001SaysWhichCertificatesItCouldNotTellAndWhy(t *testing.T) {
	w := healthy()
	w.prom["m20-kubelet-client-cert"] = fakeprom.Vector()
	w.extra[idCertificates] = []snapshot.Object{{"metadata": M{"namespace": "prod", "name": "new"}, "spec": M{"issuerRef": M{"name": "ca"}}}}
	_, all := w.run(t, "CT001")
	var notices []string
	for _, n := range all {
		if n != StandingCT001Notice {
			notices = append(notices, n)
		}
	}
	if len(notices) != 1 {
		t.Fatalf("one notice besides the standing one, not %d: %v", len(notices), notices)
	}
	for _, want := range []string{"could not tell", "2 certificates", "Kubelet client certificate, node-1", "new", "has not issued it yet", "holds no kubelet_certificate_manager_client_ttl_seconds"} {
		if !strings.Contains(notices[0], want) {
			t.Errorf("the notice does not say %q: %s", want, notices[0])
		}
	}
}

// The certificates whose expiry is in a Secret are in the table as Not known, and CT001 says on every run, on every
// cluster, which well-known ones it did not read, so a cluster cannot show "no findings, no notices" while three
// certificates went unchecked. It is one notice, however many findings there are.
func TestCT001AlwaysSaysWhichCertificatesItDidNotRead(t *testing.T) {
	for name, edit := range map[string]func(w *world){
		"a healthy cluster":         func(w *world) {},
		"with a finding":            certAt("web", 5*day, ""),
		"with no metrics":           func(w *world) { w.nosamp = true },
		"for a limited user":        func(w *world) { w.scope = snapshot.Scope{Namespaces: []string{"prod"}} },
		"with certificates refused": refuse(idCertificates),
	} {
		w := healthy()
		edit(w)
		_, notices := w.run(t, "CT001")
		n := 0
		for _, x := range notices {
			if x == StandingCT001Notice {
				n++
			}
		}
		if n != 1 {
			t.Errorf("%s: the standing notice appears %d times: %v", name, n, notices)
		}
	}
	for _, want := range []string{"API server serving certificate", "ingress default certificate", "KubeVirt's own certificates", "held in Secrets, which VirtLens does not read", "cannot tell whether any is close to expiry"} {
		if !contains(StandingCT001Notice, want) {
			t.Errorf("the standing notice does not say %q: %s", want, StandingCT001Notice)
		}
	}
}

func TestCT001IsNotFoundForAKindTheBundleNeverCaptured(t *testing.T) {
	w := healthy()
	s := w.snap()
	s.Unread = []string{idCertificates}
	res := Run(s)
	found := false
	for _, n := range res.Notices {
		found = found || (strings.Contains(n, "CT001") && strings.Contains(n, "before VirtLens read cert-manager Certificates"))
	}
	if !found {
		t.Errorf("no notice says the Certificates were not captured: %v", res.Notices)
	}
}

func TestCT001RegisteredWithItsPlatformKindAndAPage(t *testing.T) {
	for _, c := range Checks() {
		if c.ID == "CT001" {
			if c.Kind != KindPlatform || c.Title == "" || c.Run == nil || len(c.Needs) != 0 || docURL("CT001") == "" {
				t.Errorf("%+v", c)
			}
			return
		}
	}
	t.Error("CT001 is not registered")
}

func TestCT001CarriesTheDataModelsImpactAndNamesTheKubernetesPage(t *testing.T) {
	w := healthy()
	certAt("web", 5*day, "")(w)
	f, _ := w.run(t, "CT001")
	if len(f) != 1 || !strings.Contains(f[0].Impact, "API, console or VM access") || f[0].DocURL != "https://kubernetes.io/docs/tasks/tls/certificate-rotation/" {
		t.Errorf("%+v", f)
	}
}
