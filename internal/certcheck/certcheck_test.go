package certcheck_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/certcheck"
	"github.com/neil1taylor/virtlens/internal/metrics"
	"github.com/neil1taylor/virtlens/internal/metrics/fakeprom"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

var now = time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)

const day = 24 * time.Hour

func obj(t *testing.T, s string) snapshot.Object {
	t.Helper()
	var o snapshot.Object
	if err := json.Unmarshal([]byte(s), &o); err != nil {
		t.Fatalf("%v: %s", err, s)
	}
	return o
}

// cm is a cert-manager Certificate. notAfter and renewal are RFC 3339 texts, "" for not set.
func cm(t *testing.T, name, notAfter, renewal string, extra ...string) snapshot.Object {
	t.Helper()
	status := `"conditions":[{"type":"Ready","status":"True","reason":"Ready"}]`
	if notAfter != "" {
		status += fmt.Sprintf(`,"notAfter":%q`, notAfter)
	}
	if renewal != "" {
		status += fmt.Sprintf(`,"renewalTime":%q`, renewal)
	}
	spec := `"issuerRef":{"name":"acme-ca","kind":"ClusterIssuer","group":"cert-manager.io"}`
	for _, e := range extra {
		spec += "," + e
	}
	return obj(t, fmt.Sprintf(`{"metadata":{"name":%q,"namespace":"prod"},"spec":{%s},"status":{%s}}`, name, spec, status))
}

func at(d time.Duration) string { return now.Add(d).Format(time.RFC3339) }

type world struct {
	certs   []snapshot.Object
	nodes   []string
	hco     []string
	sample  *metrics.Sample
	missing []string
	unread  []string
	refused []string
	limited bool
}

func (w world) snap(t *testing.T) *snapshot.Snapshot {
	t.Helper()
	s := &snapshot.Snapshot{TakenAt: now, Missing: w.missing, Unread: w.unread, Metrics: w.sample, Scope: snapshot.Scope{FullRead: !w.limited},
		Objects: map[string][]snapshot.Object{snapshot.ResCertificates: w.certs}}
	for _, n := range w.nodes {
		s.Objects[snapshot.ResNodes] = append(s.Objects[snapshot.ResNodes], obj(t, fmt.Sprintf(`{"metadata":{"name":%q}}`, n)))
	}
	for _, h := range w.hco {
		s.Objects[snapshot.ResHyperConverged] = append(s.Objects[snapshot.ResHyperConverged], obj(t, h))
	}
	for _, r := range w.refused {
		s.Scope.Refusals = append(s.Scope.Refusals, snapshot.Refusal{Resource: r})
	}
	return s
}

func byID(t *testing.T, certs []certcheck.Cert, id string) certcheck.Cert {
	t.Helper()
	for _, c := range certs {
		if c.ID == id {
			return c
		}
	}
	t.Fatalf("no row %q among %v", id, ids(certs))
	return certcheck.Cert{}
}

func ids(certs []certcheck.Cert) []string {
	var out []string
	for _, c := range certs {
		out = append(out, c.ID)
	}
	return out
}

func sampleOf(m map[string]json.RawMessage) *metrics.Sample { return metrics.FromRecorded(m, now) }

// The thresholds are the ticket's: a warning below 30 days and an error below 7, both strict, and an
// error at or after the moment of expiry. The edge itself belongs to the milder side.
func TestACertManagerCertificateWithNoRenewalScheduledIsJudgedAtThirtyAndSevenDays(t *testing.T) {
	for _, c := range []struct {
		name      string
		left      time.Duration
		level     certcheck.Level
		status    string
		daysLeft  int64
		autoRenew string
	}{
		{"far away", 90 * day, certcheck.OK, "Valid", 90, "No"},
		{"exactly 30 days", 30 * day, certcheck.OK, "Valid", 30, "No"},
		{"a second under 30 days", 30*day - time.Second, certcheck.Warning, "Expires within 30 days", 29, "No"},
		{"exactly 7 days", 7 * day, certcheck.Warning, "Expires within 30 days", 7, "No"},
		{"a second under 7 days", 7*day - time.Second, certcheck.Error, "Expires within 7 days", 6, "No"},
		{"a second left", time.Second, certcheck.Error, "Expires within 7 days", 0, "No"},
		{"expires now", 0, certcheck.Error, "Expired", 0, "No"},
		{"expired a second ago", -time.Second, certcheck.Error, "Expired", -1, "No"},
		{"expired three days ago", -3 * day, certcheck.Error, "Expired", -3, "No"},
	} {
		t.Run(c.name, func(t *testing.T) {
			certs := certcheck.Assess(world{certs: []snapshot.Object{cm(t, "web", at(c.left), "")}}.snap(t))
			got := byID(t, certs, "cert-manager/prod/web")
			if got.Level != c.level || got.Status != c.status || !got.HasDays || got.DaysLeft != c.daysLeft || got.AutoRenews != c.autoRenew {
				t.Errorf("level %v status %q days %d (%v) renews %q; want %v %q %d %q", got.Level, got.Status, got.DaysLeft, got.HasDays, got.AutoRenews, c.level, c.status, c.daysLeft, c.autoRenew)
			}
			if !got.HasNotAfter || !got.NotAfter.Equal(now.Add(c.left)) {
				t.Errorf("not after %v (%v)", got.NotAfter, got.HasNotAfter)
			}
		})
	}
}

// A certificate cert-manager will renew by itself is not a problem for being close to expiry, and is when
// its renewal time has passed without a new certificate.
func TestARenewalCertManagerHasScheduledIsNotAProblemAndAnOverdueOneIs(t *testing.T) {
	for _, c := range []struct {
		name    string
		left    time.Duration
		renewIn time.Duration
		extra   []string
		level   certcheck.Level
		status  string
		reason  string
	}{
		{"renewal ahead, 20 days left", 20 * day, 2 * day, nil, certcheck.OK, "Renewal scheduled", ""},
		{"renewal ahead, 2 days left", 2 * day, time.Hour, nil, certcheck.OK, "Renewal scheduled", ""},
		{"renewal ahead, 60 days left", 60 * day, 30 * day, nil, certcheck.OK, "Valid", ""},
		{"renewal time is now, 20 days left: cert-manager is renewing it", 20 * day, 0, nil, certcheck.OK, "Renewal scheduled", "is renewing it"},
		{"renewal time 59 minutes 59 seconds ago, 20 days left", 20 * day, -time.Hour + time.Second, nil, certcheck.OK, "Renewal scheduled", "is renewing it"},
		{"renewal time one hour ago, 20 days left: the first retry after a failed issuance is due", 20 * day, -time.Hour, nil, certcheck.Warning, "Expires within 30 days", "renewal is overdue"},
		{"renewal passed, 5 days left", 5 * day, -day, nil, certcheck.Error, "Expires within 7 days", "renewal is overdue"},
		{"renewal passed, expired", -day, -3 * day, nil, certcheck.Error, "Expired", ""},
		{"renewal ahead but expired", -time.Second, time.Hour, nil, certcheck.Error, "Expired", ""},
		{"renewal disabled by the policy", 20 * day, 2 * day, []string{`"renewal":{"policy":"Disabled","windows":[{"cron":"* * * * *","windowDuration":"1h"}]}`}, certcheck.Warning, "Expires within 30 days", "spec.renewal.policy is Disabled"},
		{"renewal policy RenewBefore is not disabled", 20 * day, 2 * day, []string{`"renewal":{"policy":"RenewBefore"}`}, certcheck.OK, "Renewal scheduled", ""},
		{"no renewal section at all (cert-manager before 1.21 has none): renewing", 20 * day, 2 * day, nil, certcheck.OK, "Renewal scheduled", ""},
		{"renewal disabled and far from the end is not a finding", 90 * day, 60 * day, []string{`"renewal":{"policy":"Disabled"}`}, certcheck.OK, "Valid", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			certs := certcheck.Assess(world{certs: []snapshot.Object{cm(t, "web", at(c.left), at(c.renewIn), c.extra...)}}.snap(t))
			got := byID(t, certs, "cert-manager/prod/web")
			if got.Level != c.level || got.Status != c.status || !strings.Contains(got.Reason, c.reason) {
				t.Errorf("level %v status %q reason %q; want %v %q containing %q", got.Level, got.Status, got.Reason, c.level, c.status, c.reason)
			}
		})
	}
	auto := byID(t, certcheck.Assess(world{certs: []snapshot.Object{cm(t, "web", at(20*day), at(2*day))}}.snap(t)), "cert-manager/prod/web")
	if auto.AutoRenews != "Yes" {
		t.Errorf("a certificate with a renewal time renews: %q", auto.AutoRenews)
	}
	off := byID(t, certcheck.Assess(world{certs: []snapshot.Object{cm(t, "web", at(20*day), at(2*day), `"renewal":{"policy":"Disabled"}`)}}.snap(t)), "cert-manager/prod/web")
	if off.AutoRenews != "No" {
		t.Errorf("a certificate whose policy is Disabled does not renew: %q", off.AutoRenews)
	}
}

// The time in the object may carry any offset; the days left are of the instant, not of the text.
func TestANotAfterWrittenWithAnOffsetIsReadAsTheSameInstant(t *testing.T) {
	plus5 := now.Add(29 * day).In(time.FixedZone("x", 5*3600)).Format(time.RFC3339)
	got := byID(t, certcheck.Assess(world{certs: []snapshot.Object{cm(t, "web", plus5, "")}}.snap(t)), "cert-manager/prod/web")
	if got.Level != certcheck.Warning || got.DaysLeft != 29 || !got.NotAfter.Equal(now.Add(29*day)) || got.NotAfter.Location() != time.UTC {
		t.Errorf("%+v", got)
	}
}

func TestACertManagerCertificateShowsItsIssuerAndKind(t *testing.T) {
	got := byID(t, certcheck.Assess(world{certs: []snapshot.Object{
		cm(t, "web", at(90*day), ""),
		obj(t, `{"metadata":{"name":"plain","namespace":"prod"},"spec":{"issuerRef":{"name":"local"}},"status":{"notAfter":"`+at(90*day)+`"}}`),
	}}.snap(t)), "cert-manager/prod/web")
	if got.Issuer != "ClusterIssuer/acme-ca" || got.Kind != "cert-manager Certificate" || got.Namespace != "prod" || got.Name != "web" || !strings.Contains(got.Source, "cert-manager") {
		t.Errorf("%+v", got)
	}
	// cert-manager's own default for an issuerRef without a kind is Issuer.
	if p := byID(t, certcheck.Assess(world{certs: []snapshot.Object{obj(t, `{"metadata":{"name":"plain","namespace":"prod"},"spec":{"issuerRef":{"name":"local"}},"status":{"notAfter":"`+at(90*day)+`"}}`)}}.snap(t)), "cert-manager/prod/plain"); p.Issuer != "Issuer/local" {
		t.Errorf("issuer %q", p.Issuer)
	}
}

func TestACertManagerCertificateWithoutAReadableDateIsNotKnownAndNeverValid(t *testing.T) {
	for _, c := range []struct {
		name string
		o    snapshot.Object
		why  string
	}{
		{"not issued yet", obj(t, `{"metadata":{"name":"web","namespace":"prod"},"spec":{"issuerRef":{"name":"x"}},"status":{"conditions":[{"type":"Ready","status":"False","reason":"Pending"}]}}`), "has not issued"},
		{"no status", obj(t, `{"metadata":{"name":"web","namespace":"prod"},"spec":{"issuerRef":{"name":"x"}}}`), "has not issued"},
		{"not a time", obj(t, `{"metadata":{"name":"web","namespace":"prod"},"spec":{"issuerRef":{"name":"x"}},"status":{"notAfter":"soon"}}`), "not a time"},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := byID(t, certcheck.Assess(world{certs: []snapshot.Object{c.o}}.snap(t)), "cert-manager/prod/web")
			if got.Level != certcheck.Unknown || got.Status != "Not known" || got.HasNotAfter || got.HasDays || !strings.Contains(got.Reason, c.why) {
				t.Errorf("%+v", got)
			}
		})
	}
	if got := byID(t, certcheck.Assess(world{certs: []snapshot.Object{obj(t, `{"metadata":{"name":"web","namespace":"prod"},"spec":{"issuerRef":{"name":"x"}},"status":{"conditions":[{"type":"Ready","status":"False","reason":"Pending"}]}}`)}}.snap(t)), "cert-manager/prod/web"); !strings.Contains(got.Reason, "Pending") {
		t.Errorf("the Ready condition's reason is the cause: %q", got.Reason)
	}
}

func TestCertManagerCertificatesThatCannotBeListedAreOneNotKnownRowNeverNone(t *testing.T) {
	for _, c := range []struct {
		name string
		w    world
		why  string
	}{
		{"refused", world{refused: []string{snapshot.ResCertificates}}, "may not list"},
		{"inventory made before VirtLens read them", world{unread: []string{snapshot.ResCertificates}}, "before VirtLens read"},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := byID(t, certcheck.Assess(c.w.snap(t)), "cert-manager")
			if got.Level != certcheck.Unknown || got.Status != "Not known" || !strings.Contains(got.Reason, c.why) {
				t.Errorf("%+v", got)
			}
		})
	}
	// A cluster that does not serve the kind has no cert-manager: there is nothing to list, and no row says so.
	for _, c := range certcheck.Assess(world{missing: []string{snapshot.ResCertificates}}.snap(t)) {
		if strings.HasPrefix(c.ID, "cert-manager") {
			t.Errorf("a row for cert-manager on a cluster without it: %+v", c)
		}
	}
	// An empty list of a kind that was read is a known fact: none, so no row.
	for _, c := range certcheck.Assess(world{}.snap(t)) {
		if strings.HasPrefix(c.ID, "cert-manager") {
			t.Errorf("a row for a certificate that does not exist: %+v", c)
		}
	}
}

func sampleWith(client, serving, api string) *metrics.Sample {
	m := map[string]json.RawMessage{}
	if client != "" {
		m["m20-kubelet-client-cert"] = fakeprom.Vector([]string{"node", "node-1", client})
	}
	if serving != "" {
		m["m21-kubelet-serving-cert"] = fakeprom.Vector([]string{"node", "node-1", serving})
	}
	if api != "" {
		m["m22-apiserver-client-cert"] = fakeprom.Vector([]string{api})
	}
	return sampleOf(m)
}

func secs(d time.Duration) string { return fmt.Sprint(int64(d / time.Second)) }

// The kubelet's and the API server's client certificates are rotated by the platform at 70 to 90 percent
// of their life, and VirtLens does not read their lifetime, so how close one is to its end says little: at most
// information, never a warning or an error. The line is 3 days, the most a 30-day certificate can have left when
// it is rotated late (90 percent); the days are read from the figure, not from a date. The API server row is an
// estimate and its status says so.
func TestKubeletAndAPIServerCertificatesAreInformationBelowThreeDaysAndNeverWorse(t *testing.T) {
	for _, c := range []struct {
		name   string
		left   time.Duration
		level  certcheck.Level
		status string
		days   int64
	}{
		{"a month", 30 * day, certcheck.OK, "Valid", 30},
		{"exactly 3 days", 3 * day, certcheck.OK, "Valid", 3},
		{"a second under 3 days", 3*day - time.Second, certcheck.Info, "Expires within 3 days", 2},
		{"a second under a day", day - time.Second, certcheck.Info, "Expires within 3 days", 0},
		{"zero", 0, certcheck.Info, "Expired", 0},
		{"expired an hour ago", -time.Hour, certcheck.Info, "Expired", -1},
	} {
		t.Run(c.name, func(t *testing.T) {
			certs := certcheck.Assess(world{nodes: []string{"node-1"}, sample: sampleWith(secs(c.left), secs(c.left), secs(c.left))}.snap(t))
			for _, id := range []string{"kubelet-client/node-1", "kubelet-serving/node-1", "apiserver-client"} {
				got := byID(t, certs, id)
				want := c.status
				if id == "apiserver-client" {
					want += " (estimate)"
				}
				if got.Level != c.level || got.Status != want || !got.HasDays || got.DaysLeft != c.days {
					t.Errorf("%s: level %v status %q days %d; want %v %q %d", id, got.Level, got.Status, got.DaysLeft, c.level, want, c.days)
				}
				if c.level == certcheck.Info && (!strings.Contains(got.Reason, "70 to 90 percent") || !strings.Contains(got.Reason, "lifetime is not read")) {
					t.Errorf("%s: the reason does not say why this is only information: %q", id, got.Reason)
				}
			}
		})
	}
}

func TestKubeletRowsHaveANotAfterFromTheSampleTimeAndTheAPIServerRowIsAnEstimate(t *testing.T) {
	certs := certcheck.Assess(world{nodes: []string{"node-1"}, sample: sampleWith(secs(10*day), "", secs(40*day))}.snap(t))
	k := byID(t, certs, "kubelet-client/node-1")
	if !k.HasNotAfter || !k.NotAfter.Equal(now.Add(10*day)) || k.Estimate || k.AutoRenews != "Yes" || k.Name != "Kubelet client certificate, node-1" || k.Kind != "Kubelet client certificate" {
		t.Errorf("%+v", k)
	}
	a := byID(t, certs, "apiserver-client")
	if a.HasNotAfter || !a.Estimate || a.AutoRenews != "Not known" || !strings.Contains(a.Reason, "estimate") {
		t.Errorf("the API server row is a percentile read from a histogram, not a date: %+v", a)
	}
}

func TestAMetricFigureThatIsMissingIsNotKnownWithTheReasonAndNeverValid(t *testing.T) {
	for _, c := range []struct {
		name   string
		sample *metrics.Sample
		why    string
	}{
		{"no sample", nil, "no metrics were read"},
		{"unreachable", metrics.NewUnreachable("no route to host"), "no route to host"},
		{"loading", metrics.NewLoading(), "loading"},
		{"not asked (a limited user)", sampleOf(map[string]json.RawMessage{}), "right to read cluster-wide metrics"},
		{"asked, Prometheus holds none (an infinite figure is dropped too)", sampleOf(map[string]json.RawMessage{
			"m20-kubelet-client-cert": fakeprom.Vector(), "m21-kubelet-serving-cert": fakeprom.Vector(), "m22-apiserver-client-cert": fakeprom.Vector()}), "holds no"},
		{"asked, but for another node only", sampleOf(map[string]json.RawMessage{
			"m20-kubelet-client-cert": fakeprom.Vector([]string{"node", "node-2", "100"}), "m21-kubelet-serving-cert": fakeprom.Vector([]string{"node", "node-2", "100"}),
			"m22-apiserver-client-cert": fakeprom.Vector()}), "holds no"},
	} {
		t.Run(c.name, func(t *testing.T) {
			certs := certcheck.Assess(world{nodes: []string{"node-1"}, sample: c.sample}.snap(t))
			for _, id := range []string{"kubelet-client/node-1", "kubelet-serving/node-1", "apiserver-client"} {
				got := byID(t, certs, id)
				if got.Level != certcheck.Unknown || got.Status != "Not known" || got.HasDays || got.HasNotAfter || !strings.Contains(got.Reason, c.why) {
					t.Errorf("%s: %+v, want not known because %q", id, got, c.why)
				}
			}
		})
	}
}

func TestACertificateHeldOnlyInASecretIsNotReadAndSaysSo(t *testing.T) {
	hco := `{"metadata":{"name":"kubevirt-hyperconverged","namespace":"openshift-cnv"},"spec":{"certConfig":{"ca":{"duration":"48h0m0s","renewBefore":"24h0m0s"},"server":{"duration":"24h0m0s","renewBefore":"12h0m0s"}}}}`
	certs := certcheck.Assess(world{hco: []string{hco}}.snap(t))
	for _, id := range []string{"apiserver-serving", "ingress-default", "kubevirt"} {
		got := byID(t, certs, id)
		if got.Level != certcheck.Unknown || got.Status != "Not known" || got.HasNotAfter || got.HasDays || !strings.Contains(got.Reason, "Not read: expiry is held in Secrets, which VirtLens does not read, so VirtLens cannot tell whether it is close to expiry") {
			t.Errorf("%s: %+v", id, got)
		}
	}
	kv := byID(t, certs, "kubevirt")
	if !strings.Contains(kv.Reason, "so VirtLens cannot tell whether it is close to expiry") {
		t.Errorf("the reason does not say VirtLens cannot tell: %q", kv.Reason)
	}
	if kv.AutoRenews != "Yes" || !strings.Contains(kv.Reason, "48h0m0s") || !strings.Contains(kv.Reason, "24h0m0s") || !strings.Contains(kv.Reason, "12h0m0s") {
		t.Errorf("KubeVirt renews its own certificates, and the HyperConverged settings say how: %+v", kv)
	}
	if got := byID(t, certcheck.Assess(world{}.snap(t)), "kubevirt"); got.AutoRenews != "Yes" || strings.Contains(got.Reason, "48h") {
		t.Errorf("without the HyperConverged object the settings are not quoted: %+v", got)
	}
}

func TestEveryRowHasAStableUniqueIDAndNoRowIsValidWithoutAFigure(t *testing.T) {
	certs := certcheck.Assess(world{
		certs: []snapshot.Object{cm(t, "a", at(90*day), ""), cm(t, "b", "", "")}, nodes: []string{"node-1", "node-2"}, sample: sampleWith("9999999", "", ""),
	}.snap(t))
	seen := map[string]bool{}
	for _, c := range certs {
		if seen[c.ID] {
			t.Errorf("duplicate id %q", c.ID)
		}
		seen[c.ID] = true
		if (c.Level == certcheck.OK) != (c.HasDays) {
			t.Errorf("%s is %v with days known %v: a row is judged only on a figure", c.ID, c.Level, c.HasDays)
		}
	}
}

func TestACertificateOfAnotherNamespaceIsNotInALimitedUsersSnapshotSoItIsNotInTheRows(t *testing.T) {
	w := world{limited: true, certs: []snapshot.Object{cm(t, "mine", at(5*day), "")}}
	certs := certcheck.Assess(w.snap(t))
	if len(certs) == 0 || byID(t, certs, "cert-manager/prod/mine").Level != certcheck.Error {
		t.Errorf("%v", ids(certs))
	}
}

func TestANilSnapshotHasNoRows(t *testing.T) {
	if got := certcheck.Assess(nil); len(got) != 0 {
		t.Errorf("%v", got)
	}
}

// A kubelet's notAfter is the moment its sample was taken plus the seconds Prometheus gave, not the moment the
// inventory was taken: the two are read a little apart.
func TestAKubeletNotAfterCountsFromTheSampleTimeNotTheSnapshotTime(t *testing.T) {
	sampleAt := now.Add(10 * time.Minute)
	m := metrics.FromRecorded(map[string]json.RawMessage{"m20-kubelet-client-cert": fakeprom.Vector([]string{"node", "node-1", secs(10 * day)})}, sampleAt)
	got := byID(t, certcheck.Assess(world{nodes: []string{"node-1"}, sample: m}.snap(t)), "kubelet-client/node-1")
	if !got.HasNotAfter || !got.NotAfter.Equal(sampleAt.Add(10*day)) {
		t.Errorf("not after %v, want %v", got.NotAfter, sampleAt.Add(10*day))
	}
}

// The registered HyperConverged version is v1beta1, where the settings are at spec.certConfig; spec.security.certConfig
// is the v1 shape. Both are read, and the registered version's wins.
func TestKubeVirtRotationSettingsAreReadFromTheV1beta1AndTheV1Path(t *testing.T) {
	v1 := `{"metadata":{"name":"h","namespace":"openshift-cnv"},"spec":{"security":{"certConfig":{"ca":{"duration":"11h0m0s","renewBefore":"5h0m0s"},"server":{"duration":"7h0m0s","renewBefore":"3h0m0s"}}}}}`
	beta := `{"metadata":{"name":"h","namespace":"openshift-cnv"},"spec":{"certConfig":{"ca":{"duration":"48h0m0s","renewBefore":"24h0m0s"},"server":{"duration":"24h0m0s","renewBefore":"12h0m0s"}}}}`
	for name, c := range map[string]struct {
		hco  []string
		want []string
		not  []string
	}{
		"v1beta1 only":                      {[]string{beta}, []string{"48h0m0s", "12h0m0s"}, nil},
		"v1 only":                           {[]string{v1}, []string{"11h0m0s", "3h0m0s"}, nil},
		"both: the registered version wins": {[]string{`{"metadata":{"name":"h"},"spec":{"certConfig":{"ca":{"duration":"48h0m0s","renewBefore":"24h0m0s"},"server":{"duration":"24h0m0s","renewBefore":"12h0m0s"}},"security":{"certConfig":{"ca":{"duration":"11h0m0s","renewBefore":"5h0m0s"},"server":{"duration":"7h0m0s","renewBefore":"3h0m0s"}}}}}`}, []string{"48h0m0s"}, []string{"11h0m0s"}},
	} {
		got := byID(t, certcheck.Assess(world{hco: c.hco}.snap(t)), "kubevirt")
		for _, w := range c.want {
			if !strings.Contains(got.Reason, w) {
				t.Errorf("%s: %q is not in %q", name, w, got.Reason)
			}
		}
		for _, n := range c.not {
			if strings.Contains(got.Reason, n) {
				t.Errorf("%s: %q is in %q", name, n, got.Reason)
			}
		}
	}
}
