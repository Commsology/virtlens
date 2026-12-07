package httpapi_test

import (
	"encoding/json"
	"encoding/pem"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/neil1taylor/virtlens/internal/access"
	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/httpapi"
	"github.com/neil1taylor/virtlens/internal/session"
)

func allowList(t *testing.T, list string) *access.AllowedHosts {
	t.Helper()
	l, err := access.ParseAllowedHosts(list)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func (f *fakeCluster) calls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.seen)
}

func TestAnAddressNotOnTheAllowListIsRefusedWithoutAConnection(t *testing.T) {
	e := newAuthEnvWith(t, func(a *httpapi.Auth) { a.AllowedAPIHosts = allowList(t, "api.east.example.com:6443") })
	r := e.tokenLogin(t, "tok-alice")
	msg, _ := r.json(t)["error"].(string)
	if r.StatusCode != 400 || !strings.Contains(msg, "--allowed-api-hosts") || !strings.Contains(msg, "not one this VirtLens signs in to") {
		t.Fatalf("%d %s", r.StatusCode, r.Body)
	}
	if e.api.calls() != 0 || e.store.Len() != 0 {
		t.Errorf("a refused address was contacted (%d calls) or got a session", e.api.calls())
	}
}

func TestAPastedKubeconfigIsHeldToTheAllowListToo(t *testing.T) {
	e := newAuthEnvWith(t, func(a *httpapi.Auth) { a.AllowedAPIHosts = allowList(t, "api.east.example.com:6443") })
	r := e.postLogin(t, map[string]string{"kubeconfig": e.api.kubeconfig(""), "context": "good"})
	if r.StatusCode != 400 || !strings.Contains(string(r.Body), "--allowed-api-hosts") {
		t.Fatalf("%d %s", r.StatusCode, r.Body)
	}
	if e.api.calls() != 0 {
		t.Errorf("the kubeconfig's address was contacted: %d calls", e.api.calls())
	}
}

func TestAnAddressOnTheAllowListSignsIn(t *testing.T) {
	e := newAuthEnv(t)
	e.auth.AllowedAPIHosts = allowList(t, "other.example.com:1,"+strings.TrimPrefix(e.api.URL, "https://"))
	if r := e.tokenLogin(t, "tok-alice"); r.StatusCode != 200 {
		t.Fatalf("%d %s", r.StatusCode, r.Body)
	}
}

// ---- a sign-in to a server that is not Kubernetes ----

// answering starts a TLS server that answers every request with handler, and returns the sign-in body for it.
func answering(t *testing.T, handler http.HandlerFunc) map[string]string {
	t.Helper()
	s := httptest.NewTLSServer(handler)
	t.Cleanup(s.Close)
	ca := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: s.Certificate().Raw}))
	return map[string]string{"apiUrl": s.URL, "token": "tok-secret-value", "caCertificate": ca}
}

func status(code int, reason string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(map[string]any{"kind": "Status", "apiVersion": "v1", "status": "Failure", "reason": reason, "code": code, "message": reason})
	}
}

func plain(code int, ctype, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", ctype)
		w.WriteHeader(code)
		_, _ = fmt.Fprint(w, body)
	}
}

func TestEveryReplyThatDoesNotComeFromKubernetesGivesOneMessage(t *testing.T) {
	closed := httptest.NewTLSServer(http.NotFoundHandler())
	closedBody := map[string]string{"apiUrl": closed.URL, "token": "tok-secret-value"}
	closed.Close()
	untrusted := answering(t, status(401, "Unauthorized"))
	untrusted["caCertificate"] = ""
	cases := map[string]map[string]string{
		"connection refused":            closedBody,
		"certificate not trusted":       untrusted,
		"404 page":                      answering(t, plain(404, "text/html", "<html>nginx 404</html>")),
		"405 page":                      answering(t, plain(405, "text/plain", "method not allowed")),
		"401 from a web server":         answering(t, plain(401, "text/html", "<html>login required</html>")),
		"403 from a web server":         answering(t, plain(403, "text/plain", "forbidden")),
		"401 json that is not a Status": answering(t, plain(401, "application/json", `{"error":"bad key"}`)),
		"200 with other JSON":           answering(t, plain(200, "application/json", `{"hello":"world"}`)),
		"200 with nothing":              answering(t, plain(200, "application/json", `{}`)),
		"200 SelfSubjectReview of nobody": answering(t, plain(200, "application/json",
			`{"kind":"SelfSubjectReview","apiVersion":"authentication.k8s.io/v1","status":{"userInfo":{}}}`)),
		"500 with a text body": answering(t, plain(500, "text/plain", "boom")),
	}
	e := newAuthEnvWith(t, func(a *httpapi.Auth) {
		a.LoginsPerMinute = 100
		a.TotalLoginsPerMinute = 100
		a.LoginFloor = time.Millisecond
	})
	var first string
	for name, body := range cases {
		r := e.postLogin(t, body)
		if first == "" {
			first = withoutRequestID(r.Body)
		}
		msg, _ := r.json(t)["error"].(string)
		if r.StatusCode != 400 || msg != access.Unreachable || withoutRequestID(r.Body) != first {
			t.Errorf("%s: %d %s (want %q)", name, r.StatusCode, r.Body, access.Unreachable)
		}
		if r.cookie("virtlens_session") != nil {
			t.Errorf("%s: a session was made", name)
		}
	}
	if e.store.Len() != 0 {
		t.Error("a session exists")
	}
	if logs := e.logs.String(); strings.Contains(logs, "tok-secret-value") || !strings.Contains(logs, "sign-in refused") {
		t.Errorf("the log must hold the reason and never the token:\n%s", logs)
	}
}

func TestAnAddressThatAnswersLikeKubernetesKeepsTheSpecificMessages(t *testing.T) {
	for name, c := range map[string]struct {
		handler http.HandlerFunc
		want    string
	}{
		"bad token":              {status(401, "Unauthorized"), "rejected this token"},
		"may not ask who":        {status(403, "Forbidden"), "SelfSubjectReview"},
		"too old for the review": {status(404, "NotFound"), "Kubernetes 1.28"},
	} {
		e := newAuthEnvWith(t, func(a *httpapi.Auth) { a.LoginFloor = time.Millisecond })
		r := e.postLogin(t, answering(t, c.handler))
		msg, _ := r.json(t)["error"].(string)
		if r.StatusCode != 400 || !strings.Contains(msg, c.want) || msg == access.Unreachable {
			t.Errorf("%s: %d %s", name, r.StatusCode, r.Body)
		}
	}
}

func TestAFailedSignInToAnUnreachableAddressTakesAtLeastTheFloor(t *testing.T) {
	closed := httptest.NewTLSServer(http.NotFoundHandler())
	body := map[string]string{"apiUrl": closed.URL, "token": "tok-x"}
	closed.Close()
	e := newAuthEnvWith(t, func(a *httpapi.Auth) { a.LoginFloor = 400 * time.Millisecond })
	start := time.Now()
	r := e.postLogin(t, body)
	if took := time.Since(start); r.StatusCode != 400 || took < 400*time.Millisecond {
		t.Errorf("%d after %v: a refused connection must not answer faster than the floor", r.StatusCode, took)
	}
}

func TestASignInToAServerThatNeverAnswersIsGivenUpOnAtTheLimit(t *testing.T) {
	hang := make(chan struct{})
	body := answering(t, func(http.ResponseWriter, *http.Request) { <-hang })
	t.Cleanup(func() { close(hang) }) // runs before the server's own Close, which waits for the handler
	e := newAuthEnvWith(t, func(a *httpapi.Auth) { a.LoginTimeout = 300 * time.Millisecond; a.LoginFloor = time.Millisecond })
	start := time.Now()
	r := e.postLogin(t, body)
	msg, _ := r.json(t)["error"].(string)
	if took := time.Since(start); msg != access.Unreachable || took > 3*time.Second {
		t.Errorf("%d %q after %v", r.StatusCode, msg, took)
	}
}

// ---- the limit on all sign-ins together ----

func TestSignInsFromManyAddressesAreLimitedTogether(t *testing.T) {
	clock := &testClock{now: time.Date(2026, 11, 21, 9, 0, 0, 0, time.UTC)}
	auth := &httpapi.Auth{Sessions: session.NewStore(clock.Now), Now: clock.Now, LoginsPerMinute: 100, TotalLoginsPerMinute: 5,
		Logger: slog.New(slog.NewTextHandler(&strings.Builder{}, nil))}
	h := httpapi.New(httpapi.Config{Static: fstest.MapFS{"index.html": {Data: []byte("x")}}, Cluster: demo.Cluster(), Auth: auth})
	attempt := func(addr string) *httptest.ResponseRecorder {
		get := httptest.NewRequest("GET", "/api/v1/login", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, get)
		var form map[string]string
		_ = json.Unmarshal(rec.Body.Bytes(), &form)
		post := httptest.NewRequest("POST", "/api/v1/login", strings.NewReader(`{"apiUrl":"http://not-https","token":"t"}`))
		post.RemoteAddr = addr
		post.Header.Set("X-CSRF-Token", form["csrfToken"])
		post.AddCookie(&http.Cookie{Name: "virtlens_login", Value: form["csrfToken"]})
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, post)
		return rec
	}
	for i := range 5 {
		if rec := attempt(fmt.Sprintf("10.0.0.%d:5000", i)); rec.Code != 400 {
			t.Fatalf("attempt %d from its own address: %d %s", i, rec.Code, rec.Body)
		}
	}
	rec := attempt("10.0.0.99:5000")
	if rec.Code != 429 || rec.Header().Get("Retry-After") == "" || !strings.Contains(rec.Body.String(), "Too many sign-in attempts") {
		t.Fatalf("a sixth attempt from a sixth address: %d %s", rec.Code, rec.Body)
	}
	clock.Advance(61 * time.Second)
	if rec := attempt("10.0.0.99:5000"); rec.Code != 400 {
		t.Fatalf("after a minute: %d %s", rec.Code, rec.Body)
	}
}
