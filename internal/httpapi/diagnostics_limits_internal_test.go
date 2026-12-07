package httpapi

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/diagnostics"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

func bundleSnapshot() *snapshot.Snapshot {
	return &snapshot.Snapshot{
		Scope: snapshot.Scope{FullRead: true}, TakenAt: time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC),
		Objects: map[string][]snapshot.Object{
			snapshot.ResVMs: {{"metadata": map[string]any{"name": "web", "namespace": "team-a"}}},
			snapshot.ResPods: {{"metadata": map[string]any{"name": "virt-launcher-web-abcde", "namespace": "team-a"},
				"spec": map[string]any{"nodeName": "node-1"}}},
		},
	}
}

func bundleHandler(logs logsFor, timeout time.Duration) http.Handler {
	src := func(*http.Request) (*snapshot.Snapshot, error) { return bundleSnapshot(), nil }
	failed := func(w http.ResponseWriter, _ *http.Request, _ error) { writeError(w, 500, "failed") }
	mux := http.NewServeMux()
	mux.Handle("GET /vms/{ns}/{name}", diagnosticsBundle(diagnostics.VM, src, failed, callerOf("c"), "v", logs, newDiagLimits(timeout)))
	return mux
}

func get(t *testing.T, url string, results chan<- *http.Response) {
	t.Helper()
	res, err := http.Get(url)
	if err != nil {
		t.Error(err)
		results <- nil
		return
	}
	results <- res
}

func TestAThirdBundleAtOnceIsAskedToWaitAndASlotIsFreedWhenOneEnds(t *testing.T) {
	block, entered := make(chan struct{}), make(chan struct{}, 4)
	var once sync.Once
	release := func() { once.Do(func() { close(block) }) }
	logs := func(*http.Request) (diagnostics.LogSource, func(), bool) {
		return func(context.Context, string, string, string, int) (io.ReadCloser, error) {
			entered <- struct{}{}
			<-block
			return nil, errors.New("stopped")
		}, func() {}, true
	}
	srv := httptest.NewServer(bundleHandler(logs, time.Minute))
	t.Cleanup(srv.Close)
	t.Cleanup(release) // runs before srv.Close, so a blocked build cannot hold it
	url := srv.URL + "/vms/team-a/web"
	results := make(chan *http.Response, 2)
	for range 2 {
		go get(t, url, results)
	}
	for range 2 {
		select {
		case <-entered:
		case <-time.After(5 * time.Second):
			t.Fatal("two bundles were not both being built")
		}
	}
	res, err := (&http.Client{Timeout: 3 * time.Second}).Get(url)
	if err != nil {
		t.Fatalf("a third bundle was not answered at once: %v", err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusTooManyRequests || res.Header.Get("Retry-After") != "5" {
		t.Errorf("a third bundle at once: %d, Retry-After %q", res.StatusCode, res.Header.Get("Retry-After"))
	}
	release()
	for range 2 {
		if r := <-results; r != nil {
			_, _ = io.Copy(io.Discard, r.Body)
			_ = r.Body.Close()
		}
	}
	res, err = http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != 200 {
		t.Errorf("after the others ended: %d", res.StatusCode)
	}
}

// deadlineRecorder is a response writer that, like a connection, takes a write deadline.
type deadlineRecorder struct {
	*httptest.ResponseRecorder
	mu       sync.Mutex
	deadline time.Time
}

func (d *deadlineRecorder) SetWriteDeadline(t time.Time) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.deadline = t
	return nil
}

func TestTheWriteDeadlineIsSetSoASlowClientCannotHoldABundleForEver(t *testing.T) {
	for _, accept := range []string{"", "gzip"} { // the gzip middleware wraps the writer and must let the call through
		rec := &deadlineRecorder{ResponseRecorder: httptest.NewRecorder()}
		req := httptest.NewRequest("GET", "/vms/team-a/web", nil)
		if accept != "" {
			req.Header.Set("Accept-Encoding", accept)
		}
		before := time.Now()
		gzipped(bundleHandler(nil, 90*time.Second)).ServeHTTP(rec, req)
		if rec.Code != 200 {
			t.Fatalf("%d %s", rec.Code, rec.Body.String())
		}
		rec.mu.Lock()
		got := rec.deadline
		rec.mu.Unlock()
		if got.Before(before.Add(85*time.Second)) || got.After(time.Now().Add(95*time.Second)) {
			t.Errorf("Accept-Encoding %q: write deadline %v, want about 90 s from now", accept, got)
		}
	}
}
