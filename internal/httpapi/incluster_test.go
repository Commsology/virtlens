package httpapi_test

import (
	"bytes"
	"encoding/json"
	"encoding/pem"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/neil1taylor/virtlens/internal/collector"
	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/httpapi"
	"github.com/neil1taylor/virtlens/internal/session"
	"github.com/neil1taylor/virtlens/internal/snapcache"
	"github.com/neil1taylor/virtlens/internal/testcluster"
)

// icEnv is VirtLens as it runs in a pod: no sign-in page, no cookies. A user's
// token arrives either in X-Forwarded-Access-Token from the sidecar on the
// loopback address, or in Authorization: Bearer from the console's proxy.
type icEnv struct {
	handler http.Handler
	cluster *testcluster.Cluster
	store   *session.Store
	clock   *testClock
	logs    *bytes.Buffer
	cache   *snapcache.Cache
	auth    *httpapi.Auth
}

const (
	sidecar = "127.0.0.1:41000"
	otherIP = "10.131.0.77:52000"
)

func newICEnv(t *testing.T, nilStore bool) *icEnv { return newICEnvWith(t, nilStore, nil) }

// newICEnvWith lets a test set the limits on the server's Auth before it starts.
func newICEnvWith(t *testing.T, nilStore bool, tune func(*httpapi.Auth)) *icEnv {
	return newICEnvBudget(t, nilStore, tune, nil)
}

// newICEnvBudget also gives the snapshot cache a pod-wide memory budget.
func newICEnvBudget(t *testing.T, nilStore bool, tune func(*httpapi.Auth), budget *snapcache.Budget) *icEnv {
	t.Helper()
	e := &icEnv{clock: &testClock{now: time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC)}, logs: &bytes.Buffer{}}
	e.cluster = testcluster.New(t)
	e.cluster.AddUser("tok-admin", testcluster.User{Name: "kube:admin", All: true})
	e.cluster.AddUser("tok-admin2", testcluster.User{Name: "second-admin", All: true})
	e.cluster.AddUser("tok-alice", testcluster.User{Name: "alice", Namespaces: []string{"team-a"}, ListNamespaces: true})
	e.cluster.AddVM("team-a", "a-vm", "node-a")
	e.cluster.AddVM("team-b", "b-vm", "node-b")
	e.store = session.NewStore(e.clock.Now)
	log := slog.New(slog.NewTextHandler(e.logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	reader := collector.New(collector.Options{Now: e.clock.Now})
	cache := snapcache.New(snapcache.Options{
		Reader:   reader,
		Check:    reader.CanReadEverything,
		Interval: time.Hour, Timeout: 10 * time.Second, Logger: log, Now: e.clock.Now, Budget: budget,
	})
	t.Cleanup(cache.Close)
	e.cache = cache
	ca := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: e.cluster.Certificate().Raw})
	auth := &httpapi.Auth{Now: e.clock.Now, Logger: log, InCluster: &httpapi.InCluster{Host: e.cluster.URL, CAData: ca, Name: "lab"}}
	if !nilStore {
		auth.Sessions = e.store
	}
	if tune != nil {
		tune(auth)
	}
	e.auth = auth
	e.handler = httpapi.New(httpapi.Config{
		Static: fstest.MapFS{"index.html": {Data: []byte("<!doctype html>")}}, Cluster: demo.Cluster(), Cache: cache, Auth: auth,
	})
	return e
}

type icReq struct {
	remote, method, path string
	header               map[string]string
}

func (e *icEnv) do(r icReq) *httptest.ResponseRecorder {
	if r.method == "" {
		r.method = "GET"
	}
	req := httptest.NewRequest(r.method, r.path, nil)
	req.RemoteAddr = r.remote
	for k, v := range r.header {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, req)
	return rec
}

func viaSidecar(token, path string) icReq {
	return icReq{remote: sidecar, path: path, header: map[string]string{"X-Forwarded-Access-Token": token}}
}

func viaBearer(token, path string) icReq {
	return icReq{remote: otherIP, path: path, header: map[string]string{"Authorization": "Bearer " + token}}
}

func rowIDs(t *testing.T, rec *httptest.ResponseRecorder) []string {
	t.Helper()
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	var out struct {
		Rows []struct{ ID string } `json:"rows"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("not JSON: %.200s", rec.Body)
	}
	ids := []string{}
	for _, r := range out.Rows {
		ids = append(ids, r.ID)
	}
	return ids
}

func (e *icEnv) callsWith(token string) int {
	n := 0
	for _, c := range e.cluster.Calls() {
		if c.Token == token {
			n++
		}
	}
	return n
}

func TestTheForwardedTokenFromTheSidecarSignsTheUserIn(t *testing.T) {
	e := newICEnv(t, false)
	rec := e.do(viaSidecar("tok-alice", "/api/v1/session"))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"alice"`) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	for _, remote := range []string{"127.0.0.1:1", "[::1]:1"} {
		r := viaSidecar("tok-alice", "/api/v1/tables/vms")
		r.remote = remote
		if got := rowIDs(t, e.do(r)); len(got) != 1 || got[0] != "team-a/a-vm" {
			t.Fatalf("from %s: %v", remote, got)
		}
	}
}

func TestTheForwardedTokenFromAnyOtherSourceIsIgnored(t *testing.T) {
	e := newICEnv(t, false)
	for _, remote := range []string{otherIP, "192.168.1.5:80", "[2001:db8::1]:443"} {
		for _, path := range []string{"/api/v1/session", "/api/v1/tables/vms", "/api/v1/status"} {
			r := viaSidecar("tok-admin", path)
			r.remote = remote
			if rec := e.do(r); rec.Code != 401 {
				t.Errorf("%s from %s: %d %s", path, remote, rec.Code, rec.Body)
			}
		}
	}
	if n := e.callsWith("tok-admin"); n != 0 {
		t.Fatalf("a spoofed header made %d calls to the cluster with the token it carried", n)
	}
}

func TestASpoofedForwardedTokenCannotBeUsedToSkipTheBearerOrReplaceIt(t *testing.T) {
	e := newICEnv(t, false)
	r := viaBearer("tok-alice", "/api/v1/tables/vms")
	r.header["X-Forwarded-Access-Token"] = "tok-admin"
	if got := rowIDs(t, e.do(r)); len(got) != 1 {
		t.Fatalf("a header from outside the pod changed whose rights apply: %v", got)
	}
	if n := e.callsWith("tok-admin"); n != 0 {
		t.Fatalf("the spoofed token was used %d times", n)
	}
}

func TestABearerRequestIsAnsweredWithThatTokensRightsAndLeavesNothingBehind(t *testing.T) {
	e := newICEnv(t, false)
	if got := rowIDs(t, e.do(viaBearer("tok-admin", "/api/v1/tables/vms"))); len(got) != 2 {
		t.Fatalf("admin sees %v", got)
	}
	for _, path := range []string{"/api/v1/session", "/api/v1/status", "/api/v1/tables", "/api/v1/tables/vms.csv"} {
		rec := e.do(viaBearer("tok-alice", path))
		if rec.Code != 200 {
			t.Errorf("%s: %d %s", path, rec.Code, rec.Body)
		}
		if c := rec.Header().Values("Set-Cookie"); len(c) != 0 {
			t.Errorf("%s set a cookie: %v", path, c)
		}
		if strings.Contains(rec.Body.String(), "team-b") || strings.Contains(rec.Body.String(), "b-vm") {
			t.Errorf("%s leaked another namespace: %.200s", path, rec.Body)
		}
	}
	if e.store.Len() != 0 {
		t.Fatalf("the bearer requests left %d sessions in the store", e.store.Len())
	}
}

func TestALimitedBearerUserSeesOnlyTheirNamespacesAndTheirOwnTokenDoesTheReading(t *testing.T) {
	e := newICEnv(t, false)
	if got := rowIDs(t, e.do(viaBearer("tok-alice", "/api/v1/tables/vms"))); len(got) != 1 || got[0] != "team-a/a-vm" {
		t.Fatalf("alice sees %v", got)
	}
	for _, c := range e.cluster.Calls() {
		if c.Token != "tok-alice" {
			t.Errorf("a call was made with %q, not the user's token: %s %s", c.Token, c.Method, c.Path)
		}
		if strings.HasSuffix(c.Path, "/virtualmachines") && !strings.Contains(c.Path, "/namespaces/team-a/") {
			t.Errorf("read outside alice's namespace: %s", c.Path)
		}
	}
	if v := e.cluster.Violations(); len(v) != 0 {
		t.Fatalf("writes: %v", v)
	}
}

func TestAnUnknownBearerTokenIsRefusedWithoutEchoingIt(t *testing.T) {
	e := newICEnv(t, false)
	rec := e.do(viaBearer("tok-nobody-knows", "/api/v1/tables/vms"))
	if rec.Code != 401 || rec.Header().Get("WWW-Authenticate") == "" {
		t.Fatalf("%d %v %s", rec.Code, rec.Header(), rec.Body)
	}
	if strings.Contains(rec.Body.String()+e.logs.String(), "tok-nobody-knows") {
		t.Fatal("the token reached a response or the log")
	}
	if rec := e.do(icReq{remote: otherIP, path: "/api/v1/tables/vms"}); rec.Code != 401 {
		t.Fatalf("no credential at all: %d", rec.Code)
	}
	if rec := e.do(icReq{remote: otherIP, path: "/api/v1/tables/vms", header: map[string]string{"Authorization": "Basic dXNlcjpwdw=="}}); rec.Code != 401 {
		t.Fatalf("a Basic header: %d", rec.Code)
	}
}

func TestWhoTheTokenBelongsToIsRememberedPerTokenForSixtySeconds(t *testing.T) {
	e := newICEnv(t, false)
	reviews := func() int {
		n := 0
		for _, c := range e.cluster.Calls() {
			if c.Token == "tok-alice" && strings.HasSuffix(c.Path, "/selfsubjectreviews") {
				n++
			}
		}
		return n
	}
	for range 3 {
		rowIDs(t, e.do(viaBearer("tok-alice", "/api/v1/tables/vms")))
	}
	if reviews() != 1 {
		t.Fatalf("three requests made %d identity reviews, want 1", reviews())
	}
	e.clock.Advance(59 * time.Second)
	e.do(viaBearer("tok-alice", "/api/v1/session"))
	if reviews() != 1 {
		t.Fatalf("at 59 s: %d reviews", reviews())
	}
	e.clock.Advance(2 * time.Second)
	e.do(viaBearer("tok-alice", "/api/v1/session"))
	if reviews() != 2 {
		t.Fatalf("at 61 s: %d reviews, want 2", reviews())
	}
	if e.store.Len() != 0 {
		t.Fatal("a session was stored")
	}
}

func TestAnExpiredIdentityDoesNotRebuildTheUsersSnapshot(t *testing.T) {
	e := newICEnv(t, false)
	rowIDs(t, e.do(viaBearer("tok-alice", "/api/v1/tables/vms")))
	before := e.cluster.Lists("virtualmachines")
	e.clock.Advance(2 * time.Minute)
	rowIDs(t, e.do(viaBearer("tok-alice", "/api/v1/tables/vms")))
	if after := e.cluster.Lists("virtualmachines"); after != before {
		t.Fatalf("the second minute read the cluster again: %d list calls, was %d", after, before)
	}
}

func TestTwoFullReadBearerUsersShareOneSetOfListCalls(t *testing.T) {
	e := newICEnv(t, false)
	rowIDs(t, e.do(viaBearer("tok-admin", "/api/v1/tables/vms")))
	rowIDs(t, e.do(viaBearer("tok-admin2", "/api/v1/tables/vms")))
	if n := e.cluster.Lists("virtualmachines"); n != 1 {
		t.Fatalf("%d VM list calls for two administrators, want 1", n)
	}
}

func TestBearerAndForwardedRequestsStayReadOnlyAndThereIsNoSignInPage(t *testing.T) {
	e := newICEnv(t, true)
	for _, mk := range []func(string) icReq{
		func(p string) icReq { return viaBearer("tok-admin", p) },
		func(p string) icReq { return viaSidecar("tok-admin", p) },
	} {
		for _, method := range []string{"POST", "PUT", "PATCH", "DELETE"} {
			for _, p := range []string{"/api/v1/tables/vms", "/api/v1/session", "/api/v1/login", "/api/v1/logout", "/api/v1/login/contexts"} {
				r := mk(p)
				r.method = method
				if rec := e.do(r); rec.Code != 405 {
					t.Errorf("%s %s: %d", method, p, rec.Code)
				}
			}
		}
		if rec := e.do(func() icReq { r := mk("/api/v1/login"); return r }()); rec.Code != 404 {
			t.Errorf("GET /api/v1/login: %d, want 404 (there is no sign-in page in a pod)", rec.Code)
		}
	}
}

func TestRefreshNeedsTheCSRFTokenWhenTheProxyForwardedTheTokenAndNotForABearer(t *testing.T) {
	e := newICEnv(t, false)
	post := func(r icReq) *httptest.ResponseRecorder { r.method = "POST"; return e.do(r) }
	if rec := post(viaSidecar("tok-admin", "/api/v1/refresh")); rec.Code != 403 {
		t.Fatalf("forwarded, no CSRF token: %d", rec.Code)
	}
	var s struct {
		CSRFToken string `json:"csrfToken"`
	}
	if err := json.Unmarshal(e.do(viaSidecar("tok-admin", "/api/v1/session")).Body.Bytes(), &s); err != nil || s.CSRFToken == "" {
		t.Fatalf("no CSRF token in the session answer: %v", err)
	}
	r := viaSidecar("tok-admin", "/api/v1/refresh")
	r.header["X-CSRF-Token"] = s.CSRFToken
	if rec := post(r); rec.Code != 200 {
		t.Fatalf("forwarded with the token: %d %s", rec.Code, rec.Body)
	}
	e.clock.Advance(2 * time.Minute) // the identity is read again; the token must still match
	r = viaSidecar("tok-admin", "/api/v1/refresh")
	r.header["X-CSRF-Token"] = s.CSRFToken
	if rec := post(r); rec.Code != 200 {
		t.Fatalf("after the identity was read again: %d %s", rec.Code, rec.Body)
	}
	if rec := post(viaBearer("tok-admin", "/api/v1/refresh")); rec.Code != 200 {
		t.Fatalf("bearer refresh: %d %s", rec.Code, rec.Body)
	}
	other := viaSidecar("tok-alice", "/api/v1/refresh")
	other.header["X-CSRF-Token"] = s.CSRFToken
	if rec := post(other); rec.Code != 403 {
		t.Fatalf("another user's CSRF token was accepted: %d", rec.Code)
	}
}

func TestNoTokenReachesAResponseOrTheLog(t *testing.T) {
	e := newICEnv(t, false)
	var all strings.Builder
	for _, r := range []icReq{
		viaBearer("tok-alice", "/api/v1/session"), viaSidecar("tok-alice", "/api/v1/tables/vms"),
		viaBearer("tok-alice", "/api/v1/status"), viaBearer("tok-bad", "/api/v1/session"),
	} {
		rec := e.do(r)
		all.WriteString(rec.Header().Get("Set-Cookie") + rec.Body.String())
		for k, v := range rec.Header() {
			all.WriteString(k + strings.Join(v, ","))
		}
	}
	all.WriteString(e.logs.String())
	for _, tok := range []string{"tok-alice", "tok-bad"} {
		if strings.Contains(all.String(), tok) {
			t.Fatalf("%s appears in a response or the log", tok)
		}
	}
}

func TestRejectedTokensNeverBlockATokenTheClusterAccepts(t *testing.T) {
	e := newICEnv(t, false)
	// Every user behind the console's proxy shares one address. A flood of bad
	// tokens from it must not lock out the good ones.
	for i := range 30 {
		tok := "tok-bad-" + string(rune('a'+i%26)) + string(rune('a'+i/26))
		if rec := e.do(viaBearer(tok, "/api/v1/session")); rec.Code != 401 {
			t.Fatalf("bad token %d: %d", i, rec.Code)
		}
	}
	for _, tok := range []string{"tok-alice", "tok-admin"} {
		if rec := e.do(viaBearer(tok, "/api/v1/session")); rec.Code != 200 {
			t.Fatalf("%s after a flood of bad tokens: %d %s", tok, rec.Code, rec.Body)
		}
	}
}

func TestOneRejectedTokenTriedOverAndOverStopsReachingTheCluster(t *testing.T) {
	e := newICEnv(t, false)
	var last int
	for range 40 {
		last = e.do(viaBearer("tok-nobody", "/api/v1/session")).Code
	}
	if last != 429 {
		t.Fatalf("the 40th try with a rejected token: %d, want 429", last)
	}
	if n := e.callsWith("tok-nobody"); n > 10 {
		t.Fatalf("the cluster was asked %d times about one rejected token, want at most 10", n)
	}
	e.clock.Advance(61 * time.Second)
	if rec := e.do(viaBearer("tok-nobody", "/api/v1/session")); rec.Code != 401 {
		t.Fatalf("after a minute: %d, want 401 again", rec.Code)
	}
}

func TestWhoTheUserIsComesOnlyFromTheTokenNotFromTheProxysUserHeader(t *testing.T) {
	e := newICEnv(t, false)
	// oauth-proxy shortens a name at "@" (IBM Cloud IAM users are IAM#user@domain),
	// so its header cannot be compared with the cluster's name for the user.
	for _, shown := range []string{"kube", "someone-else", "kube:admin"} {
		r := viaSidecar("tok-admin", "/api/v1/session")
		r.header["X-Forwarded-User"] = shown
		rec := e.do(r)
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"kube:admin"`) {
			t.Fatalf("X-Forwarded-User %q: %d %s", shown, rec.Code, rec.Body)
		}
	}
}

func TestInAPodAnUnsignedRequestIsToldSignInThroughTheClusterFailedNeverToUseTheLocalForm(t *testing.T) {
	e := newICEnv(t, false)
	for name, r := range map[string]icReq{
		"no token":       {remote: sidecar, path: "/api/v1/session"},
		"rejected token": viaSidecar("tok-nobody", "/api/v1/session"),
		"bad bearer":     viaBearer("tok-nobody", "/api/v1/tables/vms"),
	} {
		rec := e.do(r)
		var body map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || rec.Code != 401 {
			t.Fatalf("%s: %d %s", name, rec.Code, rec.Body)
		}
		if body["signIn"] != "cluster" {
			t.Errorf("%s: the 401 does not say sign-in is the cluster's job: %v", name, body)
		}
		if msg, _ := body["error"].(string); !strings.Contains(msg, "Reload") {
			t.Errorf("%s: the message does not tell the person to reload: %q", name, msg)
		}
	}
	rec := e.do(viaSidecar("tok-alice", "/api/v1/session"))
	if !strings.Contains(rec.Body.String(), `"clusterSignIn":true`) {
		t.Errorf("the session answer does not say sign-in is the cluster's: %s", rec.Body)
	}
}

func TestTheForwardedTokenIsNeverUsedOnTheProxysOpenPaths(t *testing.T) {
	e := newICEnv(t, false)
	for _, p := range []string{"/healthz", "/readyz"} {
		if rec := e.do(viaSidecar("tok-admin", p)); rec.Code != 200 {
			t.Errorf("%s: %d", p, rec.Code)
		}
	}
	if n := e.callsWith("tok-admin"); n != 0 {
		t.Fatalf("a token sent to an open path was used %d times", n)
	}
}
