package httpapi_test

import (
	"io"
	"log/slog"
	"sort"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/getkin/kin-openapi/openapi3"

	"github.com/neil1taylor/virtlens/internal/checkups"
	"github.com/neil1taylor/virtlens/internal/collector"
	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/httpapi"
	"github.com/neil1taylor/virtlens/internal/session"
	"github.com/neil1taylor/virtlens/internal/snapcache"
)

// The manual's API page is made from api/openapi.yaml. A route the server serves that the contract does not
// list would be missing from the page, and an operation the contract lists that no route serves would be on it
// for nothing, so the two lists are compared both ways, on a server of one cluster with every optional route turned on and on a server of several.
func TestEveryRouteTheServerServesIsInTheContractAndEveryOperationHasARoute(t *testing.T) {
	reader := collector.New(collector.Options{})
	cache := snapcache.New(snapcache.Options{Reader: reader, Check: reader.CanReadEverything, CheckOptional: reader.CanReadOptional, Interval: time.Hour, Timeout: time.Second})
	t.Cleanup(cache.Close)
	runner := checkups.NewRunner(checkups.RunnerOptions{Images: checkups.DefaultImages(), Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	cfg := httpapi.Config{
		Static: fstest.MapFS{"index.html": {Data: []byte("<!doctype html>")}}, Cluster: demo.Cluster(),
		Auth: &httpapi.Auth{Sessions: session.NewStore(nil)}, Cache: cache, Checkups: runner,
	}
	_, patterns := httpapi.NewWithRoutes(cfg)
	// A server of several clusters has routes that one of a single cluster does not.
	multi := func(name string) httpapi.Cluster {
		r := collector.New(collector.Options{})
		c := snapcache.New(snapcache.Options{Reader: r, Check: r.CanReadEverything, Interval: time.Hour, Timeout: time.Second, ClusterName: name})
		t.Cleanup(c.Close)
		return httpapi.Cluster{Name: name, Host: "https://" + name + ".example.com", Cache: c}
	}
	_, more := httpapi.NewWithRoutes(httpapi.Config{
		Static: cfg.Static, Cluster: demo.Cluster(), Clusters: []httpapi.Cluster{multi("a"), multi("b")},
		Auth: &httpapi.Auth{Sessions: session.NewStore(nil)},
	})
	served := map[string]bool{}
	for _, p := range append(patterns, more...) {
		switch p {
		case "/api/", "/", "/docs", "/docs/": // the unknown-API answer, the web app and the manual, none an operation
			continue
		case "/mcp": // one route for every method; the contract lists the only one it takes
			p = "POST /mcp"
		}
		served[p] = true
	}
	doc, err := openapi3.NewLoader().LoadFromFile("../../api/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	listed := map[string]bool{}
	for path, item := range doc.Paths.Map() {
		for method := range item.Operations() {
			// The router reads "vms.csv" as the id of /tables/{id}, so one route serves both contract paths.
			if path == "/api/v1/tables/{id}.csv" {
				path = "/api/v1/tables/{id}"
			}
			listed[method+" "+path] = true
		}
	}
	var missingFromContract, missingRoute []string
	for p := range served {
		if !listed[p] {
			missingFromContract = append(missingFromContract, p)
		}
	}
	for p := range listed {
		if !served[p] {
			missingRoute = append(missingRoute, p)
		}
	}
	sort.Strings(missingFromContract)
	sort.Strings(missingRoute)
	if len(missingFromContract) > 0 {
		t.Errorf("served but not in api/openapi.yaml: %s", strings.Join(missingFromContract, ", "))
	}
	if len(missingRoute) > 0 {
		t.Errorf("in api/openapi.yaml but not served: %s", strings.Join(missingRoute, ", "))
	}
}
