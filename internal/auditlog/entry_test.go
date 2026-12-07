package auditlog_test

import (
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/auditlog"
)

func line(user, impersonated, agent string, code int, extra string) string {
	imp := ""
	if impersonated != "" {
		imp = `"impersonatedUser":{"username":"` + impersonated + `"},`
	}
	return `{"auditID":"aud-1","stage":"ResponseComplete","verb":"update",` + imp +
		`"user":{"username":"` + user + `"},"userAgent":"` + agent + `",` +
		`"objectRef":{"resource":"virtualmachines","subresource":"start","name":"web","namespace":"shop","apiGroup":"subresources.kubevirt.io"},` +
		`"requestReceivedTimestamp":"2026-11-20T10:00:00.123456Z","responseStatus":{"code":` + itoa(code) + extra + `}}`
}

func itoa(n int) string {
	return string(rune('0'+n/100)) + string(rune('0'+n/10%10)) + string(rune('0'+n%10))
}

func parse(t *testing.T, l string) auditlog.Entry {
	t.Helper()
	e, ok := auditlog.ParseLine(l, time.Unix(0, 0))
	if !ok {
		t.Fatalf("not parsed: %s", l)
	}
	return e
}

func TestAnEntryCarriesWhatTheLogRecords(t *testing.T) {
	e := parse(t, line("alice", "", "virtctl/v1.7.0 (linux/amd64) kubernetes/abc", 200, ""))
	if e.ID != "aud-1" || e.User != "alice" || e.Verb != "update" || e.Resource != "virtualmachines" || e.Subresource != "start" ||
		e.Name != "web" || e.Namespace != "shop" || e.Code != 200 || e.Client != "Command line" || e.Cluster {
		t.Fatalf("%+v", e)
	}
	if !e.At.Equal(time.Date(2026, 11, 20, 10, 0, 0, 123456000, time.UTC)) {
		t.Fatalf("time %v", e.At)
	}
}

func TestAnActionOnBehalfOfAUserIsCreditedToTheUser(t *testing.T) {
	e := parse(t, line("system:serviceaccount:some-app:proxy", "bob", "Go-http-client/2.0", 200, ""))
	if e.User != "bob" || e.ActedThrough != "system:serviceaccount:some-app:proxy" || e.Cluster {
		t.Fatalf("%+v", e)
	}
}

func TestAnImpersonatingPlatformAccountDoesNotMakeTheUserTheCluster(t *testing.T) {
	e := parse(t, line("system:serviceaccount:openshift-cnv:kubevirt-operator", "bob", "x", 200, ""))
	if e.User != "bob" || e.Cluster {
		t.Fatalf("%+v", e)
	}
}

func TestAPlatformServiceAccountIsTheClusterAndACustomerOneIsNot(t *testing.T) {
	cl := parse(t, line("system:serviceaccount:openshift-cnv:kubevirt-handler", "", "virt-handler/v1", 200, ""))
	if !cl.Cluster || cl.User != "system:serviceaccount:openshift-cnv:kubevirt-handler" {
		t.Fatalf("%+v", cl)
	}
	// A customer can make a namespace called openshift-foo: only exact platform names count.
	cu := parse(t, line("system:serviceaccount:openshift-foo:robot", "", "x", 200, ""))
	if cu.Cluster {
		t.Fatalf("%+v", cu)
	}
}

func TestClientTypeComesFromTheUserAgentAndTheRawAgentIsNotKept(t *testing.T) {
	for agent, want := range map[string]string{
		"Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 Chrome/120": "Browser",
		"oc/4.21.0 (linux/amd64) kubernetes/abc":                        "Command line",
		"kubectl/v1.34.0 (darwin/arm64) kubernetes/abc":                 "Command line",
		"virtctl/v1.7.0 (linux/amd64) kubernetes/abc":                   "Command line",
		"terraform-provider-kubernetes/2.0":                             "Other program",
		"":                                                              "Not recorded",
	} {
		if got := parse(t, line("alice", "", agent, 200, "")).Client; got != want {
			t.Errorf("%q: %q want %q", agent, got, want)
		}
	}
}

func TestARefusalKeepsItsCodeAndMessage(t *testing.T) {
	e := parse(t, line("alice", "", "oc/4", 403, `,"message":"forbidden: no start right"`))
	if e.Code != 403 || e.Message != "forbidden: no start right" {
		t.Fatalf("%+v", e)
	}
}

func TestALineThatIsNotAnAuditEventIsSkipped(t *testing.T) {
	for _, l := range []string{``, `not json`, `{}`, `{"verb":"update"}`, `{"auditID":"a","objectRef":{"name":"x"}}`} {
		if _, ok := auditlog.ParseLine(l, time.Unix(0, 0)); ok {
			t.Errorf("%q was parsed", l)
		}
	}
}

func TestWithNoReceivedTimeTheLogsOwnTimeIsUsed(t *testing.T) {
	e, ok := auditlog.ParseLine(`{"auditID":"a","verb":"update","user":{"username":"u"},"objectRef":{"resource":"virtualmachines","name":"x"}}`, time.Unix(1700000000, 0))
	if !ok || !e.At.Equal(time.Unix(1700000000, 0)) {
		t.Fatalf("%+v %v", e, ok)
	}
}

func TestARecordWithNoResponseHasNoCodeAndIsNotMadeUp(t *testing.T) {
	e, ok := auditlog.ParseLine(`{"auditID":"a","verb":"update","user":{"username":"u"},"objectRef":{"resource":"virtualmachines","name":"x"}}`, time.Unix(1, 0))
	if !ok || e.Code != 0 {
		t.Fatalf("%+v %v", e, ok)
	}
}
