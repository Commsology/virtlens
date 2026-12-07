package tables_test

import (
	"reflect"
	"testing"

	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

func cpuCells(t *testing.T, vm string, vmi ...string) map[string]tables.Cell {
	t.Helper()
	k := kindsOf{snapshot.ResVMs: {vm}}
	if len(vmi) > 0 {
		k[snapshot.ResVMIs] = vmi
	}
	rows := rowsOf(t, "cpu", snapFrom(t, k))
	if len(rows) != 1 {
		t.Fatalf("got %d rows", len(rows))
	}
	return rows[0].Cells
}

func TestTheCPUTableDefinesTheDataModelColumnsAndShowsTheBoldOnes(t *testing.T) {
	tbl := tableOf(t, "cpu")
	if tbl.Title != "CPU" || tbl.RVSheet != "vCPU" || tbl.Needs != snapshot.ResVMs {
		t.Errorf("title %q sheet %q needs %q", tbl.Title, tbl.RVSheet, tbl.Needs)
	}
	wantKeys := []string{"vm", "namespace", "sockets", "cores", "threads", "vcpus", "vcpusConfigured", "maxSockets", "model", "dedicatedCPUs",
		"isolateEmulatorThread", "numa", "requests", "limits", "usage", "ready", "node", "console"}
	if got := columnKeys(tbl); !reflect.DeepEqual(got, wantKeys) {
		t.Errorf("columns %v, want %v (usage and ready are the metric columns)", got, wantKeys)
	}
	if got, want := visibleKeys(tbl), []string{"vm", "namespace", "sockets", "cores", "threads", "vcpus", "model", "usage", "ready"}; !reflect.DeepEqual(got, want) {
		t.Errorf("visible by default %v, want %v", got, want)
	}
	for _, c := range tbl.Columns {
		if c.Label == "" || c.Help == "" {
			t.Errorf("column %s has no label or help", c.Key)
		}
	}
	vm, _ := tbl.Column("vm")
	node, _ := tbl.Column("node")
	if vm.Type != tables.TypeLink || vm.LinkTable != "vms" || vm.LinkColumn != "name" || node.Type != tables.TypeLink || node.LinkTable != "nodes" {
		t.Errorf("vm %+v node %+v", vm, node)
	}
	for _, k := range []string{"requests", "limits"} {
		if c, _ := tbl.Column(k); c.Type != tables.TypeCores {
			t.Errorf("%s is %s, want cores", k, c.Type)
		}
	}
}

const hotVMCPU = `{"metadata":{"name":"hp","namespace":"n"},"spec":{"template":{"spec":{"domain":{"cpu":{"sockets":4,"cores":1,"threads":1,"maxSockets":8,"model":"Skylake-Server"}}}}}}`

func TestARunningVMShowsTheTopologyItRunsWithAndKeepsTheConfiguredCountApart(t *testing.T) {
	c := cpuCells(t, hotVMCPU, `{"metadata":{"name":"hp","namespace":"n"},"spec":{"domain":{"cpu":{"sockets":4,"cores":1,"threads":1,"maxSockets":8,"model":"Skylake-Server"}}},
	  "status":{"nodeName":"node-3","currentCPUTopology":{"sockets":2,"cores":1,"threads":1}}}`)
	want(t, "hp", c, map[string]tables.Cell{"vm": "hp", "namespace": "n", "sockets": int64(2), "cores": int64(1), "threads": int64(1), "vcpus": int64(2),
		"vcpusConfigured": int64(4), "maxSockets": int64(8), "model": "Skylake-Server", "node": "node-3"})
}

func TestAStoppedVMShowsItsConfiguredTopologyAndNoNode(t *testing.T) {
	c := cpuCells(t, hotVMCPU)
	want(t, "hp", c, map[string]tables.Cell{"sockets": int64(4), "cores": int64(1), "threads": int64(1), "vcpus": int64(4), "vcpusConfigured": int64(4), "node": nil})
}

func TestTopologyPartsTheClusterOmitsAreOneAndNothingIsZero(t *testing.T) {
	vm := `{"metadata":{"name":"a","namespace":"n"},"spec":{"template":{"spec":{"domain":{"cpu":{"cores":2}}}}}}`
	c := cpuCells(t, vm, `{"metadata":{"name":"a","namespace":"n"},"status":{"currentCPUTopology":{"cores":2}}}`)
	want(t, "running", c, map[string]tables.Cell{"sockets": int64(1), "cores": int64(2), "threads": int64(1), "vcpus": int64(2)})
	// A request sizes the VM but says nothing about its topology.
	req := `{"metadata":{"name":"a","namespace":"n"},"spec":{"template":{"spec":{"domain":{"resources":{"requests":{"cpu":"500m"}}}}}}}`
	want(t, "request only", cpuCells(t, req), map[string]tables.Cell{"sockets": nil, "cores": nil, "threads": nil, "vcpus": int64(1), "requests": int64(500)})
	empty := `{"metadata":{"name":"a","namespace":"n"},"spec":{"template":{"spec":{"domain":{"cpu":{}}}}}}`
	want(t, "empty cpu", cpuCells(t, empty), map[string]tables.Cell{"sockets": nil, "cores": nil, "threads": nil, "vcpus": nil})
}

func TestAVMSizedByAnInstanceTypeShowsItsVCPUsButNotATopologyUntilItRuns(t *testing.T) {
	vm := `{"metadata":{"name":"it","namespace":"n"},"spec":{"instancetype":{"name":"u1.large"},"template":{"spec":{"domain":{}}}}}`
	it := `{"metadata":{"name":"u1.large"},"spec":{"cpu":{"guest":2},"memory":{"guest":"8Gi"}}}`
	s := snapFrom(t, kindsOf{snapshot.ResVMs: {vm}, snapshot.ResClusterInstancetypes: {it}})
	want(t, "stopped", cellsOfTable(t, "cpu", s)["n/it"], map[string]tables.Cell{"vcpus": int64(2), "sockets": nil, "cores": nil, "threads": nil, "model": nil, "dedicatedCPUs": "No"})
	s = snapFrom(t, kindsOf{snapshot.ResVMs: {vm}, snapshot.ResClusterInstancetypes: {it}, snapshot.ResVMIs: {`{"metadata":{"name":"it","namespace":"n"},
	  "spec":{"domain":{"cpu":{"sockets":2,"cores":1,"threads":1,"model":"host-model"}}},"status":{"currentCPUTopology":{"sockets":2,"cores":1,"threads":1}}}`}})
	want(t, "running", cellsOfTable(t, "cpu", s)["n/it"], map[string]tables.Cell{"vcpus": int64(2), "sockets": int64(2), "cores": int64(1), "threads": int64(1), "model": "host-model"})
}

func TestTheCPUModelIsTheVMsThenTheInstancesThenTheClusterDefaultMarkedAsSuch(t *testing.T) {
	none := `{"metadata":{"name":"m","namespace":"n"},"spec":{"template":{"spec":{"domain":{"cpu":{"cores":1}}}}}}`
	const kubevirt = "kubevirts.kubevirt.io"
	withModel := `{"metadata":{"name":"kv","namespace":"openshift-cnv"},"spec":{"configuration":{"cpuModel":"Nehalem"}}}`
	without := `{"metadata":{"name":"kv","namespace":"openshift-cnv"},"spec":{"configuration":{}}}`
	for name, tc := range map[string]struct {
		k    kindsOf
		want tables.Cell
	}{
		"cluster sets one":         {kindsOf{snapshot.ResVMs: {none}, kubevirt: {withModel}}, "Nehalem (cluster default)"},
		"cluster sets none":        {kindsOf{snapshot.ResVMs: {none}, kubevirt: {without}}, "host-model (cluster default)"},
		"KubeVirt object not read": {kindsOf{snapshot.ResVMs: {none}}, nil},
	} {
		if got := cellsOfTable(t, "cpu", snapFrom(t, tc.k))["n/m"]["model"]; got != tc.want {
			t.Errorf("%s: model %#v, want %#v", name, got, tc.want)
		}
	}
	vmi := `{"metadata":{"name":"m","namespace":"n"},"spec":{"domain":{"cpu":{"cores":1,"model":"host-model"}}},"status":{"currentCPUTopology":{"cores":1}}}`
	if got := cpuCells(t, none, vmi)["model"]; got != "host-model" {
		t.Errorf("model %#v, want the running instance's, without a default marker", got)
	}
	// KubeVirt writes the model into every instance, so a running VM whose instance has none is not known:
	// the cluster default is what an instance would get, not what this one has.
	noModel := `{"metadata":{"name":"m","namespace":"n"},"spec":{"domain":{"cpu":{"cores":1}}},"status":{"currentCPUTopology":{"cores":1}}}`
	for name, inst := range map[string]string{"instance without a model": noModel, "instance without a spec": `{"metadata":{"name":"m","namespace":"n"},"status":{"currentCPUTopology":{"cores":1}}}`} {
		k := kindsOf{snapshot.ResVMs: {none}, snapshot.ResVMIs: {inst}, kubevirt: {withModel}}
		if got := cellsOfTable(t, "cpu", snapFrom(t, k))["n/m"]["model"]; got != nil {
			t.Errorf("%s: model %#v, want not known", name, got)
		}
	}
	set := `{"metadata":{"name":"m","namespace":"n"},"spec":{"template":{"spec":{"domain":{"cpu":{"cores":1,"model":"Haswell"}}}}}}`
	if got := cellsOfTable(t, "cpu", snapFrom(t, kindsOf{snapshot.ResVMs: {set}, kubevirt: {withModel}}))["n/m"]["model"]; got != "Haswell" {
		t.Errorf("model %#v", got)
	}
	// An instance type nobody could read may set the model: the cluster default would be a guess.
	typed := `{"metadata":{"name":"m","namespace":"n"},"spec":{"instancetype":{"name":"gone"},"template":{"spec":{"domain":{}}}}}`
	if got := cellsOfTable(t, "cpu", snapFrom(t, kindsOf{snapshot.ResVMs: {typed}, kubevirt: {withModel}}))["n/m"]["model"]; got != nil {
		t.Errorf("model %#v for an unreadable instance type", got)
	}
}

func TestPlacementAndPinningAreYesNoOrNotKnownWhenAnInstanceTypeThatCannotBeReadMayDecide(t *testing.T) {
	pinned := `{"metadata":{"name":"p","namespace":"n"},"spec":{"template":{"spec":{"domain":{"cpu":{"cores":4,"dedicatedCpuPlacement":true,"isolateEmulatorThread":true,"numa":{"guestMappingPassthrough":{}}},
	  "resources":{"requests":{"cpu":"4"},"limits":{"cpu":"4"}}}}}}}`
	want(t, "pinned", cpuCells(t, pinned), map[string]tables.Cell{"dedicatedCPUs": "Yes", "isolateEmulatorThread": "Yes", "numa": "Guest mapping passthrough", "requests": int64(4000), "limits": int64(4000)})
	plain := `{"metadata":{"name":"p","namespace":"n"},"spec":{"template":{"spec":{"domain":{"cpu":{"cores":4}}}}}}`
	want(t, "plain", cpuCells(t, plain), map[string]tables.Cell{"dedicatedCPUs": "No", "isolateEmulatorThread": "No", "numa": "No", "requests": nil, "limits": nil})
	typed := `{"metadata":{"name":"p","namespace":"n"},"spec":{"instancetype":{"name":"gone"},"template":{"spec":{"domain":{}}}}}`
	want(t, "unreadable instance type", cpuCells(t, typed), map[string]tables.Cell{"dedicatedCPUs": nil, "isolateEmulatorThread": nil, "numa": nil, "vcpus": nil})
	// The instance type sets placement for a VM that does not.
	it := `{"metadata":{"name":"gone"},"spec":{"cpu":{"guest":4,"dedicatedCPUPlacement":true,"isolateEmulatorThread":true,"numa":{"guestMappingPassthrough":{}}}}}`
	want(t, "instance type pins", cellsOfTable(t, "cpu", snapFrom(t, kindsOf{snapshot.ResVMs: {typed}, snapshot.ResClusterInstancetypes: {it}}))["n/p"],
		map[string]tables.Cell{"dedicatedCPUs": "Yes", "isolateEmulatorThread": "Yes", "numa": "Guest mapping passthrough"})
	// What the running instance was started with decides, whatever the VM says now.
	vmi := `{"metadata":{"name":"p","namespace":"n"},"spec":{"domain":{"cpu":{"cores":4,"dedicatedCpuPlacement":false}}},"status":{"currentCPUTopology":{"cores":4}}}`
	want(t, "running", cpuCells(t, pinned, vmi), map[string]tables.Cell{"dedicatedCPUs": "No", "isolateEmulatorThread": "No"})
}

func TestMaxSocketsAreTheVMsThenTheInstancesAndRequestsAreWholeMillicores(t *testing.T) {
	vm := `{"metadata":{"name":"a","namespace":"n"},"spec":{"template":{"spec":{"domain":{"cpu":{"cores":1},"resources":{"requests":{"cpu":"250m"},"limits":{"cpu":"1500m"}}}}}}}`
	want(t, "no max", cpuCells(t, vm), map[string]tables.Cell{"maxSockets": nil, "requests": int64(250), "limits": int64(1500)})
	vmi := `{"metadata":{"name":"a","namespace":"n"},"spec":{"domain":{"cpu":{"cores":1,"maxSockets":4},"resources":{"requests":{"cpu":"250m"}}}},"status":{"currentCPUTopology":{"cores":1}}}`
	want(t, "from the instance", cpuCells(t, vm, vmi), map[string]tables.Cell{"maxSockets": int64(4), "requests": int64(250), "limits": nil})
}

func TestEveryCPURowWithATopologyAddsUpToItsVCPUsOnEveryBundle(t *testing.T) {
	for name, path := range bundlePaths(t) {
		for id, c := range cellsOfTable(t, "cpu", loadSnap(t, path)) {
			s, ok1 := c["sockets"].(int64)
			co, ok2 := c["cores"].(int64)
			th, ok3 := c["threads"].(int64)
			v, ok4 := c["vcpus"].(int64)
			if ok1 != ok2 || ok2 != ok3 {
				t.Errorf("%s %s: topology half known: %v", name, id, c)
			}
			if ok1 && ok4 && s*co*th != v {
				t.Errorf("%s %s: %d sockets x %d cores x %d threads is not %d vCPUs", name, id, s, co, th, v)
			}
			if ok4 && v < 1 {
				t.Errorf("%s %s: vcpus %d", name, id, v)
			}
		}
	}
}
