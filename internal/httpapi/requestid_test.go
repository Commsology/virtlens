package httpapi_test

import (
	"bytes"
	"crypto/tls"
	"encoding/json"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	docs "github.com/neil1taylor/virtlens/docs/manual"
	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/httpapi"
	"github.com/neil1taylor/virtlens/internal/session"
	"k8s.io/client-go/rest"
)

var requestIDField = regexp.MustCompile(`,"requestId":"[0-9a-f]{32}"`)

// withoutRequestID is an error answer without its request id, which differs on every request by design. The
// security tests that compare two answers byte for byte compare everything else.
func withoutRequestID(body []byte) string { return requestIDField.ReplaceAllString(string(body), "") }

type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

func loggedDemoHandler(log *slog.Logger) http.Handler {
	return httpapi.New(httpapi.Config{
		Static:  fstest.MapFS{"index.html": {Data: []byte("<!doctype html><title>VirtLens</title>")}},
		Cluster: demo.Cluster(), Snapshot: demo.Snapshot(), Logger: log,
	})
}

func TestHSTSIsSentOnlyWhenTheRequestArrivedOverHTTPS(t *testing.T) {
	h := loggedDemoHandler(nil)
	plain := httptest.NewServer(h)
	defer plain.Close()
	secure := httptest.NewUnstartedServer(h)
	secure.StartTLS()
	defer secure.Close()

	get := func(c *http.Client, url string, hdr map[string]string) string {
		req, _ := http.NewRequest("GET", url+"/healthz", nil)
		for k, v := range hdr {
			req.Header.Set(k, v)
		}
		res, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		return res.Header.Get("Strict-Transport-Security")
	}
	if got := get(plain.Client(), plain.URL, nil); got != "" {
		t.Errorf("plain HTTP sent HSTS %q", got)
	}
	if got := get(plain.Client(), plain.URL, map[string]string{"X-Forwarded-Proto": "http"}); got != "" {
		t.Errorf("a proxy saying http got HSTS %q", got)
	}
	want := "max-age=31536000"
	if got := get(plain.Client(), plain.URL, map[string]string{"X-Forwarded-Proto": "https"}); got != want {
		t.Errorf("proxy header: got %q, want %q", got, want)
	}
	c := secure.Client()
	c.Transport.(*http.Transport).TLSClientConfig = &tls.Config{InsecureSkipVerify: true}
	if got := get(c, secure.URL, nil); got != want {
		t.Errorf("direct TLS: got %q, want %q", got, want)
	}
}

func TestNoDocumentNamesAMetricsRouteTheServerDoesNotServe(t *testing.T) {
	_, routes := httpapi.NewWithRoutes(httpapi.Config{Static: fstest.MapFS{}, Cluster: demo.Cluster(), Snapshot: demo.Snapshot()})
	for _, r := range routes {
		if strings.HasSuffix(r, " /metrics") || r == "/metrics" {
			t.Skip("the server serves /metrics; the documents may name it")
		}
	}
	bare := regexp.MustCompile("(^|[^A-Za-z0-9_}/.-])/metrics\\b")
	check := func(name string, b []byte) {
		for i, line := range strings.Split(string(b), "\n") {
			if bare.MatchString(line) {
				t.Errorf("%s:%d names /metrics, which is not served: %s", name, i+1, strings.TrimSpace(line))
			}
		}
	}
	for _, p := range []string{"../../docs/architecture.md", "../../docs/spec.md", "../../deploy/helm/virtlens/README.md", "../../deploy/helm/virtlens/values.yaml"} {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		check(p, b)
	}
	_ = fs.WalkDir(docs.Files(), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".md") {
			return err
		}
		b, _ := fs.ReadFile(docs.Files(), p)
		check("manual/"+p, b)
		return nil
	})
}

func TestEveryRequestGetsAFreshIdThatTheErrorAnswerRepeats(t *testing.T) {
	srv := httptest.NewServer(loggedDemoHandler(nil))
	defer srv.Close()
	do := func(path, inbound string) (*http.Response, []byte) {
		req, _ := http.NewRequest("GET", srv.URL+path, nil)
		if inbound != "" {
			req.Header.Set("X-Request-Id", inbound)
		}
		res, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = res.Body.Close() }()
		var buf bytes.Buffer
		_, _ = buf.ReadFrom(res.Body)
		return res, buf.Bytes()
	}
	res1, body := do("/api/v1/tables/nosuchtable", "attacker-chosen")
	if res1.StatusCode != http.StatusNotFound {
		t.Fatalf("status %d: %s", res1.StatusCode, body)
	}
	id := res1.Header.Get("X-Request-Id")
	if !regexp.MustCompile(`^[0-9a-f]{32}$`).MatchString(id) {
		t.Fatalf("request id %q is not 32 hex characters (an id the caller sent must not be reused)", id)
	}
	var e map[string]string
	if err := json.Unmarshal(body, &e); err != nil {
		t.Fatal(err)
	}
	if e["requestId"] != id || e["error"] == "" {
		t.Errorf("error answer %v does not carry request id %s", e, id)
	}
	res2, _ := do("/healthz", "")
	if id2 := res2.Header.Get("X-Request-Id"); id2 == "" || id2 == id {
		t.Errorf("second request id %q is empty or repeats the first", id2)
	}
}

func TestOneLogLinePerRequestHoldsNoTokenCookieOrQueryString(t *testing.T) {
	var buf lockedBuffer
	srv := httptest.NewServer(loggedDemoHandler(slog.New(slog.NewJSONHandler(&buf, nil))))
	defer srv.Close()
	req, _ := http.NewRequest("GET", srv.URL+"/api/v1/tables/nosuchtable?q=secret-query", nil)
	req.Header.Set("Authorization", "Bearer secret-token")
	req.AddCookie(&http.Cookie{Name: "virtlens_session", Value: "secret-cookie"})
	res, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 1 {
		t.Fatalf("want one log line, got %d: %q", len(lines), lines)
	}
	for _, s := range []string{"secret-token", "secret-cookie", "secret-query", "Bearer"} {
		if strings.Contains(lines[0], s) {
			t.Errorf("log line holds %q: %s", s, lines[0])
		}
	}
	var rec map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &rec); err != nil {
		t.Fatal(err)
	}
	if rec["requestId"] != res.Header.Get("X-Request-Id") || rec["method"] != "GET" || rec["path"] != "/api/v1/tables/nosuchtable" || rec["status"] != float64(404) {
		t.Errorf("log record %v does not match the request and its answer", rec)
	}
	if _, ok := rec["durationMs"]; !ok {
		t.Errorf("log record %v has no duration", rec)
	}
}

func TestProbesAreLoggedBelowInfoSoTheyDoNotFloodTheLog(t *testing.T) {
	var buf lockedBuffer
	srv := httptest.NewServer(loggedDemoHandler(slog.New(slog.NewJSONHandler(&buf, nil))))
	defer srv.Close()
	for _, p := range []string{"/healthz", "/readyz"} {
		res, err := srv.Client().Get(srv.URL + p)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
	}
	if buf.String() != "" {
		t.Errorf("probes logged at info: %s", buf.String())
	}
}

func TestTheRequestLineNamesTheSignedInUserAndNeverTheirToken(t *testing.T) {
	var buf lockedBuffer
	log := slog.New(slog.NewJSONHandler(&buf, nil))
	cfg := session.NewStore(time.Now)
	sess := session.Permanent(session.User{Name: "kube:admin"}, "lab-cluster", &rest.Config{BearerToken: "secret-token"})
	srv := httptest.NewServer(httpapi.New(httpapi.Config{
		Static: fstest.MapFS{"index.html": {Data: []byte("x")}}, Cluster: demo.Cluster(), Snapshot: demo.Snapshot(), Logger: log,
		Auth: &httpapi.Auth{Sessions: cfg, Single: sess, Logger: log},
	}))
	defer srv.Close()
	for _, p := range []string{"/api/v1/session", "/healthz"} {
		res, err := srv.Client().Get(srv.URL + p)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
	}
	var signedIn, probe map[string]any
	for _, line := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		var rec map[string]any
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			t.Fatal(err)
		}
		switch rec["path"] {
		case "/api/v1/session":
			signedIn = rec
		case "/healthz":
			probe = rec
		}
	}
	if signedIn["user"] != "kube:admin" {
		t.Errorf("the line for a signed-in request has user %v, want kube:admin: %v", signedIn["user"], signedIn)
	}
	if _, ok := probe["user"]; ok {
		t.Errorf("a request with no session has a user field: %v", probe)
	}
	if strings.Contains(buf.String(), "secret-token") {
		t.Error("the log holds the token")
	}
}
