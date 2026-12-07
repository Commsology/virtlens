package auditlog_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/auditlog"
	"github.com/neil1taylor/virtlens/internal/auditlog/fakeloki"
)

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

func setup(t *testing.T) (*fakeloki.Server, *auditlog.Reader, *clock) {
	t.Helper()
	f := fakeloki.New()
	t.Cleanup(f.Close)
	c := &clock{t: time.Date(2026, 11, 21, 12, 0, 0, 0, time.UTC)}
	return f, auditlog.NewReader(auditlog.Options{URL: f.URL, Now: c.now, Timeout: 5 * time.Second}), c
}

func ask(r *auditlog.Reader, token string) *auditlog.Result {
	return r.Read(context.Background(), auditlog.Request{Token: token, Scope: auditlog.Scope{Namespace: "shop", VM: "web"}})
}

func TestTheAuditLogIsReadWithTheUsersTokenByGETOver30Days(t *testing.T) {
	f, r, c := setup(t)
	f.SetLines(line("alice", "", "oc/4", 200, ""))
	res := ask(r, "tok-alice")
	if res.State != auditlog.Read || len(res.Entries) != 1 || res.Entries[0].User != "alice" {
		t.Fatalf("%+v", res)
	}
	reqs := f.Requests()
	if len(reqs) != 1 || reqs[0].Method != "GET" || reqs[0].Authorization != "Bearer tok-alice" || reqs[0].Limit != "200" {
		t.Fatalf("%+v", reqs)
	}
	if !strings.Contains(reqs[0].Query, `objectRef_namespace="shop"`) || !strings.Contains(reqs[0].Query, `objectRef_name=~"web"`) {
		t.Fatalf("query %s", reqs[0].Query)
	}
	wantStart := c.t.Add(-30 * 24 * time.Hour).UnixNano()
	if reqs[0].Start != itoa64(wantStart) || reqs[0].End != itoa64(c.t.UnixNano()) {
		t.Fatalf("range %s..%s", reqs[0].Start, reqs[0].End)
	}
}

func itoa64(n int64) string {
	b := []byte{}
	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}
	return string(b)
}

func TestLinesThatAreNotTheVMsAreDropped(t *testing.T) {
	f, r, _ := setup(t)
	other := strings.Replace(line("alice", "", "oc/4", 200, ""), `"name":"web"`, `"name":"db"`, 1)
	f.SetLines(other, line("alice", "", "oc/4", 200, ""))
	if res := ask(r, "t"); len(res.Entries) != 1 || res.Entries[0].Name != "web" {
		t.Fatalf("%+v", res.Entries)
	}
}

func TestAUserWithoutRightsGetsNotKnownWithTheReasonAndNoOneElsesData(t *testing.T) {
	f, r, _ := setup(t)
	f.SetLines(line("someone-else", "", "oc/4", 200, ""))
	f.AllowOnly("tok-reader")
	res := ask(r, "tok-nobody")
	if res.State != auditlog.NotKnown || len(res.Entries) != 0 || !strings.Contains(res.Reason, "do not allow") {
		t.Fatalf("%+v", res)
	}
	// A refusal is about this user: the next user is still asked.
	if res := ask(r, "tok-reader"); res.State != auditlog.Read || len(res.Entries) != 1 {
		t.Fatalf("%+v", res)
	}
}

func TestACertificateSignInHasNoTokenAndNothingIsAsked(t *testing.T) {
	f, r, _ := setup(t)
	res := ask(r, "")
	if res.State != auditlog.NotKnown || !strings.Contains(res.Reason, "certificate") || len(f.Requests()) != 0 {
		t.Fatalf("%+v %d", res, len(f.Requests()))
	}
}

func TestNoAddressSaysSo(t *testing.T) {
	r := auditlog.NewReader(auditlog.Options{})
	if res := ask(r, "t"); res.State != auditlog.NotKnown || !strings.Contains(res.Reason, "--loki-url") {
		t.Fatalf("%+v", res)
	}
}

func TestAnEmptyAnswerFromAnAuditTenantThatHoldsNothingSaysNoAuditLogIsForwarded(t *testing.T) {
	f, r, _ := setup(t)
	res := ask(r, "t")
	if res.State != auditlog.NotKnown || !strings.Contains(res.Reason, "no audit log") {
		t.Fatalf("%+v", res)
	}
	reqs := f.Requests()
	if len(reqs) != 2 || strings.Contains(reqs[1].Query, "objectRef") || reqs[1].Limit != "1" {
		t.Fatalf("the second request should only look for any audit line: %+v", reqs)
	}
}

func TestAnEmptyAnswerFromAnAuditTenantThatHoldsOtherLinesIsAnEmptyHistory(t *testing.T) {
	f, r, _ := setup(t)
	f.SetLines(strings.Replace(line("alice", "", "oc/4", 200, ""), `"name":"web"`, `"name":"db"`, 1))
	res := ask(r, "t")
	if res.State != auditlog.Read || len(res.Entries) != 0 {
		t.Fatalf("%+v", res)
	}
}

func TestALokiFailureIsNotAskedAgainForFiveMinutes(t *testing.T) {
	f, r, c := setup(t)
	f.FailWith(500)
	res := ask(r, "t")
	if res.State != auditlog.NotKnown || res.Reason != "The LokiStack gateway did not answer." {
		t.Fatalf("the reason should be one plain sentence: %+v", res)
	}
	if !strings.Contains(res.Detail, "HTTP 500") || !strings.Contains(res.Detail, "12:05") {
		t.Fatalf("the raw error and the time of the next try belong in the detail: %+v", res)
	}
	c.t = c.t.Add(4*time.Minute + 59*time.Second)
	f.FailWith(0)
	f.SetLines(line("alice", "", "oc/4", 200, ""))
	if res := ask(r, "u"); res.State != auditlog.NotKnown || len(f.Requests()) != 1 {
		t.Fatalf("asked again too soon: %+v, %d requests", res, len(f.Requests()))
	}
	c.t = c.t.Add(time.Second)
	if res := ask(r, "t"); res.State != auditlog.Read || len(f.Requests()) != 2 {
		t.Fatalf("not asked after five minutes: %+v", res)
	}
}

func TestAFullAnswerSaysTheOldestAreLeftOut(t *testing.T) {
	f, r, _ := setup(t)
	var lines []string
	for i := 0; i < 200; i++ {
		lines = append(lines, line("alice", "", "oc/4", 200, ""))
	}
	f.SetLines(lines...)
	if res := ask(r, "t"); !res.Truncated || len(res.Entries) != 200 {
		t.Fatalf("%v %d", res.Truncated, len(res.Entries))
	}
}

func TestATokenIsNeverSentOverPlainHTTPToAnotherMachine(t *testing.T) {
	r := auditlog.NewReader(auditlog.Options{URL: "http://logging-loki-gateway.example.com:8080"})
	if res := ask(r, "t"); res.State != auditlog.NotKnown || !strings.Contains(res.Reason, "https") {
		t.Fatalf("%+v", res)
	}
}

const plain = "No audit log VirtLens can see was found; this cluster may have no LokiStack; this does not mean nobody acted."

func TestWhenThereIsNoAddressDnsOrConnectionTheReasonSaysPlainlyNoAuditLogWasFound(t *testing.T) {
	dead := fakeloki.New()
	deadURL := dead.URL
	dead.Close() // nothing listens there now: connection refused
	for name, url := range map[string]string{
		"no address":         "",
		"dns":                "https://no-such-gateway.invalid:8080",
		"connection refused": deadURL,
	} {
		r := auditlog.NewReader(auditlog.Options{URL: url, Timeout: 5 * time.Second})
		res := ask(r, "t")
		if res.State != auditlog.NotKnown || !strings.Contains(res.Reason+" "+res.Detail, plain) {
			t.Errorf("%s: %+v", name, res)
		}
		if name != "no address" && (res.Reason != "The LokiStack gateway did not answer." || strings.Contains(res.Reason, "lookup") || strings.Contains(res.Reason, "dial")) {
			t.Errorf("%s: the reason should be one plain sentence with no raw error: %+v", name, res)
		}
		if name == "dns" && !strings.Contains(res.Detail, "no such host") {
			t.Errorf("%s: the raw error should be in the detail: %+v", name, res)
		}
	}
}

func TestAClientErrorOfOneUsersQueryDoesNotSilenceTheAuditLogForEveryone(t *testing.T) {
	for _, code := range []int{400, 429} {
		f, r, _ := setup(t)
		f.FailWith(code)
		res := ask(r, "t")
		if res.State != auditlog.NotKnown || strings.Contains(res.Reason, "will not ask again") {
			t.Fatalf("%d: %+v", code, res)
		}
		f.FailWith(0)
		f.SetLines(line("alice", "", "oc/4", 200, ""))
		if res := ask(r, "u"); res.State != auditlog.Read || len(f.Requests()) != 2 {
			t.Errorf("%d: the next user was not asked: %+v", code, res)
		}
	}
}

func TestARedirectFromTheGatewayIsNotFollowedWithTheToken(t *testing.T) {
	target := fakeloki.New()
	defer target.Close()
	redirector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		http.Redirect(w, req, target.URL+req.URL.Path+"?"+req.URL.RawQuery, http.StatusFound)
	}))
	defer redirector.Close()
	r := auditlog.NewReader(auditlog.Options{URL: redirector.URL, Timeout: 5 * time.Second})
	if res := ask(r, "secret-token"); res.State != auditlog.NotKnown {
		t.Fatalf("%+v", res)
	}
	if n := len(target.Requests()); n != 0 {
		t.Errorf("the redirect was followed, with %d request(s) to the other address", n)
	}
}

func TestARefusalAndAClientErrorKeepTheStatusNumberOutOfTheReason(t *testing.T) {
	for code, want := range map[int]string{403: "do not allow", 429: "refused the audit query"} {
		f, r, _ := setup(t)
		f.FailWith(code)
		res := ask(r, "t")
		if !strings.Contains(res.Reason, want) || strings.Contains(res.Reason, "HTTP") {
			t.Errorf("%d: the reason should be a plain sentence with no status number: %+v", code, res)
		}
		if !strings.Contains(res.Detail, fmt.Sprintf("HTTP %d", code)) {
			t.Errorf("%d: the status number belongs in the detail: %+v", code, res)
		}
	}
}
