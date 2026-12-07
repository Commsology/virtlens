package fixtures

import (
	"context"
	"encoding/json"
	"strings"

	"k8s.io/client-go/discovery"
	"k8s.io/client-go/rest"

	"github.com/neil1taylor/virtlens/internal/access"
	"github.com/neil1taylor/virtlens/internal/collector"
	"github.com/neil1taylor/virtlens/internal/metrics"
	"github.com/neil1taylor/virtlens/internal/objectgraph"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// MetricsReader reads the Prometheus answers to keep in a bundle, with the
// capturing user's own credentials. Its fetcher must keep the raw answers.
type MetricsReader interface {
	Sample(ctx context.Context, cfg *rest.Config, snap *snapshot.Snapshot) *metrics.Sample
}

// CaptureInfo says what the caller knows that the cluster does not tell.
type CaptureInfo struct {
	ClusterName     string // the kubeconfig's name for the cluster
	VirtLensVersion string
	// Metrics, when set, makes the capture keep the Prometheus answers its queries
	// get (bundle entries prometheus/<query-id>.json). A Prometheus that cannot be
	// read leaves the bundle without them; it does not stop the capture.
	Metrics MetricsReader
	// ObjectGraph, when set, makes the capture keep the object graph the cluster
	// returns for each VM (bundle entries subresources/<ns>/<vm>/objectgraph). A
	// cluster whose feature gate is off is asked once; a VM it has no graph for
	// is left out. Neither stops the capture.
	ObjectGraph GraphReader
}

// GraphReader reads the object graph of one VM with the capturing user's own
// credentials. objectgraph.Reader is one.
type GraphReader interface {
	Read(ctx context.Context, cfg *rest.Config, namespace, name string) (*objectgraph.Result, error)
}

// Capture reads the cluster with cfg, the caller's own credentials, into an
// unsanitised bundle. It reads exactly what the collector reads: every kind in
// the registry, so a kind registered later is captured with no change here.
// The second result says what the sanitiser must hide that it cannot find in
// the objects. The unsanitised bundle must never be written to disk.
func Capture(ctx context.Context, c *collector.Collector, cfg *rest.Config, info CaptureInfo) (*Bundle, Identity, error) {
	fullRead, err := c.CanReadEverything(ctx, cfg)
	if err != nil {
		return nil, Identity{}, err
	}
	snap, err := c.Collect(ctx, cfg, fullRead)
	if err != nil {
		return nil, Identity{}, err
	}
	b, err := FromSnapshot(snap, Meta{ClusterName: info.ClusterName, ClusterVersion: serverVersion(ctx, c, cfg), VirtLensVersion: info.VirtLensVersion})
	if err != nil {
		return nil, Identity{}, err
	}
	if info.Metrics != nil {
		b.Prometheus = info.Metrics.Sample(ctx, cfg, snap).Raw()
	}
	if info.ObjectGraph != nil {
		b.Subresources = recordGraphs(ctx, info.ObjectGraph, cfg, snap, b.Subresources)
	}
	id := Identity{ClusterName: info.ClusterName, APIHost: cfg.Host}
	// The user's own name is hidden too. A cluster that will not say who the
	// user is does not stop the capture; the owner's grep check is the backstop.
	if u, err := access.Identify(ctx, cfg); err == nil {
		id.Users = append(id.Users, u.Name)
	}
	return b, id, nil
}

// recordGraphs adds the object graph of each VM the cluster serves one for. A
// feature gate that is off answers every VM the same, so the first such answer
// ends the reading.
func recordGraphs(ctx context.Context, r GraphReader, cfg *rest.Config, snap *snapshot.Snapshot, into map[string]json.RawMessage) map[string]json.RawMessage {
	for _, vm := range snap.VMs() {
		ns, name := vm.Str("metadata", "namespace"), vm.Str("metadata", "name")
		res, err := r.Read(ctx, cfg, ns, name)
		if err != nil || res == nil {
			continue
		}
		if res.State == objectgraph.Off {
			break
		}
		if res.State == objectgraph.OK {
			if into == nil {
				into = map[string]json.RawMessage{}
			}
			into[ns+"/"+name+"/objectgraph"] = res.Raw
		}
	}
	return into
}

// serverVersion is the Kubernetes version the API server reports, or "not known".
func serverVersion(ctx context.Context, c *collector.Collector, cfg *rest.Config) string {
	disc, err := discovery.NewDiscoveryClientForConfig(c.Configure(cfg))
	if err != nil {
		return "not known"
	}
	raw, err := disc.RESTClient().Get().AbsPath("/version").Do(ctx).Raw()
	if err != nil {
		return "not known"
	}
	var v struct {
		GitVersion string `json:"gitVersion"`
	}
	if json.Unmarshal(raw, &v) != nil || strings.TrimSpace(v.GitVersion) == "" {
		return "not known"
	}
	return v.GitVersion
}
