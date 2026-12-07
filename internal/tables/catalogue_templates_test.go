package tables_test

import (
	"slices"
	"testing"

	"github.com/neil1taylor/virtlens/internal/tables"
)

const (
	tplRHEL = `{"metadata":{"name":"rhel9-server-small","namespace":"openshift","creationTimestamp":"2026-10-01T10:00:00Z",
	  "labels":{"os.template.kubevirt.io/rhel9.6":"true","workload.template.kubevirt.io/server":"true","flavor.template.kubevirt.io/small":"true","template.kubevirt.io/type":"base"},
	  "annotations":{"name.os.template.kubevirt.io/rhel9.6":"Red Hat Enterprise Linux 9.0 or higher"}},
	 "parameters":[{"name":"NAME"},{"name":"MEMORY","value":"4Gi"}],
	 "objects":[{"kind":"VirtualMachine","spec":{"template":{"spec":{"domain":{"cpu":{"sockets":1,"cores":2,"threads":1},"memory":{"guest":"${MEMORY}"}}}}}}]}`
	tplOld = `{"metadata":{"name":"centos7-server-tiny","namespace":"openshift","labels":{"os.template.kubevirt.io/centos7.0":"true","template.kubevirt.io/type":"base"},
	  "annotations":{"template.kubevirt.io/deprecated":"true"}},
	 "objects":[{"kind":"VirtualMachine","spec":{"template":{"spec":{"domain":{"cpu":{"cores":1},"memory":{"guest":"2Gi"}}}}}}]}`
	tplUser = `{"metadata":{"name":"payroll-base","namespace":"prod","labels":{"template.kubevirt.io/type":"vm"}},"objects":[]}`
)

func TestEveryVMTemplateIsARowWithItsSizeOsWorkloadAndFlavor(t *testing.T) {
	rows := catSnap{of: map[string][]string{cTemplates: {tplRHEL, tplOld, tplUser}}}.rows(t, "templates")
	catWant(t, "templates", rows, map[string]map[string]tables.Cell{
		// 1 socket x 2 cores x 1 thread; the memory is a parameter with a default, 4Gi.
		"Template/openshift/rhel9-server-small": {"name": "rhel9-server-small", "kind": "Template", "namespace": "openshift", "vcpus": int64(2), "memory": gi(4),
			"os": "Red Hat Enterprise Linux 9.0 or higher", "workload": "server", "flavor": "small", "deprecated": "No", "created": "2026-10-01T10:00:00Z"},
		// No name annotation: the OS is the label's id. A deprecated template says so.
		"Template/openshift/centos7-server-tiny": {"vcpus": int64(1), "memory": gi(2), "os": "centos7.0", "workload": nil, "flavor": nil, "deprecated": "Yes"},
		// A VM template of a user's own, with no VM in it: its size is not known, not zero.
		"Template/prod/payroll-base": {"kind": "Template", "namespace": "prod", "vcpus": nil, "memory": nil, "os": nil, "deprecated": "No"},
	})
}

func TestInstanceTypesAndPreferencesAreRowsOfTheSameTable(t *testing.T) {
	rows := catSnap{of: map[string][]string{
		cClusterITs: {`{"metadata":{"name":"u1.medium","creationTimestamp":"2026-09-01T10:00:00Z","labels":{"instancetype.kubevirt.io/class":"general.purpose","instancetype.kubevirt.io/size":"medium"}},
		  "spec":{"cpu":{"guest":1},"memory":{"guest":"4Gi"}}}`, `{"metadata":{"name":"old.small","annotations":{"instancetype.kubevirt.io/deprecated":"true"}},"spec":{"cpu":{"guest":2},"memory":{"guest":"2Gi"}}}`},
		cITs:   {`{"metadata":{"name":"small-custom","namespace":"dev"},"spec":{"cpu":{"guest":2},"memory":{"guest":"2Gi"}}}`},
		cPrefs: {`{"metadata":{"name":"mine","namespace":"dev"}}`},
		cClusterPref: {`{"metadata":{"name":"windows.2k22","labels":{"instancetype.kubevirt.io/os-type":"windows"}}}`,
			`{"metadata":{"name":"rhel.9"}}`},
	}}.rows(t, "templates")
	catWant(t, "templates", rows, map[string]map[string]tables.Cell{
		"ClusterInstanceType/u1.medium":  {"name": "u1.medium", "kind": "Cluster instance type", "namespace": nil, "vcpus": int64(1), "memory": gi(4), "workload": "general.purpose", "flavor": "medium", "os": nil, "deprecated": "No"},
		"ClusterInstanceType/old.small":  {"deprecated": "Yes", "vcpus": int64(2), "memory": gi(2)},
		"InstanceType/dev/small-custom":  {"kind": "Instance type", "namespace": "dev", "vcpus": int64(2), "memory": gi(2)},
		"Preference/dev/mine":            {"kind": "Preference", "namespace": "dev", "vcpus": nil, "memory": nil, "os": nil},
		"ClusterPreference/windows.2k22": {"kind": "Cluster preference", "namespace": nil, "os": "windows", "vcpus": nil, "memory": nil},
		"ClusterPreference/rhel.9":       {"os": nil},
	})
}

func TestUsedByCountsEachVMOncePerObjectItNames(t *testing.T) {
	vm := func(ns, name, labels, spec string) string {
		return `{"metadata":{"name":"` + name + `","namespace":"` + ns + `","labels":{` + labels + `}},"spec":{` + spec + `}}`
	}
	tpl := func(name, ns string) string {
		return `"vm.kubevirt.io/template":"` + name + `","vm.kubevirt.io/template.namespace":"` + ns + `"`
	}
	s := catSnap{of: map[string][]string{
		cTemplates:   {tplRHEL, tplUser},
		cClusterITs:  {`{"metadata":{"name":"u1.medium"},"spec":{"cpu":{"guest":1},"memory":{"guest":"4Gi"}}}`},
		cITs:         {`{"metadata":{"name":"small-custom","namespace":"dev"},"spec":{}}`, `{"metadata":{"name":"small-custom","namespace":"data"},"spec":{}}`},
		cClusterPref: {`{"metadata":{"name":"rhel.9"}}`},
		cPrefs:       {`{"metadata":{"name":"rhel.9","namespace":"dev"}}`},
		idVMs: {
			vm("prod", "a", tpl("payroll-base", "prod"), `"instancetype":{"name":"u1.medium"},"preference":{"name":"rhel.9"}`),
			vm("prod", "b", tpl("rhel9-server-small", "openshift"), `"instancetype":{"name":"u1.medium","kind":"VirtualMachineClusterInstancetype"}`),
			vm("dev", "c", tpl("rhel9-server-small", "openshift"), `"instancetype":{"name":"small-custom","kind":"VirtualMachineInstancetype"},"preference":{"name":"rhel.9","kind":"VirtualMachinePreference"}`),
			// The same template name in another namespace is another template.
			vm("dev", "d", tpl("payroll-base", "dev"), ``),
			// No kind means a cluster-wide one, and there is none of that name.
			vm("dev", "e", ``, `"instancetype":{"name":"small-custom"}`),
		},
	}}
	rows := s.rows(t, "templates")
	catWant(t, "templates", rows, map[string]map[string]tables.Cell{
		"Template/openshift/rhel9-server-small": {"usedBy": int64(2)}, "Template/prod/payroll-base": {"usedBy": int64(1)},
		"ClusterInstanceType/u1.medium": {"usedBy": int64(2)}, "InstanceType/dev/small-custom": {"usedBy": int64(1)}, "InstanceType/data/small-custom": {"usedBy": int64(0)},
		"ClusterPreference/rhel.9": {"usedBy": int64(1)}, "Preference/dev/rhel.9": {"usedBy": int64(1)},
	})
	// A user who cannot read every VM does not know the count; it is not 0.
	limited := s
	limited.scope.Namespaces = []string{"dev"}
	catWant(t, "templates", limited.rows(t, "templates"), map[string]map[string]tables.Cell{"Template/openshift/rhel9-server-small": {"usedBy": nil}, "ClusterInstanceType/u1.medium": {"usedBy": nil}})
	// With KubeVirt not installed nothing uses them.
	none := s
	none.missing = []string{idVMs}
	none.of = map[string][]string{cTemplates: {tplRHEL}}
	catWant(t, "templates", none.rows(t, "templates"), map[string]map[string]tables.Cell{"Template/openshift/rhel9-server-small": {"usedBy": int64(0)}})
}

func TestTheTemplatesTableIsNotInstalledOnlyWhenNoneOfItsKindsIsServed(t *testing.T) {
	all := []string{cTemplates, cITs, cClusterITs, cPrefs, cClusterPref}
	if st := (catSnap{missing: all}).state(t, "templates"); st.Kind != tables.StateNotInstalled {
		t.Errorf("all five missing: %+v", st)
	}
	st := catSnap{missing: []string{cTemplates}}.state(t, "templates")
	if st.Kind != tables.StateOK || st.Message == "" {
		t.Errorf("only templates missing (a cluster without the SSP operator): %+v, want rows of the others and a note", st)
	}
}

func TestTheTemplatesTableDefinesItsColumns(t *testing.T) {
	want := []string{"name", "kind", "namespace", "vcpus", "memory", "os", "workload", "flavor", "usedBy", "deprecated", "created", "console"}
	if got := catColumns(t, "templates"); !slices.Equal(got, want) {
		t.Errorf("columns %v, want %v", got, want)
	}
	tbl := catTable(t, "templates")
	if tbl.RVSheet != "vTemplate" || tbl.Title != "Templates and instance types" {
		t.Errorf("%q %q", tbl.RVSheet, tbl.Title)
	}
	for _, k := range []string{"vcpus", "usedBy"} {
		if c, _ := tbl.Column(k); c.Type != tables.TypeInt || c.Filter != tables.FilterRange {
			t.Errorf("%s: %+v", k, c)
		}
	}
	if c, _ := tbl.Column("memory"); c.Type != tables.TypeBytes {
		t.Errorf("memory: %+v", c)
	}
}
