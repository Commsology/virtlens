package httpapi_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/testcluster"
)

// Spec D6: a user shares the cluster snapshot only if they can read everything
// it contains. The snapshot holds every registered kind, so a user who may list
// VMs, VMIs, nodes and virt-handler pods cluster-wide but not, say, instance
// types must read a snapshot of their own, and nothing derived from the kind
// they may not read may reach them.

const (
	// The vCPU counts are the only values these kinds put on a page, and a
	// count is a number, so no text marker can carry it. Each is a seven-digit
	// number no fixture, port, count or timestamp produces, and hasValue only
	// matches it as a whole number, never inside a longer run of digits.
	clusterTypeCPU = "7340117" // the vCPUs of a cluster-wide instance type
	nsTypeCPU      = "8120931" // the vCPUs of an instance type in team-a
	revisionCPU    = "9054427" // the vCPUs of a stored revision
	consoleHost    = "console.secret-host.example.test"
)

// fullReadFixture adds the kinds the VMs table derives values from, and three
// VMs that each get a value from exactly one of them.
func fullReadFixture(e *invEnv) {
	c := e.cluster
	c.Define("instancetype.kubevirt.io", "v1beta1", "virtualmachineclusterinstancetypes", "VirtualMachineClusterInstancetype", false)
	c.Define("instancetype.kubevirt.io", "v1beta1", "virtualmachineinstancetypes", "VirtualMachineInstancetype", true)
	c.Define("apps", "v1", "controllerrevisions", "ControllerRevision", true)
	c.Define("config.openshift.io", "v1", "consoles", "Console", false)
	c.Define("", "v1", "nodes", "Node", false)
	c.Define("", "v1", "pods", "Pod", true)
	c.Add("virtualmachineclusterinstancetypes", "", "live-c", map[string]any{
		"spec": map[string]any{"cpu": map[string]any{"guest": 7340117}, "memory": map[string]any{"guest": "3Gi"}}})
	c.Add("virtualmachineinstancetypes", "team-a", "live-n", map[string]any{
		"spec": map[string]any{"cpu": map[string]any{"guest": 8120931}, "memory": map[string]any{"guest": "3Gi"}}})
	c.Add("controllerrevisions", "team-a", "rev-secret", map[string]any{
		"metadata": map[string]any{"labels": map[string]any{"instancetype.kubevirt.io/object-name": "gone"}},
		"data":     map[string]any{"spec": map[string]any{"cpu": map[string]any{"guest": 9054427}, "memory": map[string]any{"guest": "3Gi"}}}})
	c.Add("consoles", "", "cluster", map[string]any{"status": map[string]any{"consoleURL": "https://" + consoleHost}})
	c.Add("nodes", "", "node-a", map[string]any{})
	c.Add("pods", "openshift-cnv", "virt-handler-x", map[string]any{
		"metadata": map[string]any{"labels": map[string]any{"kubevirt.io": "virt-handler"}},
		"spec":     map[string]any{"nodeName": "node-a"}})
	for name, it := range map[string]map[string]any{
		"cluster-vm":  {"name": "live-c"},
		"ns-vm":       {"name": "live-n", "kind": "VirtualMachineInstancetype"},
		"revision-vm": {"name": "gone", "revisionName": "rev-secret"},
	} {
		c.Add(testcluster.VMs, "team-a", name, map[string]any{
			"apiVersion": "kubevirt.io/v1", "kind": "VirtualMachine",
			"spec": map[string]any{"runStrategy": "Always", "instancetype": it}})
	}
	c.AddUser("tok-B-cluster-types", testcluster.User{Name: "b1", All: true, Forbidden: []string{"virtualmachineclusterinstancetypes"}})
	c.AddUser("tok-B-types", testcluster.User{Name: "b2", All: true, Forbidden: []string{"virtualmachineinstancetypes"}})
	c.AddUser("tok-B-revisions", testcluster.User{Name: "b3", All: true, Forbidden: []string{"controllerrevisions"}})
	c.AddUser("tok-B-console", testcluster.User{Name: "b4", All: true, Forbidden: []string{"consoles"}})
}

// hasValue reports whether body holds value as a whole number or as a whole
// word, not as part of a longer run of digits or letters.
func hasValue(body, value string) bool {
	for from := 0; ; {
		i := strings.Index(body[from:], value)
		if i < 0 {
			return false
		}
		start, end := from+i, from+i+len(value)
		if (start == 0 || !isWordByte(body[start-1])) && (end == len(body) || !isWordByte(body[end])) {
			return true
		}
		from = start + 1
	}
}

func isWordByte(b byte) bool {
	return b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b == '_'
}

// pagesOf reads every endpoint that carries a table or a VM's values.
func pagesOf(t *testing.T, e *invEnv, c *http.Cookie, csrf string) string {
	t.Helper()
	var all strings.Builder
	for _, p := range []string{
		"/api/v1/session", "/api/v1/status", "/api/v1/tables", "/api/v1/tables/vms", "/api/v1/tables/vms.csv",
		"/api/v1/tables/vms?pageSize=500", "/api/v1/tables/vms?q=vm", "/api/v1/tables/vms.csv?q=vm",
		"/api/v1/vms/team-a/cluster-vm", "/api/v1/vms/team-a/ns-vm", "/api/v1/vms/team-a/revision-vm",
	} {
		r := e.get(t, p, c)
		if r.StatusCode != 200 {
			t.Fatalf("%s: %d %s", p, r.StatusCode, r.Body)
		}
		all.Write(r.Body)
	}
	r := e.do(t, "POST", "/api/v1/refresh", nil, withCookies(c), withCSRF(csrf))
	if r.StatusCode != 200 {
		t.Fatalf("refresh: %d %s", r.StatusCode, r.Body)
	}
	all.Write(r.Body)
	return all.String()
}

func TestAUserWhoCannotListAKindInTheSharedSnapshotNeverJoinsItOrSeesWhatItHolds(t *testing.T) {
	for _, tc := range []struct {
		name, token, refused string
		hidden               []string // what only the kind the user may not read supplies
		stillVisible         []string // what the user's own reads do give them
	}{
		{"cluster instance types", "tok-B-cluster-types", "virtualmachineclusterinstancetypes.instancetype.kubevirt.io", []string{clusterTypeCPU}, []string{nsTypeCPU, revisionCPU, consoleHost}},
		{"namespaced instance types", "tok-B-types", "virtualmachineinstancetypes.instancetype.kubevirt.io", []string{nsTypeCPU}, []string{clusterTypeCPU, revisionCPU, consoleHost}},
		{"controller revisions", "tok-B-revisions", "controllerrevisions.apps", []string{revisionCPU}, []string{clusterTypeCPU, nsTypeCPU, consoleHost}},
		{"the console config", "tok-B-console", "consoles.config.openshift.io", []string{consoleHost}, []string{clusterTypeCPU, nsTypeCPU, revisionCPU}},
	} {
		for _, adminFirst := range []bool{true, false} {
			name := tc.name + ", admin second"
			if adminFirst {
				name = tc.name + ", admin first"
			}
			t.Run(name, func(t *testing.T) {
				e := newInvEnv(t, nil)
				fullReadFixture(e)
				var admin *http.Cookie
				if adminFirst {
					var adminCSRF string
					admin, adminCSRF = e.signIn(t, "tok-admin")
					seen := pagesOf(t, e, admin, adminCSRF)
					for _, want := range []string{clusterTypeCPU, nsTypeCPU, revisionCPU, consoleHost} {
						if !hasValue(seen, want) {
							t.Fatalf("the full-read user's pages lack %q: the fixture does not show the kind's value", want)
						}
					}
				}
				b, csrf := e.signIn(t, tc.token)
				if !adminFirst {
					admin, _ = e.signIn(t, "tok-admin")
				}
				bPages := pagesOf(t, e, b, csrf)
				for _, secret := range tc.hidden {
					if hasValue(bPages, secret) {
						t.Errorf("a value of a kind the user may not list (%q) reached them", secret)
					}
				}
				for _, want := range tc.stillVisible {
					if !hasValue(bPages, want) {
						t.Errorf("the user's own snapshot lost %q, which their own reads give", want)
					}
				}
				st := e.get(t, "/api/v1/status", b).json(t)
				if st["shared"] == true || st["scope"].(map[string]any)["fullRead"] == true {
					t.Errorf("the user joined the shared snapshot: %v", st)
				}
				if !strings.Contains(string(e.get(t, "/api/v1/status", b).Body), tc.refused) {
					t.Errorf("the refusal banner does not name %s: %s", tc.refused, e.get(t, "/api/v1/status", b).Body)
				}
				if st := e.get(t, "/api/v1/status", admin).json(t); st["scope"].(map[string]any)["fullRead"] != true {
					t.Errorf("the full-read user lost the shared snapshot: %v", st)
				}
				if v := e.cluster.Violations(); len(v) != 0 {
					t.Fatalf("writes: %v", v)
				}
			})
		}
	}
}

// A kind the cluster does not serve cannot leak, so it never keeps a user out.
func TestAKindTheClusterDoesNotServeDoesNotKeepAUserOutOfTheSharedSnapshot(t *testing.T) {
	e := newInvEnv(t, nil)
	e.cluster.AddUser("tok-C", testcluster.User{Name: "c", All: true,
		Forbidden: []string{"virtualmachineclusterinstancetypes", "virtualmachineinstancetypes", "controllerrevisions", "consoles"}})
	c, _ := e.signIn(t, "tok-C")
	if got := rowNames(t, e.get(t, "/api/v1/tables/vms", c)); len(got) != 3 {
		t.Fatalf("rows %v", got)
	}
	st := e.get(t, "/api/v1/status", c).json(t)
	if st["scope"].(map[string]any)["fullRead"] != true {
		t.Fatalf("a user refused only kinds the cluster does not serve is not full-read: %v", st)
	}
}

// The check is made again every minute and fails closed.
func TestARightLostToOneKindMovesTheUserOffTheSharedSnapshotAtTheNextCheck(t *testing.T) {
	e := newInvEnv(t, nil)
	fullReadFixture(e)
	e.cluster.AddUser("tok-D", testcluster.User{Name: "d", All: true})
	d, csrf := e.signIn(t, "tok-D")
	if !hasValue(pagesOf(t, e, d, csrf), clusterTypeCPU) {
		t.Fatal("setup: a full-read user does not see the cluster type")
	}
	e.cluster.AddUser("tok-D", testcluster.User{Name: "d", All: true, Forbidden: []string{"virtualmachineclusterinstancetypes"}})
	e.clock.Advance(2 * time.Minute)
	if got := pagesOf(t, e, d, csrf); hasValue(got, clusterTypeCPU) {
		t.Fatal("a user who lost the right to one kind still reads it from the shared snapshot")
	}
}

// A limited user whose VM uses an instance type they may not list sees the
// VM's vCPUs and memory as not known, never a value worked out from another
// user's read.
func TestALimitedUserWhoCannotReadTheInstanceTypeOfAVMSeesItsSizeAsNotKnown(t *testing.T) {
	e := newInvEnv(t, nil)
	fullReadFixture(e)
	admin, csrf := e.signIn(t, "tok-admin")
	if !hasValue(pagesOf(t, e, admin, csrf), clusterTypeCPU) {
		t.Fatal("setup: the full-read user does not see the size")
	}
	alice, csrf := e.signIn(t, "tok-alice") // may list team-a, not cluster-wide types
	body := pagesOf(t, e, alice, csrf)
	if hasValue(body, clusterTypeCPU) {
		t.Fatal("a size read with another user's rights reached a limited user")
	}
	d := e.get(t, "/api/v1/vms/team-a/cluster-vm", alice).json(t)
	cells := d["cells"].(map[string]any)
	for _, col := range []string{"vcpus", "memory", "vcpusConfigured", "memoryConfigured"} {
		if v, present := cells[col]; present && v != nil {
			t.Errorf("%s is %v, want not known", col, v)
		}
	}
}
