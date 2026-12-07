package httpapi_test

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/httpapi"
	"github.com/neil1taylor/virtlens/internal/session"
)

// ---- a fake cluster API server: one user per token ----

type fakeCluster struct {
	*httptest.Server
	mu   sync.Mutex
	seen []string
}

func newFakeCluster(t *testing.T) *fakeCluster {
	t.Helper()
	users := map[string]map[string]any{
		"tok-admin": {"username": "kube:admin", "groups": []string{"system:cluster-admins", "system:authenticated"}},
		"tok-alice": {"username": "alice@example.com", "groups": []string{"system:authenticated"}},
	}
	f := &fakeCluster{}
	f.Server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		f.mu.Lock()
		f.seen = append(f.seen, r.Method+" "+r.URL.Path+" "+token)
		f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		user, ok := users[token]
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			_ = json.NewEncoder(w).Encode(map[string]any{"kind": "Status", "apiVersion": "v1", "status": "Failure", "reason": "Unauthorized", "code": 401})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"kind": "SelfSubjectReview", "apiVersion": "authentication.k8s.io/v1",
			"status": map[string]any{"userInfo": user},
		})
	}))
	t.Cleanup(f.Close)
	return f
}

func (f *fakeCluster) ca() string {
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: f.Certificate().Raw}))
}

func (f *fakeCluster) kubeconfig(users string) string {
	return fmt.Sprintf(`apiVersion: v1
kind: Config
current-context: good
clusters:
- name: lab-cluster
  cluster:
    server: %s
    certificate-authority-data: %s
contexts:
- name: good
  context: {cluster: lab-cluster, user: tokenuser}
- name: plugin
  context: {cluster: lab-cluster, user: execuser}
users:
- name: tokenuser
  user: {token: tok-alice}
- name: execuser
  user:
    exec: {apiVersion: client.authentication.k8s.io/v1, command: /bin/sh}
%s
`, f.URL, base64.StdEncoding.EncodeToString([]byte(f.ca())), users)
}

// ---- a VirtLens server in sign-in mode ----

type testClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *testClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}
func (c *testClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

type authEnv struct {
	srv   *httptest.Server
	store *session.Store
	clock *testClock
	logs  *bytes.Buffer
	api   *fakeCluster
	auth  *httpapi.Auth
	// every byte VirtLens sent back, for the "no token in any response" checks
	mu        sync.Mutex
	responses []string
}

func newAuthEnv(t *testing.T) *authEnv { return newAuthEnvWith(t, nil) }

// newAuthEnvWith lets a test set the limits before the server starts.
func newAuthEnvWith(t *testing.T, tune func(*httpapi.Auth)) *authEnv {
	t.Helper()
	e := &authEnv{clock: &testClock{now: time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC)}, logs: &bytes.Buffer{}, api: newFakeCluster(t)}
	e.store = session.NewStore(e.clock.Now)
	static := fstest.MapFS{"index.html": {Data: []byte("<!doctype html><title>VirtLens</title>")}}
	auth := &httpapi.Auth{Sessions: e.store, Now: e.clock.Now, Logger: slog.New(slog.NewTextHandler(e.logs, &slog.HandlerOptions{Level: slog.LevelDebug}))}
	if tune != nil {
		tune(auth)
	}
	e.auth = auth
	h := httpapi.New(httpapi.Config{Static: static, Cluster: demo.Cluster(), Auth: auth})
	e.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		e.mu.Lock()
		e.responses = append(e.responses, fmt.Sprint(rec.Header()), rec.Body.String())
		e.mu.Unlock()
		for k, v := range rec.Header() {
			w.Header()[k] = v
		}
		w.WriteHeader(rec.Code)
		_, _ = w.Write(rec.Body.Bytes())
	}))
	t.Cleanup(e.srv.Close)
	return e
}

type resp struct {
	*http.Response
	Body []byte
}

func (r resp) cookie(name string) *http.Cookie {
	for _, c := range r.Cookies() {
		if c.Name == name {
			return c
		}
	}
	return nil
}

func (r resp) json(t *testing.T) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(r.Body, &m); err != nil {
		t.Fatalf("not JSON: %.200s", r.Body)
	}
	return m
}

type reqOpt func(*http.Request)

func withCookies(cs ...*http.Cookie) reqOpt {
	return func(r *http.Request) {
		for _, c := range cs {
			r.AddCookie(&http.Cookie{Name: c.Name, Value: c.Value})
		}
	}
}
func withCSRF(token string) reqOpt {
	return func(r *http.Request) { r.Header.Set("X-CSRF-Token", token) }
}
func withHost(h string) reqOpt { return func(r *http.Request) { r.Host = h } }

func (e *authEnv) do(t *testing.T, method, path string, body any, opts ...reqOpt) resp {
	t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, e.srv.URL+path, rd)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for _, o := range opts {
		o(req)
	}
	c := &http.Client{Transport: &http.Transport{DisableCompression: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	b, _ := io.ReadAll(res.Body)
	return resp{res, b}
}

// loginForm is what the login page does first: ask for a CSRF token.
func (e *authEnv) loginForm(t *testing.T) (csrf string, cookie *http.Cookie) {
	t.Helper()
	r := e.do(t, "GET", "/api/v1/login", nil)
	if r.StatusCode != 200 {
		t.Fatalf("GET login: %d %s", r.StatusCode, r.Body)
	}
	return r.json(t)["csrfToken"].(string), r.cookie("virtlens_login")
}

func (e *authEnv) postLogin(t *testing.T, body any, opts ...reqOpt) resp {
	t.Helper()
	csrf, c := e.loginForm(t)
	return e.do(t, "POST", "/api/v1/login", body, append([]reqOpt{withCSRF(csrf), withCookies(c)}, opts...)...)
}

func (e *authEnv) tokenLogin(t *testing.T, token string) resp {
	return e.postLogin(t, map[string]string{"apiUrl": e.api.URL, "token": token, "caCertificate": e.api.ca()})
}

// signIn returns a signed-in session's cookie and CSRF token.
func (e *authEnv) signIn(t *testing.T, token string) (*http.Cookie, string) {
	t.Helper()
	r := e.tokenLogin(t, token)
	if r.StatusCode != 200 {
		t.Fatalf("login: %d %s", r.StatusCode, r.Body)
	}
	return r.cookie("virtlens_session"), r.json(t)["csrfToken"].(string)
}

// ---- tests ----

func TestLoginWithAValidTokenShowsTheUserAndCluster(t *testing.T) {
	e := newAuthEnv(t)
	r := e.tokenLogin(t, "tok-alice")
	if r.StatusCode != 200 {
		t.Fatalf("%d %s", r.StatusCode, r.Body)
	}
	cookie := r.cookie("virtlens_session")
	if cookie == nil {
		t.Fatal("no session cookie")
	}
	s := e.do(t, "GET", "/api/v1/session", nil, withCookies(cookie)).json(t)
	user := s["user"].(map[string]any)
	if user["name"] != "alice@example.com" || s["demo"] != false {
		t.Fatalf("session %v", s)
	}
	cluster := s["cluster"].(map[string]any)
	if cluster["name"] != "" {
		t.Fatalf("the cluster gave no name, but the session names it %v", cluster["name"])
	}
	if address, _ := cluster["address"].(string); !strings.HasPrefix(address, "127.0.0.1:") {
		t.Fatalf("cluster address %v", cluster["address"])
	}
}

func TestUsernamesWithAtSignsAndKubeAdminSignIn(t *testing.T) {
	e := newAuthEnv(t)
	for token, want := range map[string]string{"tok-alice": "alice@example.com", "tok-admin": "kube:admin"} {
		cookie, _ := e.signIn(t, token)
		s := e.do(t, "GET", "/api/v1/session", nil, withCookies(cookie)).json(t)
		got := s["user"].(map[string]any)
		if got["name"] != want {
			t.Errorf("token %s: user %v, want %s", token, got["name"], want)
		}
		if token == "tok-admin" && fmt.Sprint(got["groups"]) != "[system:cluster-admins system:authenticated]" {
			t.Errorf("groups %v", got["groups"])
		}
	}
	e.api.mu.Lock()
	defer e.api.mu.Unlock()
	for _, s := range e.api.seen {
		if !strings.HasSuffix(s, " tok-alice") && !strings.HasSuffix(s, " tok-admin") {
			t.Errorf("a call was made with some other credential: %s", s)
		}
	}
}

func TestAnInvalidTokenGivesAPlainErrorAndNoSession(t *testing.T) {
	e := newAuthEnv(t)
	r := e.tokenLogin(t, "tok-wrong")
	msg, _ := r.json(t)["error"].(string)
	if r.StatusCode != 400 || !strings.Contains(msg, "rejected") {
		t.Fatalf("%d %s", r.StatusCode, r.Body)
	}
	for _, bad := range []string{"goroutine", "panic", ".go:", "runtime error"} {
		if strings.Contains(string(r.Body), bad) {
			t.Errorf("response looks like a stack trace: %s", r.Body)
		}
	}
	if r.cookie("virtlens_session") != nil || e.store.Len() != 0 {
		t.Fatal("a session was created for a bad token")
	}
}

func TestLoginNeedsTheCSRFToken(t *testing.T) {
	e := newAuthEnv(t)
	body := map[string]string{"apiUrl": e.api.URL, "token": "tok-alice", "caCertificate": e.api.ca()}
	csrf, cookie := e.loginForm(t)
	cases := map[string][]reqOpt{
		"no header, no cookie": nil,
		"header only":          {withCSRF(csrf)},
		"cookie only":          {withCookies(cookie)},
		"wrong header":         {withCSRF("x" + csrf), withCookies(cookie)},
	}
	for name, opts := range cases {
		if r := e.do(t, "POST", "/api/v1/login", body, opts...); r.StatusCode != 403 {
			t.Errorf("%s: status %d", name, r.StatusCode)
		}
	}
	if e.store.Len() != 0 {
		t.Fatal("a session exists after refused logins")
	}
}

func TestTheSessionCookieIsHttpOnlySameSiteStrictAndNotTheToken(t *testing.T) {
	e := newAuthEnv(t)
	// A real host name: Secure is required.
	r := e.postLogin(t, map[string]string{"apiUrl": e.api.URL, "token": "tok-alice", "caCertificate": e.api.ca()}, withHost("virtlens.example.com"))
	c := r.cookie("virtlens_session")
	if c == nil || !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteStrictMode || c.Path != "/" {
		t.Fatalf("cookie %+v", c)
	}
	if len(c.Value) < 43 || strings.Contains(c.Value, "tok-alice") {
		t.Fatalf("cookie value %q", c.Value)
	}
}

func TestSecureIsOnlyDroppedForPlainHTTPOnLoopback(t *testing.T) {
	e := newAuthEnv(t)
	body := map[string]string{"apiUrl": e.api.URL, "token": "tok-alice", "caCertificate": e.api.ca()}
	// httptest is plain HTTP on 127.0.0.1: the documented exception.
	c := e.postLogin(t, body).cookie("virtlens_session")
	if c == nil || c.Secure || !c.HttpOnly || c.SameSite != http.SameSiteStrictMode {
		t.Fatalf("loopback cookie %+v", c)
	}
	for _, host := range []string{"virtlens.example.com", "10.0.0.5:8080", "localhost.evil.example"} {
		c := e.postLogin(t, body, withHost(host)).cookie("virtlens_session")
		if c == nil || !c.Secure {
			t.Errorf("host %s: cookie %+v is not Secure", host, c)
		}
	}
}

func TestAKubeconfigSignsInWithTheChosenContext(t *testing.T) {
	e := newAuthEnv(t)
	cfg := e.api.kubeconfig("")
	csrf, c := e.loginForm(t)
	r := e.do(t, "POST", "/api/v1/login/contexts", map[string]string{"kubeconfig": cfg}, withCSRF(csrf), withCookies(c))
	if r.StatusCode != 200 {
		t.Fatalf("%d %s", r.StatusCode, r.Body)
	}
	out := r.json(t)
	list := out["contexts"].([]any)
	if out["current"] != "good" || len(list) != 2 {
		t.Fatalf("%v", out)
	}
	plugin := list[1].(map[string]any)
	if plugin["name"] != "plugin" || !strings.Contains(plugin["refused"].(string), "exec") || list[0].(map[string]any)["refused"] != nil {
		t.Fatalf("contexts %v", list)
	}
	r = e.postLogin(t, map[string]string{"kubeconfig": cfg, "context": "good"})
	if r.StatusCode != 200 {
		t.Fatalf("%d %s", r.StatusCode, r.Body)
	}
	s := e.do(t, "GET", "/api/v1/session", nil, withCookies(r.cookie("virtlens_session"))).json(t)
	if s["user"].(map[string]any)["name"] != "alice@example.com" || s["cluster"].(map[string]any)["name"] != "lab-cluster" {
		t.Fatalf("session %v", s)
	}
}

func TestAKubeconfigWithAnExecPluginIsRefusedWithAPlainMessage(t *testing.T) {
	e := newAuthEnv(t)
	r := e.postLogin(t, map[string]string{"kubeconfig": e.api.kubeconfig(""), "context": "plugin"})
	msg, _ := r.json(t)["error"].(string)
	if r.StatusCode != 400 || !strings.Contains(msg, "exec") || !strings.Contains(msg, "runs a program") {
		t.Fatalf("%d %s", r.StatusCode, r.Body)
	}
	if e.store.Len() != 0 {
		t.Fatal("a session was created")
	}
	e.api.mu.Lock()
	defer e.api.mu.Unlock()
	if len(e.api.seen) != 0 {
		t.Fatalf("the cluster was contacted with a refused kubeconfig: %v", e.api.seen)
	}
}

func TestLoginBodiesThatAreNotUnderstoodAreRefused(t *testing.T) {
	e := newAuthEnv(t)
	csrf, c := e.loginForm(t)
	for name, body := range map[string]any{
		"empty":           map[string]string{},
		"both ways":       map[string]string{"apiUrl": e.api.URL, "token": "tok-alice", "kubeconfig": e.api.kubeconfig("")},
		"kubeconfig only": map[string]string{"kubeconfig": "hello", "context": "x"},
		"http address":    map[string]string{"apiUrl": "http://api.example.com", "token": "x"},
	} {
		r := e.do(t, "POST", "/api/v1/login", body, withCSRF(csrf), withCookies(c))
		if r.StatusCode != 400 || r.json(t)["error"] == nil {
			t.Errorf("%s: %d %s", name, r.StatusCode, r.Body)
		}
	}
	req, _ := http.NewRequest("POST", e.srv.URL+"/api/v1/login", strings.NewReader("{not json"))
	req.Header.Set("X-CSRF-Token", csrf)
	req.AddCookie(&http.Cookie{Name: c.Name, Value: c.Value})
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != 400 {
		t.Errorf("bad JSON: status %d", res.StatusCode)
	}
}

func TestLogoutNeedsTheSessionsCSRFTokenAndDropsTheToken(t *testing.T) {
	e := newAuthEnv(t)
	cookie, csrf := e.signIn(t, "tok-alice")
	sess, ok := e.store.Get(cookie.Value)
	if !ok || sess.Config.BearerToken != "tok-alice" {
		t.Fatal("setup: the session does not hold the token")
	}
	if r := e.do(t, "POST", "/api/v1/logout", nil, withCookies(cookie)); r.StatusCode != 403 {
		t.Fatalf("no csrf: %d", r.StatusCode)
	}
	if r := e.do(t, "POST", "/api/v1/logout", nil, withCookies(cookie), withCSRF("wrong")); r.StatusCode != 403 {
		t.Fatalf("wrong csrf: %d", r.StatusCode)
	}
	if _, ok := e.store.Get(cookie.Value); !ok {
		t.Fatal("a refused logout ended the session")
	}
	r := e.do(t, "POST", "/api/v1/logout", nil, withCookies(cookie), withCSRF(csrf))
	if r.StatusCode != 204 {
		t.Fatalf("logout: %d %s", r.StatusCode, r.Body)
	}
	if c := r.cookie("virtlens_session"); c == nil || c.MaxAge >= 0 {
		t.Fatalf("the cookie was not cleared: %+v", c)
	}
	if sess.Config.BearerToken != "" {
		t.Fatal("the token is still in memory after logout")
	}
	if r := e.do(t, "GET", "/api/v1/session", nil, withCookies(cookie)); r.StatusCode != 401 {
		t.Fatalf("session after logout: %d", r.StatusCode)
	}
}

func TestEverythingButTheNamedRoutesStaysGetAndHead(t *testing.T) {
	e := newAuthEnv(t)
	cookie, csrf := e.signIn(t, "tok-alice")
	for _, p := range []string{"/", "/vms", "/healthz", "/readyz", "/api/v1/session", "/api/v1/tables", "/api/v1/tables/vms", "/api/v1/tables/vms.csv", "/api/v1/nope"} {
		for _, m := range []string{"POST", "PUT", "PATCH", "DELETE"} {
			r := e.do(t, m, p, map[string]string{}, withCookies(cookie), withCSRF(csrf))
			if r.StatusCode != 405 {
				t.Errorf("%s %s: status %d, want 405", m, p, r.StatusCode)
			}
		}
	}
	for _, p := range []string{"/api/v1/login", "/api/v1/login/contexts", "/api/v1/logout"} {
		for _, m := range []string{"PUT", "PATCH", "DELETE"} {
			if r := e.do(t, m, p, map[string]string{}, withCookies(cookie), withCSRF(csrf)); r.StatusCode != 405 {
				t.Errorf("%s %s: status %d, want 405", m, p, r.StatusCode)
			}
		}
	}
}

func TestWithoutASessionEveryDataRouteIsAJSON401NotAPage(t *testing.T) {
	e := newAuthEnv(t)
	for _, p := range []string{"/api/v1/session", "/api/v1/tables", "/api/v1/tables/vms", "/api/v1/tables/vms.csv", "/api/v1/tables/vms.csv?columns=name"} {
		r := e.do(t, "GET", p, nil)
		ct := r.Header.Get("Content-Type")
		if r.StatusCode != 401 || !strings.HasPrefix(ct, "application/json") || r.json(t)["error"] == nil {
			t.Errorf("%s: %d %s %.80s", p, r.StatusCode, ct, r.Body)
		}
		if strings.Contains(strings.ToLower(string(r.Body)), "<html") || r.Header.Get("Content-Disposition") != "" {
			t.Errorf("%s: answered with a page or a download", p)
		}
	}
}

func TestAnExpiredSessionEndsEveryViewAndExportAsA401(t *testing.T) {
	e := newAuthEnv(t)
	cookie, _ := e.signIn(t, "tok-alice")
	if r := e.do(t, "GET", "/api/v1/tables", nil, withCookies(cookie)); r.StatusCode != 200 {
		t.Fatalf("while signed in: %d", r.StatusCode)
	}
	e.clock.Advance(session.IdleTimeout + time.Minute)
	for _, p := range []string{"/api/v1/session", "/api/v1/tables", "/api/v1/tables/vms", "/api/v1/tables/vms.csv"} {
		r := e.do(t, "GET", p, nil, withCookies(cookie))
		if r.StatusCode != 401 || !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
			t.Errorf("%s: %d %s", p, r.StatusCode, r.Header.Get("Content-Type"))
		}
		if strings.HasPrefix(r.Header.Get("Content-Type"), "text/csv") || r.Header.Get("Content-Disposition") != "" || strings.Contains(string(r.Body), "<") {
			t.Errorf("%s: an expired session produced something that could be saved as data: %s", p, r.Body)
		}
	}
}

func TestASessionExpiresAfterEightHoursEvenIfUsed(t *testing.T) {
	e := newAuthEnv(t)
	cookie, _ := e.signIn(t, "tok-alice")
	for range 8 {
		e.clock.Advance(59 * time.Minute)
		e.do(t, "GET", "/api/v1/tables", nil, withCookies(cookie))
	}
	e.clock.Advance(10 * time.Minute) // 8 h 02 min in, last used 10 minutes ago
	if r := e.do(t, "GET", "/api/v1/tables", nil, withCookies(cookie)); r.StatusCode != 401 {
		t.Fatalf("after 8 hours: %d", r.StatusCode)
	}
}

func TestSignedInRealClusterTablesSayTheInventoryIsNotLoadedYet(t *testing.T) {
	e := newAuthEnv(t)
	cookie, _ := e.signIn(t, "tok-alice")
	for _, p := range []string{"/api/v1/tables/vms", "/api/v1/tables/vms.csv"} {
		r := e.do(t, "GET", p, nil, withCookies(cookie))
		msg, _ := r.json(t)["error"].(string)
		if r.StatusCode != 503 || !strings.Contains(msg, "inventory is not loaded yet") {
			t.Errorf("%s: %d %s", p, r.StatusCode, r.Body)
		}
	}
	s := e.do(t, "GET", "/api/v1/session", nil, withCookies(cookie)).json(t)
	if s["inventoryLoaded"] != false {
		t.Fatalf("session %v", s)
	}
}

func TestNoTokenOrKubeconfigSecretIsInTheLogsOrAnyResponse(t *testing.T) {
	e := newAuthEnv(t)
	secrets := []string{"tok-alice", "tok-admin", "tok-wrong-secret", "tok-in-kubeconfig"}
	e.tokenLogin(t, "tok-wrong-secret")
	cookie, csrf := e.signIn(t, "tok-alice")
	e.signIn(t, "tok-admin")
	kc := e.api.kubeconfig("- name: extra\n  user: {token: tok-in-kubeconfig}")
	e.postLogin(t, map[string]string{"kubeconfig": kc, "context": "plugin"})
	e.postLogin(t, map[string]string{"kubeconfig": kc, "context": "good"})
	e.postLogin(t, map[string]string{"kubeconfig": "nonsense tok-in-kubeconfig"})
	csrfLogin, c := e.loginForm(t)
	e.do(t, "POST", "/api/v1/login/contexts", map[string]string{"kubeconfig": kc}, withCSRF(csrfLogin), withCookies(c))
	e.do(t, "GET", "/api/v1/session", nil, withCookies(cookie))
	e.do(t, "GET", "/api/v1/tables/vms.csv", nil, withCookies(cookie))
	e.do(t, "POST", "/api/v1/logout", nil, withCookies(cookie), withCSRF(csrf))
	e.clock.Advance(2 * time.Hour)
	e.do(t, "GET", "/api/v1/session", nil, withCookies(cookie))

	if e.logs.Len() == 0 {
		t.Fatal("nothing was logged, so this test proves nothing")
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, s := range secrets {
		if strings.Contains(e.logs.String(), s) {
			t.Errorf("%q is in the logs:\n%s", s, e.logs.String())
		}
		for _, r := range e.responses {
			if strings.Contains(r, s) {
				t.Errorf("%q is in a response: %.200s", s, r)
			}
		}
	}
}

func TestSignInAndSignOutAreLoggedWithoutCredentials(t *testing.T) {
	e := newAuthEnv(t)
	cookie, csrf := e.signIn(t, "tok-alice")
	e.do(t, "POST", "/api/v1/logout", nil, withCookies(cookie), withCSRF(csrf))
	logs := e.logs.String()
	if !strings.Contains(logs, "alice@example.com") || !strings.Contains(logs, "sign-in") || !strings.Contains(logs, "sign-out") {
		t.Fatalf("logs:\n%s", logs)
	}
	if strings.Contains(logs, cookie.Value) {
		t.Fatal("the session ID is in the logs")
	}
}

func TestDemoModeNeedsNoSignInAndHasNoLoginRoutes(t *testing.T) {
	h := httpapi.New(httpapi.Config{Static: fstest.MapFS{}, Cluster: demo.Cluster(), Snapshot: demo.Snapshot()})
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	for _, p := range []string{"/api/v1/session", "/api/v1/tables/vms", "/api/v1/tables/vms.csv"} {
		if res, err := http.Get(srv.URL + p); err != nil || res.StatusCode != 200 {
			t.Errorf("%s: %v %v", p, err, res)
		}
	}
	for _, p := range []string{"/api/v1/login", "/api/v1/login/contexts", "/api/v1/logout"} {
		res, err := http.Post(srv.URL+p, "application/json", strings.NewReader("{}"))
		if err != nil || res.StatusCode != 405 {
			t.Errorf("POST %s in demo mode: %v %v", p, err, res)
		}
	}
}

// ---- single-user mode ----

func newSingleUser(t *testing.T) *httptest.Server {
	t.Helper()
	store := session.NewStore(time.Now)
	sess := session.Permanent(session.User{Name: "kube:admin", Groups: []string{"system:cluster-admins"}}, "lab-cluster", nil)
	srv := httptest.NewServer(httpapi.New(httpapi.Config{
		Static: fstest.MapFS{"index.html": {Data: []byte("x")}}, Cluster: demo.Cluster(),
		Auth: &httpapi.Auth{Sessions: store, Single: sess, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))},
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestSingleUserModeHasNoLoginPage(t *testing.T) {
	srv := newSingleUser(t)
	res, err := http.Get(srv.URL + "/api/v1/session")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	var s map[string]any
	_ = json.NewDecoder(res.Body).Decode(&s)
	if res.StatusCode != 200 || s["user"].(map[string]any)["name"] != "kube:admin" || s["singleUser"] != true || s["cluster"].(map[string]any)["name"] != "lab-cluster" {
		t.Fatalf("%d %v", res.StatusCode, s)
	}
	if res, err := http.Get(srv.URL + "/api/v1/login"); err != nil || res.StatusCode != 404 {
		t.Errorf("GET login: %v %v", err, res)
	}
	for _, p := range []string{"/api/v1/login", "/api/v1/logout", "/api/v1/tables/vms"} {
		if res, err := http.Post(srv.URL+p, "application/json", strings.NewReader("{}")); err != nil || res.StatusCode != 405 {
			t.Errorf("POST %s: %v %v", p, err, res)
		}
	}
	if res, err := http.Get(srv.URL + "/api/v1/tables/vms"); err != nil || res.StatusCode != 503 {
		t.Errorf("tables: %v %v", err, res)
	}
}

func TestSingleUserModeRefusesRequestsAddressedToAnyOtherHost(t *testing.T) {
	srv := newSingleUser(t)
	for host, want := range map[string]int{"127.0.0.1:8080": 200, "localhost:8080": 200, "[::1]:8080": 200, "evil.example:8080": 403, "10.0.0.5": 403} {
		req, _ := http.NewRequest("GET", srv.URL+"/api/v1/session", nil)
		req.Host = host
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		if res.StatusCode != want {
			t.Errorf("Host %s: status %d, want %d", host, res.StatusCode, want)
		}
	}
}

// ---- limits and replacement ----

func TestSignInIsLimitedToTenAttemptsAMinuteAndSaysSo(t *testing.T) {
	e := newAuthEnv(t)
	for i := range 10 {
		if r := e.tokenLogin(t, "tok-wrong"); r.StatusCode != 400 {
			t.Fatalf("attempt %d: %d %s", i+1, r.StatusCode, r.Body)
		}
	}
	r := e.tokenLogin(t, "tok-alice") // even a good token waits
	msg, _ := r.json(t)["error"].(string)
	if r.StatusCode != 429 || !strings.Contains(msg, "Too many sign-in attempts") || r.Header.Get("Retry-After") == "" {
		t.Fatalf("%d %s retry-after=%q", r.StatusCode, r.Body, r.Header.Get("Retry-After"))
	}
	if e.store.Len() != 0 {
		t.Fatal("a session was created while limited")
	}
	e.clock.Advance(61 * time.Second)
	if r := e.tokenLogin(t, "tok-alice"); r.StatusCode != 200 {
		t.Fatalf("after a minute: %d %s", r.StatusCode, r.Body)
	}
}

func TestTheAttemptLimitIsConfigurable(t *testing.T) {
	e := newAuthEnvWith(t, func(a *httpapi.Auth) { a.LoginsPerMinute = 2 })
	e.tokenLogin(t, "tok-wrong")
	e.tokenLogin(t, "tok-wrong")
	if r := e.tokenLogin(t, "tok-wrong"); r.StatusCode != 429 {
		t.Fatalf("third attempt: %d", r.StatusCode)
	}
}

func TestLiveSessionsAreCappedAndAnEndedSessionMakesRoom(t *testing.T) {
	e := newAuthEnvWith(t, func(a *httpapi.Auth) { a.MaxSessions = 2 })
	a, csrfA := e.signIn(t, "tok-alice")
	e.signIn(t, "tok-admin")
	r := e.tokenLogin(t, "tok-alice")
	msg, _ := r.json(t)["error"].(string)
	if r.StatusCode != 429 || !strings.Contains(msg, "too many people") {
		t.Fatalf("%d %s", r.StatusCode, r.Body)
	}
	e.api.mu.Lock()
	calls := len(e.api.seen)
	e.api.mu.Unlock()
	if calls != 2 {
		t.Fatalf("the cluster was contacted for a sign-in that could not be accepted (%d calls)", calls)
	}
	e.do(t, "POST", "/api/v1/logout", nil, withCookies(a), withCSRF(csrfA))
	if r := e.tokenLogin(t, "tok-alice"); r.StatusCode != 200 {
		t.Fatalf("after a logout: %d %s", r.StatusCode, r.Body)
	}
	e.clock.Advance(session.IdleTimeout + time.Minute)
	if r := e.tokenLogin(t, "tok-alice"); r.StatusCode != 200 {
		t.Fatalf("after the others expired: %d %s", r.StatusCode, r.Body)
	}
}

func TestSigningInAgainEndsThePreviousSessionOfThatBrowser(t *testing.T) {
	e := newAuthEnv(t)
	first, _ := e.signIn(t, "tok-alice")
	old, ok := e.store.Get(first.Value)
	if !ok {
		t.Fatal("setup")
	}
	r := e.postLogin(t, map[string]string{"apiUrl": e.api.URL, "token": "tok-admin", "caCertificate": e.api.ca()}, withCookies(first))
	if r.StatusCode != 200 {
		t.Fatalf("%d %s", r.StatusCode, r.Body)
	}
	if old.Config.BearerToken != "" {
		t.Fatal("the first session still holds its token")
	}
	if _, ok := e.store.Get(first.Value); ok || e.store.Len() != 1 {
		t.Fatalf("the first session lives on (%d sessions)", e.store.Len())
	}
	if r := e.do(t, "GET", "/api/v1/session", nil, withCookies(first)); r.StatusCode != 401 {
		t.Fatalf("old cookie: %d", r.StatusCode)
	}
}

func TestSigningInAgainAtTheCapStillWorks(t *testing.T) {
	e := newAuthEnvWith(t, func(a *httpapi.Auth) { a.MaxSessions = 1 })
	first, _ := e.signIn(t, "tok-alice")
	r := e.postLogin(t, map[string]string{"apiUrl": e.api.URL, "token": "tok-admin", "caCertificate": e.api.ca()}, withCookies(first))
	if r.StatusCode != 200 || e.store.Len() != 1 {
		t.Fatalf("%d %s (%d sessions)", r.StatusCode, r.Body, e.store.Len())
	}
}
