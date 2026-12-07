package metrics_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/neil1taylor/virtlens/internal/metrics"
)

// A Prometheus that answers with a redirect must not be followed: the token would go to the address the answer names.
func TestARedirectIsNeverFollowedSoTheTokenGoesOnlyToTheConfiguredAddress(t *testing.T) {
	var mu sync.Mutex
	var seen []string
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen = append(seen, r.Header.Get("Authorization"))
		mu.Unlock()
	}))
	defer other.Close()
	redirecting := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+r.URL.Path, http.StatusTemporaryRedirect)
	}))
	defer redirecting.Close()
	s := newFetcher(redirecting.URL, "").Fetch(context.Background(), metrics.Request{Token: "SECRET-A", ClusterMetrics: true})
	mu.Lock()
	defer mu.Unlock()
	if len(seen) != 0 {
		t.Fatalf("the redirect was followed and the other host received %v", seen)
	}
	if s.State != metrics.Unreachable {
		t.Errorf("state %q: a redirect is not an answer", s.State)
	}
}
