package httpapi_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/auditlog/fakeloki"
)

type auditAnswer struct {
	Audit struct {
		State     string `json:"state"`
		Reason    string `json:"reason"`
		Detail    string `json:"detail"`
		Truncated bool   `json:"truncated"`
	} `json:"audit"`
	Rows []struct {
		Cells map[string]any `json:"cells"`
	} `json:"rows"`
}

func activityOf(t *testing.T, e *invEnv, token string) (auditAnswer, string) {
	t.Helper()
	c, _ := e.signIn(t, token)
	r := e.get(t, "/api/v1/vms/team-a/a-vm/activity", c)
	if r.StatusCode != 200 {
		t.Fatalf("%d %s", r.StatusCode, r.Body)
	}
	var a auditAnswer
	if err := json.Unmarshal(r.Body, &a); err != nil {
		t.Fatal(err)
	}
	return a, string(r.Body)
}

const danaStart = `{"auditID":"aud-9","stage":"ResponseComplete","verb":"update","user":{"username":"dana"},"userAgent":"virtctl/v1.7.0",` +
	`"objectRef":{"resource":"virtualmachines","subresource":"start","name":"a-vm","namespace":"team-a"},` +
	`"requestReceivedTimestamp":"2026-11-18T10:00:00Z","responseStatus":{"code":200}}`

func newLokiEnv(t *testing.T) (*invEnv, *fakeloki.Server) {
	t.Helper()
	f := fakeloki.New()
	t.Cleanup(f.Close)
	return newInvEnv(t, func(o *invOpts) { o.loki = f.URL }), f
}

func TestTheActivityNamesWhoDidItFromTheAuditLogWithTheUsersOwnToken(t *testing.T) {
	e, f := newLokiEnv(t)
	f.SetLines(danaStart)
	a, _ := activityOf(t, e, "tok-admin")
	if a.Audit.State != "read" {
		t.Fatalf("%+v", a.Audit)
	}
	var named bool
	for _, r := range a.Rows {
		if r.Cells["initiator"] == "dana" && r.Cells["auditId"] == "aud-9" && r.Cells["client"] == "Command line" {
			named = true
		}
	}
	if !named {
		t.Errorf("no row names dana: %+v", a.Rows)
	}
	if reqs := f.Requests(); len(reqs) == 0 || reqs[0].Authorization != "Bearer tok-admin" || reqs[0].Method != "GET" {
		t.Errorf("%+v", reqs)
	}
}

func TestAUserWhoMayNotReadTheAuditLogGetsNoNamesAndTheReason(t *testing.T) {
	e, f := newLokiEnv(t)
	f.SetLines(danaStart)
	f.AllowOnly("tok-admin")
	a, body := activityOf(t, e, "tok-alice")
	if a.Audit.State != "not_known" || !strings.Contains(a.Audit.Reason, "do not allow") {
		t.Fatalf("%+v", a.Audit)
	}
	if strings.Contains(body, "dana") || strings.Contains(body, "aud-9") {
		t.Errorf("another person's audit data reached a user who may not read it: %s", body)
	}
	for _, r := range a.Rows {
		if r.Cells["initiator"] != nil || !strings.Contains(r.Cells["basis"].(string), "do not allow reading the audit log") {
			t.Errorf("%v", r.Cells)
		}
	}
	for _, r := range f.Requests() {
		if r.Authorization != "Bearer tok-alice" {
			t.Errorf("a request used a token that is not alice's: %+v", r)
		}
	}
}

func TestALokiThatFailsIsNotAskedAgainForFiveMinutesAndTheActivityStillComes(t *testing.T) {
	e, f := newLokiEnv(t)
	f.FailWith(503)
	a, _ := activityOf(t, e, "tok-admin")
	if a.Audit.State != "not_known" || a.Audit.Reason != "The LokiStack gateway did not answer." || !strings.Contains(a.Audit.Detail, "HTTP 503") || len(a.Rows) == 0 {
		t.Fatalf("%+v rows %d", a.Audit, len(a.Rows))
	}
	n := len(f.Requests())
	activityOf(t, e, "tok-admin2")
	if len(f.Requests()) != n {
		t.Errorf("Loki was asked again inside the five minutes")
	}
}

func TestAServerWithNoAuditReaderSaysTheAuditLogWasNotRead(t *testing.T) {
	srv := newDemoServer(t)
	res := get(t, srv.URL+"/api/v1/vms/prod/web-02/activity", nil)
	var a auditAnswer
	if err := json.Unmarshal(activityBody(t, res), &a); err != nil {
		t.Fatal(err)
	}
	if a.Audit.State != "not_read" || a.Audit.Reason == "" {
		t.Errorf("%+v", a.Audit)
	}
}
