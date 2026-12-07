package health

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// AC001 reads the cluster's role bindings. The kind ids are written out.
const (
	idCRoles = "clusterroles.rbac.authorization.k8s.io"
	idCRBs   = "clusterrolebindings.rbac.authorization.k8s.io"
	idRBs    = "rolebindings.rbac.authorization.k8s.io"
)

func rbacObject(js string) snapshot.Object {
	var o snapshot.Object
	if err := json.Unmarshal([]byte(js), &o); err != nil {
		panic(err)
	}
	return o
}

// grant binds a ClusterRole with these rules to a subject cluster-wide.
func grant(role, rules, kind, subject string) func(w *world) {
	return func(w *world) {
		if !hasRole(w, role) {
			w.extra[idCRoles] = append(w.extra[idCRoles], rbacObject(`{"metadata":{"name":"`+role+`"},"rules":`+rules+`}`))
		}
		w.extra[idCRBs] = append(w.extra[idCRBs], rbacObject(`{"metadata":{"name":"`+role+`-`+subject+`"},"roleRef":{"kind":"ClusterRole","name":"`+role+`"},"subjects":[{"kind":"`+kind+`","name":"`+subject+`"}]}`))
	}
}

func grantIn(ns, role, rules, kind, subject string) func(w *world) {
	return func(w *world) {
		if !hasRole(w, role) {
			w.extra[idCRoles] = append(w.extra[idCRoles], rbacObject(`{"metadata":{"name":"`+role+`"},"rules":`+rules+`}`))
		}
		w.extra[idRBs] = append(w.extra[idRBs], rbacObject(`{"metadata":{"name":"b","namespace":"`+ns+`"},"roleRef":{"kind":"ClusterRole","name":"`+role+`"},"subjects":[{"kind":"`+kind+`","name":"`+subject+`"}]}`))
	}
}

func hasRole(w *world, name string) bool {
	for _, o := range w.extra[idCRoles] {
		if o.Str("metadata", "name") == name {
			return true
		}
	}
	return false
}

const (
	rulesDelete   = `[{"apiGroups":["kubevirt.io"],"resources":["virtualmachines"],"verbs":["get","list","delete"]}]`
	rulesConsole  = `[{"apiGroups":["subresources.kubevirt.io"],"resources":["virtualmachineinstances/console"],"verbs":["get"]}]`
	rulesView     = `[{"apiGroups":["kubevirt.io"],"resources":["virtualmachines"],"verbs":["get","list"]}]`
	rulesWildcard = `[{"apiGroups":["kubevirt.io"],"resources":["*"],"verbs":["get"]}]`
)

func noRBAC(w *world) {
	w.extra[idCRoles], w.extra[idCRBs], w.extra[idRBs] = nil, nil, nil
}

var ac001Cases = []tcase{
	{name: "a user who can delete VMs cluster-wide", id: "AC001", edit: grant("deleter", rulesDelete, "User", "alice"), findings: 1,
		in: func(t *testing.T, f []Finding) {
			sev(SevInfo)(t, f)
			said("alice", "delete VMs", "every namespace", "deleter", "system:masters", "without a binding", "no row")(t, f)
			if f[0].Object.Kind != "User" || f[0].Object.Name != "alice" || f[0].DocURL == "" {
				t.Errorf("%+v", f[0])
			}
		}},
	{name: "a group that can open a console cluster-wide", id: "AC001", edit: grant("console", rulesConsole, "Group", "vm-support"), findings: 1, in: said("vm-support", "open a console")},
	{name: "one finding for a subject bound twice", id: "AC001", edit: both(grant("deleter", rulesDelete, "User", "alice"), grant("console", rulesConsole, "User", "alice")), findings: 1,
		in: said("deleter", "console")},
	{name: "a user and a group with the same name are two subjects", id: "AC001", edit: both(grant("deleter", rulesDelete, "User", "ops"), grant("deleter", rulesDelete, "Group", "ops")), findings: 2},
	{name: "delete in one namespace is not cluster-wide", id: "AC001", edit: grantIn("prod", "deleter", rulesDelete, "User", "alice"), findings: 0},
	{name: "cluster-wide read-only access is not broad", id: "AC001", edit: grant("viewer", rulesView, "User", "alice"), findings: 0},
	{name: "a wildcard on kubevirt.io cluster-wide", id: "AC001", edit: grant("star", rulesWildcard, "User", "alice"), findings: 1, in: said("alice", "wildcard")},
	{name: "cluster-admin is a wildcard", id: "AC001", edit: grant("cluster-admin", `[{"apiGroups":["*"],"resources":["*"],"verbs":["*"]}]`, "User", "alice"), findings: 1},
	{name: "the platform's own subjects are left alone", id: "AC001", edit: both(
		grant("cluster-admin", `[{"apiGroups":["*"],"resources":["*"],"verbs":["*"]}]`, "Group", "system:masters"),
		grant("cluster-admin", `[{"apiGroups":["*"],"resources":["*"],"verbs":["*"]}]`, "User", "system:admin"),
		func(w *world) {
			w.extra[idCRBs] = append(w.extra[idCRBs], rbacObject(`{"metadata":{"name":"op"},"roleRef":{"kind":"ClusterRole","name":"cluster-admin"},"subjects":[{"kind":"ServiceAccount","name":"operator","namespace":"openshift-cnv"},{"kind":"ServiceAccount","name":"hco","namespace":"kubevirt-hyperconverged"}]}`))
		}), findings: 0},
	{name: "a service account of a customer namespace is not left alone", id: "AC001", edit: func(w *world) {
		grant("deleter", rulesDelete, "User", "x")(w)
		w.extra[idCRBs] = []snapshot.Object{rbacObject(`{"metadata":{"name":"sa"},"roleRef":{"kind":"ClusterRole","name":"deleter"},"subjects":[{"kind":"ServiceAccount","name":"robot","namespace":"prod"}]}`)}
	}, findings: 1, in: said("robot", "prod")},
	{name: "every signed-in user able to delete is a finding, though its name starts with system:", id: "AC001", edit: grant("deleter", rulesDelete, "Group", "system:authenticated"), findings: 1, in: said("every signed-in user")},
	{name: "no role bindings give nothing to report", id: "AC001", edit: noRBAC, findings: 0},
	{name: "cannot tell: cluster roles not readable", id: "AC001", edit: both(grant("deleter", rulesDelete, "User", "alice"), refuse(idCRoles)), findings: 0, notice: true},
	{name: "cannot tell: cluster role bindings not readable", id: "AC001", edit: refuse(idCRBs), findings: 0, notice: true},
}

func TestAC001ReadsClusterWideBindings(t *testing.T) {
	runT22(t, ac001Cases)
}

func TestAC001IsNotFoundForAKindTheBundleNeverCaptured(t *testing.T) {
	w := healthy()
	grant("deleter", rulesDelete, "User", "alice")(w)
	s := w.snap()
	s.Unread = []string{idCRBs}
	res := Run(s)
	for _, f := range res.Findings {
		if f.CheckID == "AC001" {
			t.Fatalf("a finding from a list that was never read: %s", f.Message)
		}
	}
	said := false
	for _, n := range res.Notices {
		if strings.Contains(n, "AC001") && strings.Contains(n, "recording") {
			said = true
		}
	}
	if !said {
		t.Errorf("no notice says the recording never listed the bindings: %v", res.Notices)
	}
}

func TestAC001IsRegisteredWithItsFieldsAndAPageToRead(t *testing.T) {
	for _, c := range Checks() {
		if c.ID != "AC001" {
			continue
		}
		if c.Title == "" || c.Kind != KindPlatform || c.Run == nil || len(c.Needs) != 2 || docURL("AC001") == "" {
			t.Errorf("%+v", c)
		}
		return
	}
	t.Error("AC001 is not registered")
}
