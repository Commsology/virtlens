package checkups

import (
	"errors"
	"net/http"
	"regexp"

	"k8s.io/client-go/rest"
)

// Every session's client refuses any write (access.readOnly): that is how "VirtLens never changes a cluster" is kept
// in code. A checkup run is the one exception (spec D11), and WriteConfig is the one place the wrapper is taken off a
// client. It puts another guard in its place, which lets through reads and exactly five writes in exactly one
// namespace: create a ConfigMap, create a Job, delete a ConfigMap and delete a Job whose name is VirtLens's own scheme.
// The credentials are the caller's own and are not changed.

var (
	ownName = `virtlens-(?:latency|storage)-[0-9a-f]{10}`
	// The patterns for one namespace are built from its name, which has passed ValidateNamespace.
	errNotAllowed = errors.New("virtlens may only create and delete the ConfigMap and Job of a checkup run in the namespace it was asked to use")
)

type writeGuard struct {
	next                http.RoundTripper
	createCM, createJob *regexp.Regexp
	deleteCM, deleteJob *regexp.Regexp
}

// WriteConfig returns a copy of the caller's client configuration that may write what a run in the namespace needs.
func WriteConfig(cfg *rest.Config, namespace string) *rest.Config {
	cp := rest.CopyConfig(cfg)
	cp.WrapTransport = nil
	q := regexp.QuoteMeta(namespace)
	cp.Wrap(func(rt http.RoundTripper) http.RoundTripper {
		return writeGuard{
			next:      rt,
			createCM:  regexp.MustCompile(`^/api/v1/namespaces/` + q + `/configmaps$`),
			createJob: regexp.MustCompile(`^/apis/batch/v1/namespaces/` + q + `/jobs$`),
			deleteCM:  regexp.MustCompile(`^/api/v1/namespaces/` + q + `/configmaps/` + ownName + `$`),
			deleteJob: regexp.MustCompile(`^/apis/batch/v1/namespaces/` + q + `/jobs/` + ownName + `$`),
		}
	})
	return cp
}

// WrappedRoundTripper lets client-go cancel a request through this wrapper.
func (g writeGuard) WrappedRoundTripper() http.RoundTripper { return g.next }

func (g writeGuard) RoundTrip(r *http.Request) (*http.Response, error) {
	path := r.URL.Path
	switch {
	case r.Method == http.MethodGet || r.Method == http.MethodHead:
	case r.Method == http.MethodPost && (g.createCM.MatchString(path) || g.createJob.MatchString(path)):
	case r.Method == http.MethodDelete && (g.deleteCM.MatchString(path) || g.deleteJob.MatchString(path)):
	default:
		return nil, errNotAllowed
	}
	return g.next.RoundTrip(r)
}
