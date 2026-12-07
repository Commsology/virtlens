package httpapi_test

import (
	"compress/gzip"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// The console plugin's calls reach the back end as the console's proxy sends them
// (Authorization: Bearer with the signed-in person's own token, to the plugin pod's
// nginx) and as that nginx forwards them: from a pod address, to a host that is not
// a loopback name (the test request's example.com), with forwarded headers and no
// cookie, Origin or CSRF header. T42.
func consoleCall(token, path string) icReq {
	return icReq{remote: otherIP, path: path, header: map[string]string{
		"Authorization":   "Bearer " + token,
		"X-Forwarded-For": "10.131.0.1",
		"Accept":          "application/json, text/plain, */*",
		"User-Agent":      "Go-http-client/2.0",
	}}
}

func TestTheConsoleProxysTableCallsAreAnsweredWithNoCookieNoCSRFAndNoHostCheck(t *testing.T) {
	e := newICEnv(t, false)
	for _, path := range []string{
		"/api/v1/tables",
		"/api/v1/tables/vms?pageSize=25&sort=name%3Aasc&filter=namespace%3Ain%3Ateam-a",
		"/api/v1/tables/vms?q=a-vm&page=1&pageSize=50",
	} {
		req := consoleCall("tok-alice", path)
		req.header["Accept-Encoding"] = "gzip"
		rec := e.do(req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", path, rec.Code, rec.Body)
		}
		zr, err := gzip.NewReader(rec.Body)
		if err != nil {
			t.Fatalf("%s: the answer is not gzip although the caller accepts it: %v", path, err)
		}
		var answer map[string]any
		if err := json.NewDecoder(zr).Decode(&answer); err != nil {
			t.Fatalf("%s: not JSON: %v", path, err)
		}
		if c := rec.Header().Get("Set-Cookie"); c != "" {
			t.Errorf("%s: the answer sets a cookie: %s", path, c)
		}
		if !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") {
			t.Errorf("%s: content type %q", path, rec.Header().Get("Content-Type"))
		}
		if cc := rec.Header().Get("Access-Control-Allow-Origin"); cc != "" {
			t.Errorf("%s: the answer allows another origin (%s); the plugin calls through the console's own origin", path, cc)
		}
	}
}

func TestTheConsoleProxysTableListHasEveryTableAndALimitedUserStillSeesOnlyTheirRows(t *testing.T) {
	e := newICEnv(t, false)
	var list struct {
		Tables []struct{ ID string }
	}
	rec := e.do(consoleCall("tok-alice", "/api/v1/tables"))
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || len(list.Tables) < 30 {
		t.Fatalf("%v: %d tables", err, len(list.Tables))
	}
	if got := rowIDs(t, e.do(consoleCall("tok-alice", "/api/v1/tables/vms"))); len(got) != 1 || got[0] != "team-a/a-vm" {
		t.Fatalf("alice sees %v", got)
	}
	if got := rowIDs(t, e.do(consoleCall("tok-admin", "/api/v1/tables/vms"))); len(got) != 2 {
		t.Fatalf("the full-read user sees %v", got)
	}
}

func TestAForwardedTokenHeaderSentByTheProxyHopIsIgnoredAndTheBearerTokenIsTheOneUsed(t *testing.T) {
	e := newICEnv(t, false)
	req := consoleCall("tok-alice", "/api/v1/tables/vms")
	req.header["X-Forwarded-Access-Token"] = "tok-admin"
	if got := rowIDs(t, e.do(req)); len(got) != 1 || got[0] != "team-a/a-vm" {
		t.Fatalf("a header from a pod address replaced the caller's own token: %v", got)
	}
}

func TestAPostFromTheConsoleProxyIsStillRefusedBecauseThePluginReadsOnly(t *testing.T) {
	e := newICEnv(t, false)
	req := consoleCall("tok-alice", "/api/v1/tables/vms")
	req.method = "POST"
	if rec := e.do(req); rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST /api/v1/tables/vms: %d", rec.Code)
	}
}
