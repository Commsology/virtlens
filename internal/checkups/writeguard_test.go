package checkups_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"k8s.io/client-go/rest"

	"github.com/neil1taylor/virtlens/internal/checkups"
)

// The session's client refuses every write (access.readOnly). The checkup runner takes the one deliberate way round
// that, and then allows through only the five requests a run needs: the guard below is a second wall.
func TestTheWriteGuardAllowsReadsAndOnlyTheConfigMapAndJobWritesOfTheNamedNamespace(t *testing.T) {
	var reached []string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reached = append(reached, r.Method+" "+r.URL.Path)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("{}"))
	}))
	defer srv.Close()
	base := &rest.Config{Host: srv.URL, BearerToken: "t", TLSClientConfig: rest.TLSClientConfig{Insecure: true}}
	base.Wrap(func(rt http.RoundTripper) http.RoundTripper { return refuseAll{} }) // what the session's own read-only wrapper does
	cfg := checkups.WriteConfig(base, "team-a")
	client := &http.Client{Transport: mustTransport(t, cfg)}
	do := func(method, path string) error {
		req, _ := http.NewRequest(method, srv.URL+path, strings.NewReader("{}"))
		res, err := client.Do(req)
		if err == nil {
			_ = res.Body.Close()
		}
		return err
	}
	allowed := [][2]string{
		{"GET", "/api/v1/namespaces/team-b/configmaps"}, {"GET", "/apis/rbac.authorization.k8s.io/v1/namespaces/team-a/roles/x"}, {"HEAD", "/api/v1/namespaces/team-a"},
		{"POST", "/api/v1/namespaces/team-a/configmaps"}, {"POST", "/apis/batch/v1/namespaces/team-a/jobs"},
		{"DELETE", "/api/v1/namespaces/team-a/configmaps/virtlens-latency-0a1b2c3d4e"}, {"DELETE", "/apis/batch/v1/namespaces/team-a/jobs/virtlens-storage-abcdef0123"},
	}
	for _, a := range allowed {
		if err := do(a[0], a[1]); err != nil {
			t.Errorf("%v refused: %v", a, err)
		}
	}
	reached = nil
	for _, a := range [][2]string{
		{"POST", "/api/v1/namespaces/team-b/configmaps"}, {"POST", "/apis/batch/v1/namespaces/team-b/jobs"}, {"POST", "/api/v1/namespaces/team-a/secrets"},
		{"POST", "/api/v1/namespaces/team-a/serviceaccounts"}, {"POST", "/apis/rbac.authorization.k8s.io/v1/namespaces/team-a/roles"},
		{"POST", "/apis/rbac.authorization.k8s.io/v1/namespaces/team-a/rolebindings"}, {"POST", "/apis/rbac.authorization.k8s.io/v1/clusterrolebindings"},
		{"POST", "/apis/kubevirt.io/v1/namespaces/team-a/virtualmachines"}, {"POST", "/api/v1/namespaces/team-a/pods"}, {"POST", "/api/v1/namespaces"},
		{"POST", "/api/v1/namespaces/team-a/configmaps/x"}, {"POST", "/api/v1/namespaces/team-a/configmaps/../secrets"},
		{"PUT", "/api/v1/namespaces/team-a/configmaps/virtlens-latency-0a1b2c3d4e"}, {"PATCH", "/api/v1/namespaces/team-a/configmaps/virtlens-latency-0a1b2c3d4e"},
		{"PATCH", "/apis/batch/v1/namespaces/team-a/jobs/virtlens-latency-0a1b2c3d4e"},
		{"DELETE", "/api/v1/namespaces/team-a/configmaps/kubevirt-vm-latency-checkup-config"}, {"DELETE", "/apis/batch/v1/namespaces/team-a/jobs/other"},
		{"DELETE", "/api/v1/namespaces/team-b/configmaps/virtlens-latency-0a1b2c3d4e"}, {"DELETE", "/api/v1/namespaces/team-a/configmaps"},
		{"DELETE", "/api/v1/namespaces/team-a"}, {"DELETE", "/api/v1/namespaces/team-a/configmaps/virtlens-latency-0a1b2c3d4e/extra"},
		{"DELETE", "/api/v1/namespaces/team-a/configmaps/virtlens-latency-0A1B2C3D4E"}, {"DELETE", "/api/v1/namespaces/team-a/configmaps/virtlens-latency-0a1b2c3d4e%2F..%2Fx"},
		{"DELETE", "/api/v1/namespaces/team-a/pods/virtlens-latency-0a1b2c3d4e"},
		{"POST", "/apis/authorization.k8s.io/v1/selfsubjectaccessreviews"},
	} {
		if err := do(a[0], a[1]); err == nil {
			t.Errorf("%v reached the cluster", a)
		}
	}
	if len(reached) != 0 {
		t.Errorf("the cluster received %v", reached)
	}
}

type refuseAll struct{}

func (refuseAll) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		return http.DefaultTransport.RoundTrip(r)
	}
	return nil, http.ErrNotSupported
}

func mustTransport(t *testing.T, cfg *rest.Config) http.RoundTripper {
	t.Helper()
	rt, err := rest.TransportFor(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return rt
}

// Nothing but this package may take the read-only wrapper off a client or make a client of its own. A second place
// would be a second way to write. Any assignment to WrapTransport, and any rest.Config literal, outside the access
// package (which makes every session's client, wrapped read-only) and this one is found. Two files in httpapi build a
// literal and hand it straight to access (UserConfig, which wraps it, and BindToCluster for a cluster's key, an empty
// literal never used for a request); they are named here, so a third is not missed.
func TestOnlyTheCheckupWriterTakesTheReadOnlyWrapperOffOrMakesAClientOfItsOwn(t *testing.T) {
	assign := regexp.MustCompile(`WrapTransport\s*(=[^=]|:)|\bTransport\s*:\s*http\.`)
	literal := regexp.MustCompile(`rest\.Config\{`)
	var assigned, literals []string
	for _, root := range []string{"../../cmd", "../../internal"} {
		_ = filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
			if err != nil || info.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			src, _ := os.ReadFile(path)
			slash := filepath.ToSlash(path)
			if assign.Match(src) {
				assigned = append(assigned, slash)
			}
			if literal.Match(src) {
				literals = append(literals, slash)
			}
			return nil
		})
	}
	if len(assigned) != 1 || !strings.HasSuffix(assigned[0], "internal/checkups/writer.go") {
		t.Errorf("the read-only wrapper is replaced in %v, and must be only in internal/checkups/writer.go", assigned)
	}
	for _, f := range literals {
		if !strings.Contains(f, "internal/access/") && !strings.Contains(f, "internal/checkups/") && !strings.HasSuffix(f, "internal/httpapi/incluster.go") && !strings.HasSuffix(f, "internal/httpapi/multicluster.go") {
			t.Errorf("%s builds a rest.Config of its own, outside the packages that wrap it read-only", f)
		}
	}
}
