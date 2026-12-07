package httpapi_test

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/neil1taylor/virtlens/internal/demo"
	healthpkg "github.com/neil1taylor/virtlens/internal/health"
	"github.com/neil1taylor/virtlens/internal/httpapi"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

type vmFindingsResponse struct {
	VM       string  `json:"vm"`
	Node     *string `json:"node"`
	Findings []struct {
		ID         string `json:"id"`
		Check      string `json:"check"`
		ObjectKind string `json:"objectKind"`
		Message    string `json:"message"`
		Link       *struct {
			Table   string   `json:"table"`
			Filters []string `json:"filters"`
		} `json:"link"`
	} `json:"findings"`
	NodeFindings []struct {
		ID         string `json:"id"`
		Check      string `json:"check"`
		ObjectKind string `json:"objectKind"`
		Link       *struct {
			Table   string   `json:"table"`
			Filters []string `json:"filters"`
		} `json:"link"`
	} `json:"nodeFindings"`
	Notices []string `json:"notices"`
}

func vmFindings(t *testing.T, url string) (int, vmFindingsResponse, string) {
	t.Helper()
	res := get(t, url, nil)
	b := activityBody(t, res)
	var v vmFindingsResponse
	if res.StatusCode == 200 {
		if err := json.Unmarshal(b, &v); err != nil {
			t.Fatalf("%v: %.300s", err, b)
		}
	}
	return res.StatusCode, v, string(b)
}

func TestAVMsFindingsAreThoseTheHealthViewGivesForIt(t *testing.T) {
	srv := newDemoServer(t)
	_, all, _ := health(t, srv.URL+"/api/v1/health")
	want := map[string]bool{}
	for _, f := range all.Findings {
		if f.ObjectKind == "VirtualMachine" && f.Namespace != nil && *f.Namespace == "prod" && f.Object != nil && *f.Object == "web-02" {
			want[f.ID] = true
		}
		for _, r := range f.Related {
			if r.Kind == "VirtualMachine" && r.Namespace == "prod" && r.Name == "web-02" {
				want[f.ID] = true // a line about a set of VMs concerns each of them
			}
		}
	}
	if len(want) == 0 {
		t.Fatal("the demo has no finding about prod/web-02 to test with")
	}
	code, got, body := vmFindings(t, srv.URL+"/api/v1/vms/prod/web-02/findings")
	if code != 200 {
		t.Fatalf("%d %s", code, body)
	}
	if got.VM != "prod/web-02" || len(got.Findings) != len(want) {
		t.Fatalf("%s: %d findings, the Health view has %d for it", got.VM, len(got.Findings), len(want))
	}
	for _, f := range got.Findings {
		if !want[f.ID] || f.Message == "" || f.ObjectKind == "VirtualMachine" && (f.Link == nil || f.Link.Table != "vms") {
			t.Errorf("finding %+v is not one of the Health view's, or lacks a field", f)
		}
	}
}

func TestAVMOnANodeWithAFindingGetsTheNodesFindingsApartAndLinkedToTheNode(t *testing.T) {
	srv := newDemoServer(t)
	code, got, body := vmFindings(t, srv.URL+"/api/v1/vms/prod/web-03/findings")
	if code != 200 {
		t.Fatalf("%d %s", code, body)
	}
	if got.Node == nil || *got.Node != "node-3" {
		t.Fatalf("node = %v", got.Node)
	}
	if len(got.NodeFindings) == 0 {
		t.Fatal("no finding about node-3, which has one")
	}
	for _, f := range got.NodeFindings {
		if f.ObjectKind != "Node" || f.Link == nil || f.Link.Table != "nodes" || len(f.Link.Filters) != 1 || f.Link.Filters[0] != "name:eq:node-3" {
			t.Errorf("node finding %+v: it must be about the node and link to its row", f)
		}
	}
	for _, f := range got.Findings {
		if f.ObjectKind == "Node" {
			t.Errorf("node finding %s is also listed as the VM's own", f.ID)
		}
	}
}

func TestAVMWithNoFindingsGetsEmptyListsAndTheNoticesNotACleanBill(t *testing.T) {
	snap := &snapshot.Snapshot{TakenAt: time.Now(), Objects: map[string][]snapshot.Object{
		snapshot.ResVMs: {{"metadata": map[string]any{"namespace": "prod", "name": "quiet"}, "status": map[string]any{"printableStatus": "Stopped"},
			"spec": map[string]any{"template": map[string]any{"spec": map[string]any{"domain": map[string]any{"resources": map[string]any{"limits": map[string]any{"cpu": "1", "memory": "1Gi"}}}}}}}},
		// A policy that selects every pod of the namespace in both directions: without one, NW001 would say the VM's interface has none, and with one direction it would name the other.
		snapshot.ResNetworkPolicies: {{"metadata": map[string]any{"namespace": "prod", "name": "deny"}, "spec": map[string]any{"podSelector": map[string]any{}, "policyTypes": []any{"Ingress", "Egress"}}}},
	}}
	if about := healthpkg.Run(snap).About("VirtualMachine", "prod", "quiet"); len(about) != 0 {
		t.Fatalf("the test's VM has findings %v: it must have none", about)
	}
	srv := httptest.NewServer(httpapi.New(httpapi.Config{Static: fstest.MapFS{"index.html": {Data: []byte("x")}}, Cluster: demo.Cluster(), Snapshot: snap}))
	t.Cleanup(srv.Close)
	code, got, body := vmFindings(t, srv.URL+"/api/v1/vms/prod/quiet/findings")
	if code != 200 {
		t.Fatalf("%d %s", code, body)
	}
	if got.Node != nil || len(got.Findings) != 0 || len(got.NodeFindings) != 0 {
		t.Errorf("node %v, findings %v, node findings %v", got.Node, got.Findings, got.NodeFindings)
	}
	if !strings.Contains(body, `"findings":[]`) || !strings.Contains(body, `"nodeFindings":[]`) {
		t.Errorf("empty lists must be [] not null: %s", body)
	}
	if len(got.Notices) == 0 {
		t.Error("no metrics were read, and the response must be able to say what could not be checked")
	}
}

func TestAVMThatAFleetLineListsHasThatLineAmongItsFindings(t *testing.T) {
	srv := newDemoServer(t)
	_, got, _ := vmFindings(t, srv.URL+"/api/v1/vms/prod/web-01/findings")
	for _, f := range got.Findings {
		if f.Check == "VM012" && f.ObjectKind == "VirtualMachines" {
			return
		}
	}
	t.Errorf("prod/web-01 is one of the VMs of a VM012 line and its findings are %+v", got.Findings)
}

func TestTheFindingsOfAVMThatIsNotThereIs404AndNamesNothing(t *testing.T) {
	srv := newDemoServer(t)
	res := get(t, srv.URL+"/api/v1/vms/prod/nope/findings", nil)
	if res.StatusCode != 404 {
		t.Fatalf("status %d", res.StatusCode)
	}
	if body := activityBody(t, res); !strings.Contains(string(body), "No such VM.") || strings.Contains(string(body), "nope") {
		t.Errorf("%s", body)
	}
}

func TestALimitedUserGetsTheFindingsOfTheirOwnVMsOnly(t *testing.T) {
	e := newInvEnv(t, nil)
	alice, _ := e.signIn(t, "tok-alice")
	own := e.get(t, "/api/v1/vms/team-a/a-vm/findings", alice)
	if own.StatusCode != 200 {
		t.Fatalf("own VM: %d %s", own.StatusCode, own.Body)
	}
	for _, secret := range otherTeams {
		if strings.Contains(string(own.Body), secret) {
			t.Errorf("another team's name %q reached a limited user: %.300s", secret, own.Body)
		}
	}
	if other := e.get(t, "/api/v1/vms/team-b/b-vm/findings", alice); other.StatusCode != 404 || strings.Contains(string(other.Body), "b-vm") {
		t.Errorf("another team's VM: %d %s", other.StatusCode, other.Body)
	}
	if r := e.do(t, "GET", "/api/v1/vms/team-a/a-vm/findings", nil); r.StatusCode != 401 {
		t.Errorf("without a session: %d", r.StatusCode)
	}
	if v := e.cluster.Violations(); len(v) != 0 {
		t.Fatalf("writes: %v", v)
	}
}
