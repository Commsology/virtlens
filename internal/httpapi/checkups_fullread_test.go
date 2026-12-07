package httpapi_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/testcluster"
)

func (e *ckEnv) seedCheckupResults() {
	e.cluster.Add("configmaps", "team-a", "secret-result", map[string]any{
		"metadata": map[string]any{"labels": map[string]any{"kiagnose/checkup-type": "kubevirt-vm-latency"}},
		"data":     map[string]any{"status.succeeded": "true", "status.completionTimestamp": "2026-11-20T11:00:00Z", "status.result.sourceNode": "only-for-readers-of-configmaps"}})
}

type tableBody struct {
	State        string `json:"state"`
	StateMessage string `json:"stateMessage"`
	Rows         []struct{ ID string }
}

func (e *ckEnv) checkupsTable(t *testing.T, u user) (tableBody, string) {
	t.Helper()
	r := e.get(t, "/api/v1/tables/checkups", u.cookie)
	if r.StatusCode != 200 {
		t.Fatalf("%d %s", r.StatusCode, r.Body)
	}
	var b tableBody
	if err := json.Unmarshal(r.Body, &b); err != nil {
		t.Fatal(err)
	}
	return b, string(r.Body)
}

// A user with a cluster-wide read role that lacks ConfigMaps or Jobs reads everything else from the shared snapshot,
// and the Checkups table says it is not readable for them. They never receive what another user's right to read
// ConfigMaps put into a snapshot, whoever loaded it first.
func TestAFullReadUserWithoutConfigMapsAndJobsKeepsTheSharedSnapshotButNeverSeesTheCheckups(t *testing.T) {
	for _, order := range []string{"the reader of ConfigMaps first", "the user without them first"} {
		t.Run(order, func(t *testing.T) {
			e := newCkEnv(t, nil)
			e.cluster.AddUser("tok-nocm", testcluster.User{Name: "nora", All: true, Forbidden: []string{"configmaps", "jobs"}})
			e.seedCheckupResults()
			var admin, nora user
			if strings.HasPrefix(order, "the reader") {
				admin = e.as(t, "tok-admin")
				if b, _ := e.checkupsTable(t, admin); len(b.Rows) != 1 {
					t.Fatalf("the reader of ConfigMaps sees %v", b.Rows)
				}
				nora = e.as(t, "tok-nocm")
			} else {
				nora = e.as(t, "tok-nocm")
				admin = e.as(t, "tok-admin")
			}
			b, body := e.checkupsTable(t, nora)
			if len(b.Rows) != 0 || b.State != "refused" || strings.Contains(body, "only-for-readers-of-configmaps") || strings.Contains(body, "secret-result") {
				t.Errorf("nora sees %s", body)
			}
			if got := rowNames(t, e.get(t, "/api/v1/tables/vms", nora.cookie)); len(got) != 2 {
				t.Errorf("everything else is still read, from the shared snapshot: %v", got)
			}
			status := e.get(t, "/api/v1/status", nora.cookie).json(t)
			if scope, _ := status["scope"].(map[string]any); scope["fullRead"] != true {
				t.Errorf("nora is not full-read: %v", status["scope"])
			}
			if b, _ := e.checkupsTable(t, admin); len(b.Rows) != 1 {
				t.Errorf("the reader of ConfigMaps lost them: %v", b.Rows)
			}
		})
	}
}

func TestTheAllowListOfNamespacesReachesThePreflightAndTheFormSaysTheSameForEveryOtherNamespace(t *testing.T) {
	e := newCkEnv(t, func(o *ckOpts) { o.namespaces = []string{"team-b"} })
	alice := e.as(t, "tok-alice")
	body := latencyBody()
	r := e.post(t, "/api/v1/checkups/preflight", alice, body)
	if r.StatusCode != 422 || !strings.Contains(string(r.Body), "limited to") {
		t.Errorf("a namespace the user can read but VirtLens may not use: %d %s", r.StatusCode, r.Body)
	}
	bob := e.as(t, "tok-bob")
	body["namespace"] = "team-b"
	if r := e.post(t, "/api/v1/checkups/preflight", bob, body); r.StatusCode != 200 {
		t.Errorf("an allowed namespace: %d %s", r.StatusCode, r.Body)
	}
}

// Without a check of the optional kinds, or when it cannot be made, nobody is taken to be able to read them, so the shared
// snapshot is read without them whoever reads it: the reader of ConfigMaps does not hand them to the user who cannot.
func TestWithoutAnAnswerAboutTheOptionalKindsTheSharedSnapshotReadsNoneOfThem(t *testing.T) {
	for _, mode := range []string{"none", "error"} {
		t.Run(mode, func(t *testing.T) {
			e := newCkEnv(t, func(o *ckOpts) { o.optionalCheck = mode })
			e.cluster.AddUser("tok-nocm", testcluster.User{Name: "nora", All: true, Forbidden: []string{"configmaps", "jobs"}})
			e.seedCheckupResults()
			admin, nora := e.as(t, "tok-admin"), e.as(t, "tok-nocm")
			for who, u := range map[string]user{"the reader": admin, "the user without": nora} {
				b, body := e.checkupsTable(t, u)
				if len(b.Rows) != 0 || b.State != "refused" || strings.Contains(body, "only-for-readers-of-configmaps") {
					t.Errorf("%s sees %s", who, body)
				}
			}
			if got := rowNames(t, e.get(t, "/api/v1/tables/vms", admin.cookie)); len(got) != 2 {
				t.Errorf("everything else is still read: %v", got)
			}
		})
	}
}

// A user who loses the right to list ConfigMaps is moved to the group that does not read them within the check's interval,
// and from then on is not shown what the others' snapshot holds.
func TestAUserWhoLosesTheRightToListConfigMapsLeavesTheSnapshotThatReadsThem(t *testing.T) {
	e := newCkEnv(t, nil)
	e.cluster.AddUser("tok-nora", testcluster.User{Name: "nora", All: true})
	e.seedCheckupResults()
	nora := e.as(t, "tok-nora")
	if b, _ := e.checkupsTable(t, nora); len(b.Rows) != 1 {
		t.Fatalf("with the right: %v", b.Rows)
	}
	e.cluster.AddUser("tok-nora", testcluster.User{Name: "nora", All: true, Forbidden: []string{"configmaps", "jobs"}})
	e.clock.now = e.clock.now.Add(3 * time.Minute)
	b, body := e.checkupsTable(t, nora)
	if len(b.Rows) != 0 || b.State != "refused" || strings.Contains(body, "only-for-readers-of-configmaps") {
		t.Errorf("after losing it: %s", body)
	}
}
