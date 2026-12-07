package httpapi_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/httpapi"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// The page shows the cluster by a name a person can tell from another cluster's. An
// address is not a name: it is shown only as secondary text, and only when no name is known.

func clusterOfAnswer(t *testing.T, body map[string]any) (name, address string) {
	t.Helper()
	c, _ := body["cluster"].(map[string]any)
	name, _ = c["name"].(string)
	address, _ = c["address"].(string)
	return name, address
}

func TestASessionOnAClusterThatGivesNoNameHasNoNameAndKeepsTheAddressApart(t *testing.T) {
	e := newInvEnv(t, nil)
	cookie, _ := e.signIn(t, "tok-admin")
	if r := e.get(t, "/api/v1/tables/vms", cookie); r.StatusCode != 200 {
		t.Fatalf("tables: %d %s", r.StatusCode, r.Body)
	}
	name, address := clusterOfAnswer(t, e.get(t, "/api/v1/session", cookie).json(t))
	if name != "" {
		t.Errorf("the session names the cluster %q, but the cluster gave no name", name)
	}
	if !strings.HasPrefix(address, "127.0.0.1:") {
		t.Errorf("the address the person signed in to is not kept as secondary text: %q", address)
	}
	if st := e.get(t, "/api/v1/status", cookie).json(t); st["cluster"] != nil {
		t.Errorf("the status names a cluster the snapshot does not name: %v", st["cluster"])
	}
}

func TestASessionOnAClusterThatGivesANameShowsTheNameOnceTheClusterHasBeenRead(t *testing.T) {
	e := newInvEnv(t, nil)
	e.cluster.Define("config.openshift.io", "v1", "infrastructures", "Infrastructure", false)
	e.cluster.Add("infrastructures", "", "cluster", map[string]any{
		"status": map[string]any{"infrastructureName": "lab-x7k2p", "apiServerURL": "https://api.lab.example.test:6443"},
	})
	cookie, _ := e.signIn(t, "tok-admin")
	if r := e.get(t, "/api/v1/tables/vms", cookie); r.StatusCode != 200 {
		t.Fatalf("tables: %d %s", r.StatusCode, r.Body)
	}
	if name, _ := clusterOfAnswer(t, e.get(t, "/api/v1/session", cookie).json(t)); name != "lab-x7k2p" {
		t.Errorf("session cluster name %q, want lab-x7k2p", name)
	}
	if name, _ := clusterOfAnswer(t, e.get(t, "/api/v1/status", cookie).json(t)); name != "lab-x7k2p" {
		t.Errorf("status cluster name %q, want lab-x7k2p", name)
	}
}

func sessionOfBundle(t *testing.T, configured string, snap *snapshot.Snapshot) map[string]any {
	t.Helper()
	h := httpapi.New(httpapi.Config{Static: fstest.MapFS{"index.html": {Data: []byte("x")}}, Cluster: demo.ClusterInfo{Name: configured}, Snapshot: snap})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/session", nil))
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("not JSON: %s", rec.Body.String())
	}
	return body
}

func TestARecordedBundleWhoseNameIsAnAddressHasNoNameAndShowsTheAddressApart(t *testing.T) {
	name, address := clusterOfAnswer(t, sessionOfBundle(t, "172.26.0.1:443", &snapshot.Snapshot{}))
	if name != "" || address != "172.26.0.1:443" {
		t.Fatalf("name %q, address %q; want no name and the address apart", name, address)
	}
}

func TestARecordedBundleWhoseNameIsAnAddressTakesTheNameTheSnapshotHolds(t *testing.T) {
	snap := demo.Snapshot()
	snap.ClusterName = "lab-x7k2p"
	name, address := clusterOfAnswer(t, sessionOfBundle(t, "172.26.0.1:443", snap))
	if name != "lab-x7k2p" || address != "172.26.0.1:443" {
		t.Fatalf("name %q, address %q", name, address)
	}
}

func TestARecordedBundleWithAUsableNameShowsThatNameAndNoAddress(t *testing.T) {
	name, address := clusterOfAnswer(t, sessionOfBundle(t, "example-cluster", &snapshot.Snapshot{}))
	if name != "example-cluster" || address != "" {
		t.Fatalf("name %q, address %q", name, address)
	}
}
