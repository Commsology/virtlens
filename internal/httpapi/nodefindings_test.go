package httpapi_test

import (
	"encoding/json"
	"sort"
	"strings"
	"testing"
)

type nodeFindingsResponse struct {
	Node     string `json:"node"`
	Findings []struct {
		ID         string `json:"id"`
		Check      string `json:"check"`
		ObjectKind string `json:"objectKind"`
		Object     string `json:"object"`
		Message    string `json:"message"`
	} `json:"findings"`
	Notices []string `json:"notices"`
}

func nodeFindings(t *testing.T, url string) (int, nodeFindingsResponse, string) {
	t.Helper()
	res := get(t, url, nil)
	b := activityBody(t, res)
	var v nodeFindingsResponse
	if res.StatusCode == 200 {
		if err := json.Unmarshal(b, &v); err != nil {
			t.Fatalf("%v: %.300s", err, b)
		}
	}
	return res.StatusCode, v, string(b)
}

// The nodes table counts the findings that are about a node or list it among their related
// objects (VM006 names the node a VM has more vCPUs than). The node's findings must be the
// same set, or the table says a node has findings and its page says none.
func TestANodesFindingsAreThoseTheNodesTableCountsForIt(t *testing.T) {
	srv := newDemoServer(t)
	_, all, _ := health(t, srv.URL+"/api/v1/health")
	var want []string
	related := false
	for _, f := range all.Findings {
		about := f.ObjectKind == "Node" && f.Object != nil && *f.Object == "node-5"
		for _, r := range f.Related {
			if r.Kind == "Node" && r.Name == "node-5" {
				about = true
				related = related || f.ObjectKind != "Node"
			}
		}
		if about {
			want = append(want, f.ID)
		}
	}
	if !related {
		t.Fatal("the demo has no finding that only lists node-5 in related (VM006 does): the test has nothing to prove")
	}
	code, got, body := nodeFindings(t, srv.URL+"/api/v1/nodes/node-5/findings")
	if code != 200 {
		t.Fatalf("%d %s", code, body)
	}
	var ids []string
	for _, f := range got.Findings {
		ids = append(ids, f.ID)
	}
	sort.Strings(ids)
	sort.Strings(want)
	if got.Node != "node-5" || strings.Join(ids, ",") != strings.Join(want, ",") {
		t.Fatalf("node %q findings %v, the Health view has %v for it", got.Node, ids, want)
	}
	if len(got.Notices) == 0 {
		t.Error("the response must carry what the checks could not tell, so that an empty list is not read as a clean bill")
	}
}

func TestANodeWithNoFindingsGetsAnEmptyListNotNull(t *testing.T) {
	srv := newDemoServer(t)
	code, got, body := nodeFindings(t, srv.URL+"/api/v1/nodes/node-4/findings")
	if code != 200 || len(got.Findings) != 0 || !strings.Contains(body, `"findings":[]`) {
		t.Fatalf("%d %s", code, body)
	}
}

func TestTheFindingsOfANodeThatIsNotThereIs404AndNamesNothing(t *testing.T) {
	srv := newDemoServer(t)
	res := get(t, srv.URL+"/api/v1/nodes/nope/findings", nil)
	if res.StatusCode != 404 {
		t.Fatalf("status %d", res.StatusCode)
	}
	if body := activityBody(t, res); !strings.Contains(string(body), "No such node.") || strings.Contains(string(body), "nope") {
		t.Errorf("%s", body)
	}
	if res := get(t, srv.URL+"/api/v1/nodes/Not_A_Name/findings", nil); res.StatusCode != 404 {
		t.Errorf("a name that is not a Kubernetes name: %d", res.StatusCode)
	}
}

func TestANodeALimitedUserCannotListIsTheSame404AsAMissingOneAndASessionIsNeeded(t *testing.T) {
	e := newInvEnv(t, nil)
	alice, _ := e.signIn(t, "tok-alice")
	f, m := e.get(t, "/api/v1/nodes/node-b/findings", alice), e.get(t, "/api/v1/nodes/nothing/findings", alice)
	if f.StatusCode != 404 || m.StatusCode != 404 || withoutRequestID(f.Body) != withoutRequestID(m.Body) || strings.Contains(string(f.Body), "node-b") {
		t.Errorf("another team's node: %d %s; a missing one: %d %s", f.StatusCode, f.Body, m.StatusCode, m.Body)
	}
	if r := e.do(t, "GET", "/api/v1/nodes/node-b/findings", nil); r.StatusCode != 401 {
		t.Errorf("without a session: %d", r.StatusCode)
	}
	if v := e.cluster.Violations(); len(v) != 0 {
		t.Fatalf("writes: %v", v)
	}
}
