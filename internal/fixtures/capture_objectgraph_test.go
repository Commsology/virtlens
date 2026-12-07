package fixtures_test

import (
	"context"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/collector"
	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/objectgraph"
	"github.com/neil1taylor/virtlens/internal/testcluster"
)

func graphCaptureCluster(t *testing.T, gateOn bool) *testcluster.Cluster {
	c := lab(t)
	if gateOn {
		c.AddObjectGraph("payroll-prod", "payroll-db-01", payrollGraph)
		// hr-web-02 has no graph: the cluster answers 404 for it.
	}
	return c
}

func graphCalls(c *testcluster.Cluster) []string {
	var out []string
	for _, call := range c.Calls() {
		if strings.HasSuffix(call.Path, "/objectgraph") {
			out = append(out, call.Method+" "+call.Path)
		}
	}
	return out
}

func TestACaptureKeepsTheObjectGraphsTheClusterServesAndSanitisesThem(t *testing.T) {
	c := graphCaptureCluster(t, true)
	raw, id, err := fixtures.Capture(context.Background(), collector.New(collector.Options{}), cfgFor(t, c, "tok-admin"),
		fixtures.CaptureInfo{ClusterName: "acme-prod-cluster", VirtLensVersion: "v-test", ObjectGraph: objectgraph.Reader{}})
	if err != nil {
		t.Fatal(err)
	}
	if len(raw.Subresources) != 1 || raw.Subresources["payroll-prod/payroll-db-01/objectgraph"] == nil {
		t.Fatalf("subresources %v: only the VM the cluster has a graph for is kept", raw.Subresources)
	}
	for _, call := range graphCalls(c) {
		if !strings.HasPrefix(call, "GET ") {
			t.Errorf("capture sent %s", call)
		}
	}
	if len(graphCalls(c)) != 2 {
		t.Errorf("calls %v, want one for each of the 2 VMs", graphCalls(c))
	}
	san, err := fixtures.Sanitise(raw, id)
	if err != nil {
		t.Fatal(err)
	}
	if set := san.Snapshot().ObjectGraphs; set == nil || len(san.Subresources) != 1 {
		t.Errorf("the sanitised bundle's graphs: %v", san.Subresources)
	}
	_, content := written(t, san)
	for _, real := range []string{"payroll", "acme", "jsmith"} {
		if strings.Contains(strings.ToLower(content), real) {
			t.Errorf("%q survived capture and sanitising", real)
		}
	}
}

func TestACaptureOfAClusterWithTheGateOffAsksOnceAndKeepsNothing(t *testing.T) {
	c := graphCaptureCluster(t, false)
	raw, _, err := fixtures.Capture(context.Background(), collector.New(collector.Options{}), cfgFor(t, c, "tok-admin"),
		fixtures.CaptureInfo{ClusterName: "acme-prod-cluster", ObjectGraph: objectgraph.Reader{}})
	if err != nil {
		t.Fatal(err)
	}
	if len(raw.Subresources) != 0 {
		t.Errorf("subresources %v", raw.Subresources)
	}
	if calls := graphCalls(c); len(calls) != 1 {
		t.Errorf("calls %v: a gate that is off for one VM is off for all, so ask once", calls)
	}
}

func TestACaptureWithNoGraphReaderMakesNoGraphCall(t *testing.T) {
	c := graphCaptureCluster(t, true)
	if _, _, err := fixtures.Capture(context.Background(), collector.New(collector.Options{}), cfgFor(t, c, "tok-admin"),
		fixtures.CaptureInfo{ClusterName: "acme-prod-cluster"}); err != nil {
		t.Fatal(err)
	}
	if calls := graphCalls(c); len(calls) != 0 {
		t.Errorf("calls %v", calls)
	}
}
