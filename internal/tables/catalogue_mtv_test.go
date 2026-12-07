package tables_test

import (
	"slices"
	"testing"

	"github.com/neil1taylor/virtlens/internal/tables"
)

func catMTVPlan(name, warm, vms, conds, migration string) string {
	return `{"metadata":{"name":"` + name + `","namespace":"openshift-mtv","creationTimestamp":"2026-11-01T10:00:00Z"},
	  "spec":{"warm":` + warm + `,"provider":{"source":{"name":"vcenter","namespace":"openshift-mtv"},"destination":{"name":"host","namespace":"openshift-mtv"}},"vms":[` + vms + `]},
	  "status":{"conditions":[` + conds + `]` + migration + `}}`
}

func catMTVCond(typ string) string {
	return `{"type":"` + typ + `","status":"True","category":"Advisory","message":"` + typ + ` message","lastTransitionTime":"2026-11-02T10:00:00Z"}`
}

const (
	catMTVVMOK   = `{"phase":"Completed","conditions":[{"type":"Succeeded","status":"True"}]}`
	catMTVVMFail = `{"phase":"DiskTransfer","error":{"phase":"DiskTransfer","reasons":["transfer to 10.9.8.7 failed"]},"conditions":[{"type":"Failed","status":"True"}]}`
	catMTVVMRun  = `{"phase":"DiskTransfer","conditions":[{"type":"Running","status":"True"}]}`
)

func TestEveryPlanMigrationAndProviderIsARow(t *testing.T) {
	rows := catSnap{of: map[string][]string{
		cProviders: {`{"metadata":{"name":"vcenter","namespace":"openshift-mtv"},"spec":{"type":"vsphere"},"status":{"phase":"Ready","conditions":[{"type":"ConnectionTestSucceeded","status":"True","category":"Required","message":"Connection test, succeeded."}]}}`,
			`{"metadata":{"name":"host","namespace":"openshift-mtv"},"spec":{"type":"openshift"},"status":{"phase":"Ready"}}`,
			`{"metadata":{"name":"broken","namespace":"openshift-mtv"},"spec":{"type":"ovirt"},"status":{"phase":"ConnectionFailed","conditions":[{"type":"ConnectionFailed","status":"True","category":"Critical","message":"dial tcp 10.1.1.1:443: refused"}]}}`},
		cPlans: {
			catMTVPlan("wave-1", "true", `{},{},{}`, catMTVCond("Succeeded"), `,"migration":{"started":"2026-11-02T10:00:00Z","completed":"2026-11-02T11:00:00Z","vms":[`+catMTVVMOK+`,`+catMTVVMOK+`,`+catMTVVMFail+`]}`),
			catMTVPlan("wave-2", "false", `{},{}`, catMTVCond("Ready"), ""),
			catMTVPlan("wave-3", "false", `{}`, catMTVCond("Executing"), `,"migration":{"started":"2026-11-03T10:00:00Z","vms":[`+catMTVVMRun+`]}`),
			catMTVPlan("wave-4", "false", `{}`, catMTVCond("Failed"), `,"migration":{"started":"2026-11-04T10:00:00Z","completed":"2026-11-04T10:30:00Z","vms":[`+catMTVVMFail+`]}`),
			catMTVPlan("wave-5", "false", `{}`, catMTVCond("Canceled"), ""),
			catMTVPlan("wave-6", "false", `{}`, `{"type":"VMNotFound","status":"True","category":"Critical","message":"VM vm-1 not found"}`, ""),
		},
		cRuns: {`{"metadata":{"name":"wave-1-abc","namespace":"openshift-mtv","creationTimestamp":"2026-11-02T09:59:00Z"},"spec":{"plan":{"name":"wave-1","namespace":"openshift-mtv"}},
		  "status":{"started":"2026-11-02T10:00:00Z","completed":"2026-11-02T11:00:00Z","conditions":[` + catMTVCond("Failed") + `],"vms":[` + catMTVVMOK + `,` + catMTVVMFail + `]}}`,
			`{"metadata":{"name":"wave-1-def","namespace":"openshift-mtv"},"spec":{"plan":{"name":"wave-1","namespace":"openshift-mtv"}}}`},
	}}.rows(t, "mtv")
	catWant(t, "mtv", rows, map[string]map[string]tables.Cell{
		// Two of three VMs succeeded, one failed, and the table points at the console: the reasons are not stored.
		"Plan/openshift-mtv/wave-1": {"name": "wave-1", "kind": "Plan", "namespace": "openshift-mtv", "source": "vcenter", "target": "host", "sourceType": "vsphere", "vmCount": int64(3),
			"phase": "Succeeded", "started": "2026-11-02T10:00:00Z", "completed": "2026-11-02T11:00:00Z", "warm": "Yes", "succeeded": int64(2), "failed": int64(1), "migrations": int64(2),
			"message": "see the MTV plan in the console for details", "plan": nil},
		// A plan never run: no VM has an outcome yet, which is not 0 succeeded and 0 failed.
		"Plan/openshift-mtv/wave-2": {"phase": "Ready", "vmCount": int64(2), "warm": "No", "started": nil, "completed": nil, "succeeded": nil, "failed": nil, "migrations": int64(0), "message": nil},
		"Plan/openshift-mtv/wave-3": {"phase": "Running", "succeeded": int64(0), "failed": int64(0), "completed": nil},
		"Plan/openshift-mtv/wave-4": {"phase": "Failed", "failed": int64(1)},
		"Plan/openshift-mtv/wave-5": {"phase": "Canceled"},
		// A critical condition with nothing else true: not ready, and the message says why.
		"Plan/openshift-mtv/wave-6": {"phase": "Not ready", "message": "see the MTV plan in the console for details"},
		"Migration/openshift-mtv/wave-1-abc": {"name": "wave-1-abc", "kind": "Migration", "plan": "wave-1", "source": "vcenter", "target": "host", "sourceType": "vsphere", "vmCount": int64(2),
			"phase": "Failed", "started": "2026-11-02T10:00:00Z", "completed": "2026-11-02T11:00:00Z", "succeeded": int64(1), "failed": int64(1), "warm": "Yes", "migrations": nil},
		"Migration/openshift-mtv/wave-1-def": {"plan": "wave-1", "phase": nil, "vmCount": nil, "succeeded": nil, "failed": nil},
		"Provider/openshift-mtv/vcenter":     {"name": "vcenter", "kind": "Provider", "sourceType": "vsphere", "phase": "Ready", "vmCount": nil, "conditions": "ConnectionTestSucceeded=True", "message": nil, "warm": nil},
		"Provider/openshift-mtv/broken":      {"sourceType": "ovirt", "phase": "ConnectionFailed", "message": "see the MTV plan in the console for details"},
	})
}

func TestAPlanWhoseProvidersWereNotReadHasNoSourceType(t *testing.T) {
	s := catSnap{of: map[string][]string{cPlans: {catMTVPlan("p", "false", `{}`, catMTVCond("Ready"), "")}}, missing: []string{cProviders, cRuns}}
	rows := s.rows(t, "mtv")
	catWant(t, "mtv", rows, map[string]map[string]tables.Cell{"Plan/openshift-mtv/p": {"source": "vcenter", "sourceType": nil, "migrations": nil}})
}

func TestTheMTVTableIsNotInstalledOnlyWhenNoneOfItsKindsIsServed(t *testing.T) {
	if st := (catSnap{missing: []string{cPlans, cRuns, cProviders}}).state(t, "mtv"); st.Kind != tables.StateNotInstalled {
		t.Errorf("%+v", st)
	}
	if st := (catSnap{missing: []string{cRuns}}).state(t, "mtv"); st.Kind != tables.StateOK || st.Message == "" {
		t.Errorf("%+v", st)
	}
	limited := catSnap{scope: refusedAll(cPlans, cRuns, cProviders)}
	if st := limited.state(t, "mtv"); st.Kind != tables.StateRefused {
		t.Errorf("%+v", st)
	}
}

func TestTheMTVTableDefinesItsColumns(t *testing.T) {
	want := []string{"name", "kind", "namespace", "plan", "source", "target", "sourceType", "vmCount", "phase", "started", "completed", "warm", "succeeded", "failed", "migrations", "message", "conditions", "console"}
	if got := catColumns(t, "mtv"); !slices.Equal(got, want) {
		t.Errorf("columns %v, want %v", got, want)
	}
	if catTable(t, "mtv").Needs != cPlans || !slices.Equal(catTable(t, "mtv").Also, []string{cRuns, cProviders}) {
		t.Errorf("reads %q and %v", catTable(t, "mtv").Needs, catTable(t, "mtv").Also)
	}
}
