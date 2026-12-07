package access_test

import (
	"context"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/discovery"
	"k8s.io/client-go/dynamic"

	"github.com/neil1taylor/virtlens/internal/access"
)

// hostileAPI answers every request with a redirect to another host, which records what it is sent.
func hostileAPI(t *testing.T) (apiURL string, ca []byte, headersSeen func() []string) {
	t.Helper()
	var mu sync.Mutex
	var seen []string
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen = append(seen, r.Header.Get("Authorization"))
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(other.Close)
	api := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+r.URL.Path, http.StatusTemporaryRedirect)
	}))
	t.Cleanup(api.Close)
	ca = pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: api.Certificate().Raw})
	return api.URL, ca, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), seen...)
	}
}

func TestAClusterRedirectIsNotFollowedByAnyClientSoTheTokenStaysWithTheConfiguredAddress(t *testing.T) {
	url, ca, seen := hostileAPI(t)
	cfg, _, err := access.TokenConfig(url, "SECRET-A", ca)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	if _, err := access.Identify(ctx, cfg); err == nil || strings.Contains(err.Error(), "SECRET-A") {
		t.Errorf("identify: %v", err)
	}
	disc, err := discovery.NewDiscoveryClientForConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := disc.ServerGroups(); err == nil {
		t.Error("discovery followed a redirect")
	}
	dc, err := dynamic.NewForConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := dc.Resource(schema.GroupVersionResource{Group: "kubevirt.io", Version: "v1", Resource: "virtualmachines"}).List(ctx, metav1.ListOptions{}); err == nil {
		t.Error("a list followed a redirect")
	}
	if got := seen(); len(got) != 0 {
		t.Fatalf("the other host was sent requests with the headers %v", got)
	}
}
