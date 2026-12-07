package reports_test

import (
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/reports"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

const (
	idRoles    = "roles.rbac.authorization.k8s.io"
	idRBs      = "rolebindings.rbac.authorization.k8s.io"
	idCRoles   = "clusterroles.rbac.authorization.k8s.io"
	idCRBs     = "clusterrolebindings.rbac.authorization.k8s.io"
	editRules  = `[{"apiGroups":["kubevirt.io"],"resources":["virtualmachines"],"verbs":["get","list","create","update","delete"]},{"apiGroups":["subresources.kubevirt.io"],"resources":["virtualmachines/start","virtualmachineinstances/console"],"verbs":["get","update"]}]`
	viewerOnly = `[{"apiGroups":["kubevirt.io"],"resources":["virtualmachines"],"verbs":["get","list"]}]`
)

func accessSnap(t *testing.T, scope snapshot.Scope, roles, rbs, croles, crbs []string) *snapshot.Snapshot {
	t.Helper()
	if scope.Namespaces == nil && len(scope.Refusals) == 0 {
		scope.FullRead = true
	}
	return &snapshot.Snapshot{Scope: scope, TakenAt: now, Objects: map[string][]snapshot.Object{
		idRoles: parse(t, roles...), idRBs: parse(t, rbs...), idCRoles: parse(t, croles...), idCRBs: parse(t, crbs...), snapshot.ResVMs: nil,
	}}
}

func cr(name, rules string) string {
	return `{"metadata":{"name":"` + name + `"},"rules":` + rules + `}`
}

func crb(name, role, kind, subject string) string {
	return `{"metadata":{"name":"` + name + `"},"roleRef":{"kind":"ClusterRole","name":"` + role + `"},"subjects":[{"kind":"` + kind + `","name":"` + subject + `"}]}`
}

func rb(ns, name, role, kind, subject string) string {
	return `{"metadata":{"name":"` + name + `","namespace":"` + ns + `"},"roleRef":{"kind":"ClusterRole","name":"` + role + `"},"subjects":[{"kind":"` + kind + `","name":"` + subject + `"}]}`
}

func accessTable(t *testing.T) tables.Table {
	t.Helper()
	tbl, ok := tables.Get("access")
	if !ok {
		t.Fatal("no access table is registered")
	}
	return tbl
}

func TestTheAccessTableIsRegisteredWithItsColumnsAndTheKindsItNeeds(t *testing.T) {
	tbl := accessTable(t)
	var keys []string
	for _, c := range tbl.Columns {
		keys = append(keys, c.Key)
	}
	got := strings.Join(keys, ",")
	wantKeys := "namespace,subjectKind,subject,subjectNamespace,role,roleKind,grantedBy,binding,view,create,change,delete,start,stop,restart,migrate,pause,console,vnc,portforward,dataVolumes,snapshots,flags,reason,consoleLink"
	if got != wantKeys {
		t.Fatalf("columns %s\nwant    %s", got, wantKeys)
	}
	if tbl.Needs != idRBs || len(tbl.Also) != 1 || tbl.Also[0] != idCRBs {
		t.Errorf("needs %q also %v", tbl.Needs, tbl.Also)
	}
	opt := map[string]bool{}
	for _, o := range tbl.Optional {
		opt[o.Resource] = true
	}
	if !opt[idRoles] || !opt[idCRoles] {
		t.Errorf("optional %v: the roles are what the rights come from", tbl.Optional)
	}
	for _, c := range tbl.Columns {
		if c.Help == "" {
			t.Errorf("column %s has no help", c.Key)
		}
	}
}

func TestAnAccessRowIsOneSubjectOfOneBindingWithItsRights(t *testing.T) {
	s := accessSnap(t, snapshot.Scope{}, nil,
		[]string{rb("prod", "ops", "edit-role", "Group", "vm-team")},
		[]string{cr("edit-role", editRules)},
		[]string{crb("viewers", "viewer-role", "User", "alice")})
	s.Objects[idCRoles] = append(s.Objects[idCRoles], parse(t, cr("viewer-role", viewerOnly))...)
	rows := accessTable(t).Rows(s)
	if len(rows) != 2 {
		t.Fatalf("rows %+v", rows)
	}
	byID := map[string]tables.Row{}
	for _, r := range rows {
		byID[accessStr(r.Cells["subject"])] = r
	}
	team, alice := byID["vm-team"].Cells, byID["alice"].Cells
	for k, v := range map[string]any{"namespace": "prod", "subjectKind": "Group", "role": "edit-role", "roleKind": "ClusterRole", "grantedBy": "RoleBinding", "binding": "ops",
		"view": "yes", "create": "yes", "change": "yes", "delete": "yes", "start": "yes", "console": "yes", "stop": "no", "migrate": "no", "vnc": "no"} {
		if team[k] != v {
			t.Errorf("vm-team %s: %v, want %v", k, team[k], v)
		}
	}
	for k, v := range map[string]any{"namespace": "All namespaces", "grantedBy": "ClusterRoleBinding", "view": "yes", "delete": "no", "create": "no"} {
		if alice[k] != v {
			t.Errorf("alice %s: %v, want %v", k, alice[k], v)
		}
	}
	if team["reason"] != nil || team["subjectNamespace"] != nil {
		t.Errorf("a reason or subject namespace where none applies: %v", team)
	}
	if id := byID["vm-team"].ID; !strings.Contains(id, "prod") || !strings.Contains(id, "vm-team") || !strings.Contains(id, "ops") {
		t.Errorf("row id %q should say the scope, binding and subject", id)
	}
}

func TestRightsThatAreNotKnownAreEmptyCellsWithAReasonNeverNo(t *testing.T) {
	s := accessSnap(t, snapshot.Scope{Namespaces: []string{"prod"}, Refusals: []snapshot.Refusal{
		{Resource: idCRoles, Verb: "list", Role: "r"}, {Resource: idCRBs, Verb: "list", Role: "r"}}},
		nil, []string{rb("prod", "ops", "edit", "User", "alice")}, nil, nil)
	rows := accessTable(t).Rows(s)
	if len(rows) != 1 {
		t.Fatalf("rows %+v", rows)
	}
	c := rows[0].Cells
	for _, a := range []string{"view", "create", "change", "delete", "start", "stop", "restart", "migrate", "pause", "console", "vnc", "portforward", "dataVolumes", "snapshots"} {
		if c[a] != nil {
			t.Errorf("%s is %v, not known must be nil", a, c[a])
		}
	}
	if r := accessStr(c["reason"]); !strings.Contains(r, idCRoles) {
		t.Errorf("reason %q", r)
	}
}

func TestTheStateSaysWhatWasNotReadAndTheNoteSaysWhatIsNotEvaluated(t *testing.T) {
	tbl := accessTable(t)
	full := accessSnap(t, snapshot.Scope{}, nil, nil, nil, nil)
	st := tbl.State(full)
	if st.Kind != tables.StateOK {
		t.Fatalf("%+v", st)
	}
	for _, word := range []string{"admission", "impersonat", "SecurityContextConstraints", "webhook", "members of a group", "role bindings"} {
		if !strings.Contains(st.Message, word) {
			t.Errorf("the note does not say it leaves out %q: %s", word, st.Message)
		}
	}
	noCluster := accessSnap(t, snapshot.Scope{Namespaces: []string{"prod"}, Refusals: []snapshot.Refusal{{Resource: idCRBs, Verb: "list", Role: "r"}}}, nil, nil, nil, nil)
	if st := tbl.State(noCluster); st.Kind != tables.StateOK && st.Kind != tables.StatePartial || !strings.Contains(st.Message, idCRBs) {
		t.Errorf("cluster-wide bindings refused: %+v", st)
	}
	none := accessSnap(t, snapshot.Scope{Namespaces: []string{"prod"}, Refusals: []snapshot.Refusal{{Resource: idCRBs, Verb: "list", Role: "r"}, {Resource: idRBs, Namespace: "prod", Verb: "list", Role: "r"}}}, nil, nil, nil, nil)
	if st := tbl.State(none); st.Kind != tables.StateRefused {
		t.Errorf("nothing could be read: %+v", st)
	}
	unread := accessSnap(t, snapshot.Scope{}, nil, nil, nil, nil)
	unread.Unread = []string{idRBs, idCRBs, idRoles, idCRoles}
	if st := tbl.State(unread); st.Kind != tables.StateRefused || !strings.Contains(st.Message, "recording") {
		t.Errorf("a recording that never listed them: %+v", st)
	}
}

func TestANamespaceWhoseBindingsWereRefusedIsNamedInTheNote(t *testing.T) {
	s := accessSnap(t, snapshot.Scope{Namespaces: []string{"dev", "prod"}, Refusals: []snapshot.Refusal{{Resource: idRBs, Namespace: "dev", Verb: "list", Role: "r"}}},
		nil, []string{rb("prod", "ops", "edit", "User", "alice")}, nil, nil)
	msg := accessTable(t).State(s).Message
	if !strings.Contains(msg, "dev") || !strings.Contains(msg, "not known") {
		t.Errorf("the note should say the bindings of dev are not known, so no row for dev does not mean no access: %s", msg)
	}
}

func TestTheReportCountsSubjectsAndSaysWhatIsLeftOut(t *testing.T) {
	s := accessSnap(t, snapshot.Scope{}, nil,
		[]string{rb("prod", "ops", "edit-role", "Group", "vm-team")},
		[]string{cr("edit-role", editRules), cr("viewer-role", viewerOnly)},
		[]string{crb("viewers", "viewer-role", "User", "alice"), crb("also", "edit-role", "User", "bob")})
	rep, ok := reports.Build(s, "access", reports.Rates{})
	if !ok {
		t.Fatal("no access report")
	}
	if rep.ID != "access" || rep.Title == "" {
		t.Errorf("%+v", rep)
	}
	card := map[string]*int64{}
	for _, c := range rep.Summary.Cards {
		card[c.ID] = c.Value
	}
	for id, want := range map[string]int64{"subjects": 3, "delete": 2, "console": 2, "clusterwide": 2} {
		if card[id] == nil || *card[id] != want {
			t.Errorf("card %s: %v, want %d (cards %+v)", id, card[id], want, rep.Summary.Cards)
		}
	}
	text := strings.Join(rep.Sentences, " ") + strings.Join(rep.Notes, " ")
	if !strings.Contains(text, "bindings VirtLens could read") {
		t.Errorf("the report must say its answer is only what the bindings it could read allow: %s", text)
	}
}

func TestTheReportsCountsAreNotKnownWhenTheBindingsCannotBeRead(t *testing.T) {
	s := accessSnap(t, snapshot.Scope{Namespaces: []string{"prod"}, Refusals: []snapshot.Refusal{{Resource: idCRBs, Verb: "list", Role: "r"}, {Resource: idRBs, Namespace: "prod", Verb: "list", Role: "r"}}}, nil, nil, nil, nil)
	rep, _ := reports.Build(s, "access", reports.Rates{})
	for _, c := range rep.Summary.Cards {
		if c.Value != nil {
			t.Errorf("card %s is %d, not known must be nil with a reason", c.ID, *c.Value)
		}
		if c.Reason == "" {
			t.Errorf("card %s has no reason", c.ID)
		}
	}
	if rep.Scope == "" {
		t.Errorf("a limited user's report must say it covers only their namespaces")
	}
}

func TestACountThatRestsOnRolesNotReadIsNotKnownEither(t *testing.T) {
	// alice's role cannot be read, so whether she can delete is not known; the count of deleters says so.
	s := accessSnap(t, snapshot.Scope{Namespaces: []string{"prod"}, Refusals: []snapshot.Refusal{{Resource: idCRoles, Verb: "list", Role: "r"}, {Resource: idCRBs, Verb: "list", Role: "r"}}},
		nil, []string{rb("prod", "ops", "edit", "User", "alice")}, nil, nil)
	rep, _ := reports.Build(s, "access", reports.Rates{})
	for _, c := range rep.Summary.Cards {
		if c.ID == "delete" && c.Value != nil {
			t.Errorf("the count of subjects who can delete is %d though no role could be read", *c.Value)
		}
	}
}

func accessStr(c any) string { v, _ := c.(string); return v }

func TestACountIsNotKnownWhenAnyListedBindingsRoleCouldNotBeReadEvenIfTheBindingsWereAllRead(t *testing.T) {
	s := accessSnap(t, snapshot.Scope{Namespaces: []string{"prod"}, Refusals: []snapshot.Refusal{{Resource: idCRoles, Verb: "list", Role: "r"}}},
		nil, []string{rb("prod", "ops", "edit", "User", "alice")}, nil, nil)
	s.Objects[idCRBs] = nil
	rep, _ := reports.Build(s, "access", reports.Rates{})
	for _, c := range rep.Summary.Cards {
		switch c.ID {
		case "delete", "console", "subjects":
			if c.Value != nil || !strings.Contains(c.Reason, "roles that could not be read") {
				t.Errorf("card %s: %v %q", c.ID, c.Value, c.Reason)
			}
		}
	}
}

func TestTheNoteSaysSuperusersNeedNoBindingAndThatNoRowIsNotNoOne(t *testing.T) {
	msg := accessTable(t).State(accessSnap(t, snapshot.Scope{}, nil, nil, nil, nil)).Message
	for _, want := range []string{"system:masters", "without a binding", "no row", "field selector", "not shown"} {
		if !strings.Contains(msg, want) {
			t.Errorf("the note does not say %q: %s", want, msg)
		}
	}
}
