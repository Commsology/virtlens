// Package metricsread reads the live metrics for one user's snapshot. It joins
// what the cluster says the user may do (which Prometheus port, which
// namespaces) to the metrics fetcher, and uses only the user's own token.
package metricsread

import (
	"context"
	"errors"
	"slices"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/rest"

	"github.com/neil1taylor/virtlens/internal/access"
	"github.com/neil1taylor/virtlens/internal/metrics"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// Reader reads a sample for a snapshot.
type Reader struct {
	f      *metrics.Fetcher
	window metrics.Window
}

// DefaultWindowDays is how far back right-sizing looks unless told otherwise.
const DefaultWindowDays = 7

// New returns a Reader that asks through f, with a usage window of seven days.
func New(f *metrics.Fetcher) *Reader {
	w, _ := metrics.NewWindow(DefaultWindowDays)
	return &Reader{f: f, window: w}
}

// SetWindowDays sets how far back Usage looks. A number outside 1 to 90 is
// ignored, so the window is always one a query can carry.
func (r *Reader) SetWindowDays(days int) {
	if w, err := metrics.NewWindow(days); err == nil {
		r.window = w
	}
}

// History reads one VM's range queries and availability with the credentials in
// cfg, on the Prometheus port those credentials may use.
func (r *Reader) History(ctx context.Context, cfg *rest.Config, snap *snapshot.Snapshot, namespace, name string, rng metrics.Range, created time.Time) *metrics.VMHistory {
	req := metrics.Request{Token: cfg.BearerToken, ClusterMetrics: r.CanReadCluster(ctx, cfg)}
	req.Namespaces = namespacesOf(snap)
	req.Discover = func(ctx context.Context) (string, error) { return routeAddress(ctx, cfg, "thanos-querier") }
	return r.f.VMHistory(ctx, req, namespace, name, rng, created)
}

var routeGVR = schema.GroupVersionResource{Group: "route.openshift.io", Version: "v1", Resource: "routes"}

// Sample reads the metrics for snap with the credentials in cfg. The user may
// read cluster-wide metrics if the cluster says so; if it cannot be asked, they
// are treated as limited, which reads less and never more.
func (r *Reader) Sample(ctx context.Context, cfg *rest.Config, snap *snapshot.Snapshot) *metrics.Sample {
	return r.f.Fetch(ctx, r.request(ctx, cfg, snap))
}

// Usage reads the usage over the window for snap with the credentials in cfg,
// on the same port, with the same token and for the same namespaces as Sample.
func (r *Reader) Usage(ctx context.Context, cfg *rest.Config, snap *snapshot.Snapshot) *metrics.Sample {
	req := r.request(ctx, cfg, snap)
	return r.f.FetchUsage(ctx, req, r.window)
}

func (r *Reader) request(ctx context.Context, cfg *rest.Config, snap *snapshot.Snapshot) metrics.Request {
	req := metrics.Request{Token: cfg.BearerToken, ClusterMetrics: r.CanReadCluster(ctx, cfg)}
	req.Namespaces = namespacesOf(snap)
	req.Discover = func(ctx context.Context) (string, error) { return routeAddress(ctx, cfg, "thanos-querier") }
	if req.ClusterMetrics {
		// Alerts are cluster-wide data, read only by a user who may read cluster-wide metrics and Alertmanager.
		req.AlertsAllowed = canReadAlertmanager(ctx, cfg)
		req.DiscoverAlerts = func(ctx context.Context) (string, error) { return routeAddress(ctx, cfg, "alertmanager-main") }
	}
	return req
}

// canReadAlertmanager says whether the user of cfg may read Alertmanager. A check that fails is a no.
func canReadAlertmanager(ctx context.Context, cfg *rest.Config) bool {
	ok, err := access.CanReadAlertmanager(ctx, cfg)
	return err == nil && ok
}

// CanReadCluster says whether the user of cfg holds the right to read
// cluster-wide metrics. A check that fails, or a user with no bearer token, is no.
func (r *Reader) CanReadCluster(ctx context.Context, cfg *rest.Config) bool {
	if cfg.BearerToken == "" {
		return false
	}
	ok, err := access.CanReadClusterMetrics(ctx, cfg)
	return err == nil && ok
}

// namespacesOf is the namespaces to ask the tenancy port about: a limited
// user's own, or for a full-read user the ones their snapshot holds machines or
// claims in.
func namespacesOf(snap *snapshot.Snapshot) []string {
	if snap == nil {
		return nil
	}
	if !snap.Scope.FullRead {
		return slices.Clone(snap.Scope.Namespaces)
	}
	seen := map[string]bool{}
	var out []string
	for _, id := range []string{snapshot.ResVMs, snapshot.ResVMIs, "persistentvolumeclaims"} {
		for _, o := range snap.Of(id) {
			if ns := o.Str("metadata", "namespace"); ns != "" && !seen[ns] {
				seen[ns] = true
				out = append(out, ns)
			}
		}
	}
	slices.Sort(out)
	return out
}

// routeAddress reads a route of openshift-monitoring (thanos-querier or
// alertmanager-main) with the user's token. A route exposes the web port only.
func routeAddress(ctx context.Context, cfg *rest.Config, route string) (string, error) {
	client, err := dynamic.NewForConfig(cfg)
	if err != nil {
		return "", err
	}
	return hostOf(ctx, client, route)
}

func hostOf(ctx context.Context, client dynamic.Interface, route string) (string, error) {
	u, err := client.Resource(routeGVR).Namespace("openshift-monitoring").Get(ctx, route, metav1.GetOptions{})
	if err != nil {
		return "", err
	}
	host, _, _ := unstructured.NestedString(u.Object, "spec", "host")
	if host == "" {
		return "", errors.New("the route names no host")
	}
	return metrics.RouteURL(host), nil
}
