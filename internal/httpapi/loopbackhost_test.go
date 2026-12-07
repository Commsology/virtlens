package httpapi_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/httpapi"
)

// A server with no sign-in that listens on loopback (--fixture, and --demo on loopback) holds a whole bundle that
// any request reads. A web page on another site could point its own name at 127.0.0.1 and read it, so a request
// addressed to any other Host is refused.
func TestLoopbackOnlyServerWithoutSignInRefusesAnyOtherHost(t *testing.T) {
	srv := httptest.NewServer(httpapi.New(httpapi.Config{
		Static: fstest.MapFS{"index.html": {Data: []byte("x")}}, Cluster: demo.Cluster(), Snapshot: demo.Snapshot(),
		LoopbackHostOnly: true,
	}))
	t.Cleanup(srv.Close)
	for host, want := range map[string]int{
		"127.0.0.1:8080": 200, "localhost:8080": 200, "[::1]:8080": 200,
		"attacker.example:8080": 403, "10.0.0.5": 403, "myvirt.corp:8080": 403,
	} {
		for _, path := range []string{"/api/v1/tables/vms", "/api/v1/session"} {
			req, _ := http.NewRequest("GET", srv.URL+path, nil)
			req.Host = host
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			_ = res.Body.Close()
			if res.StatusCode != want {
				t.Errorf("Host %s on %s: status %d, want %d", host, path, res.StatusCode, want)
			}
		}
	}
}

// --demo on another address is a public sample cluster that must be reachable by its own name.
func TestServerWithoutSignInAnswersAnyHostWhenNotLoopbackOnly(t *testing.T) {
	srv := httptest.NewServer(httpapi.New(httpapi.Config{
		Static: fstest.MapFS{"index.html": {Data: []byte("x")}}, Cluster: demo.Cluster(), Snapshot: demo.Snapshot(),
	}))
	t.Cleanup(srv.Close)
	req, _ := http.NewRequest("GET", srv.URL+"/api/v1/session", nil)
	req.Host = "demo.example.com"
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != 200 {
		t.Errorf("status %d, want 200", res.StatusCode)
	}
}
