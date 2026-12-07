package tables_test

import (
	"strconv"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

func nodesTable(t *testing.T) tables.Table {
	t.Helper()
	tbl, ok := tables.Get("nodes")
	if !ok {
		t.Fatal("nodes table is not registered")
	}
	return tbl
}

type nodeSnap struct {
	nodes, vmis, pods []string
	scope             snapshot.Scope
	missing           []string
}

func (n nodeSnap) rows(t *testing.T) []tables.Row {
	t.Helper()
	s := &snapshot.Snapshot{Scope: n.scope, Missing: n.missing, Objects: map[string][]snapshot.Object{
		snapshot.ResNodes: objs(t, n.nodes...), snapshot.ResVMIs: objs(t, n.vmis...), snapshot.ResPods: objs(t, n.pods...),
	}}
	return nodesTable(t).Rows(s)
}

func (n nodeSnap) cells(t *testing.T) map[string]tables.Cell {
	t.Helper()
	rows := n.rows(t)
	if len(rows) != 1 {
		t.Fatalf("got %d rows", len(rows))
	}
	return rows[0].Cells
}

var fullRead = snapshot.Scope{FullRead: true}

// A bare metal worker as a ROVS cluster on IBM Cloud VPC shows it: named by its
// address, 96 logical processors, 95.5 allocatable.
const rovsNode = `{"metadata":{"name":"10.243.64.5","labels":{
 "node-role.kubernetes.io/worker":"","node.openshift.io/os_id":"rhcos",
 "node.kubernetes.io/instance-type":"bx2d-metal-96x384","topology.kubernetes.io/zone":"eu-de-2","topology.kubernetes.io/region":"eu-de",
 "kubevirt.io/schedulable":"true","feature.node.kubernetes.io/cpu-hardware_multithreading":"true",
 "cpu-model.node.kubevirt.io/Cascadelake-Server-noTSX":"true","host-model-cpu.node.kubevirt.io/Cascadelake-Server-noTSX":"true"}},
 "spec":{"providerID":"ibm://x///y/z","taints":[{"key":"dedicated","value":"virt","effect":"NoSchedule"}]},
 "status":{"capacity":{"cpu":"96","memory":"394240000Ki"},"allocatable":{"cpu":"95500m","memory":"376Gi"},
  "conditions":[{"type":"MemoryPressure","status":"False"},{"type":"DiskPressure","status":"False"},{"type":"PIDPressure","status":"False"},{"type":"Ready","status":"True"}],
  "nodeInfo":{"kubeletVersion":"v1.34.2+abc","osImage":"Red Hat Enterprise Linux CoreOS 9.6.20260101-0","kernelVersion":"5.14.0-570.el9.x86_64"}}}`

func vmiOn(node, phase, status string) string {
	return `{"metadata":{"name":"v","namespace":"n"},"status":{"nodeName":"` + node + `","phase":"` + phase + `",` + status + `}}`
}

func running(node string, sockets, cores int, mem string) string {
	return vmiOn(node, "Running", `"currentCPUTopology":{"sockets":`+itoa(sockets)+`,"cores":`+itoa(cores)+`,"threads":1},"memory":{"guestCurrent":"`+mem+`"}`)
}

func itoa(n int) string { return strconv.Itoa(n) }

func handlerPod(node, ready string) string {
	return `{"metadata":{"name":"virt-handler-x","namespace":"openshift-cnv","labels":{"kubevirt.io":"virt-handler"}},"spec":{"nodeName":"` + node + `"},"status":{"phase":"Running","conditions":[{"type":"Ready","status":"` + ready + `"}]}}`
}

func TestNodesTableColumnsAreTheDataModelsWithTheCPUAndMemoryUsed(t *testing.T) {
	tbl := nodesTable(t)
	var keys, defaults []string
	for _, c := range tbl.Columns {
		keys = append(keys, c.Key)
		if c.Default {
			defaults = append(defaults, c.Key)
		}
		if c.Label == "" {
			t.Errorf("column %s has no label", c.Key)
		}
	}
	wantKeys := "name roles status cpuCapacity cpuAllocatable sockets cores memCapacity memAllocatable vmCount vcpuAllocated cpuOvercommit memAllocated memOvercommit cpuUsage memUsage schedulableForVMs taints kubeletVersion osImage kernel zone instanceType cpuModel virtHandler findings findingsPartial conditions console"
	if got := strings.Join(keys, " "); got != wantKeys {
		t.Fatalf("columns\n got %s\nwant %s", got, wantKeys)
	}
	wantDefaults := "name roles status cpuCapacity cores memCapacity vmCount vcpuAllocated cpuOvercommit memOvercommit cpuUsage memUsage findings"
	if got := strings.Join(defaults, " "); got != wantDefaults {
		t.Fatalf("default columns\n got %s\nwant %s (the bold ones in data-model.md)", got, wantDefaults)
	}
	for _, metric := range []string{"contention", "bootTime", "uptime"} {
		if _, ok := tbl.Column(metric); ok {
			t.Errorf("%s needs a metric T14 does not read (M13, M14); an empty column is not added", metric)
		}
	}
	if tbl.RVSheet != "vHost" || tbl.Needs != snapshot.ResNodes {
		t.Errorf("sheet %q needs %q", tbl.RVSheet, tbl.Needs)
	}
	if c, _ := tbl.Column("name"); c.Filter != tables.FilterText {
		t.Errorf("name must be filterable with eq so a link can open one node: %v", c.Filter)
	}
}

func TestARealisticROVSNodeFillsEveryColumn(t *testing.T) {
	c := nodeSnap{
		nodes: []string{rovsNode}, pods: []string{handlerPod("10.243.64.5", "True")}, scope: fullRead,
		vmis: []string{running("10.243.64.5", 1, 4, "16Gi"), running("10.243.64.5", 2, 4, "64Gi"), running("10.243.64.6", 1, 8, "8Gi")},
	}.cells(t)
	want := map[string]tables.Cell{
		"name": "10.243.64.5", "roles": "worker", "status": "Ready",
		"cpuCapacity": int64(96000), "cpuAllocatable": int64(95500),
		"sockets": nil, "cores": int64(48),
		"memCapacity": int64(394240000) * 1024, "memAllocatable": int64(376) << 30,
		"vmCount": int64(2), "vcpuAllocated": int64(12),
		"memAllocated":      int64(80) << 30,
		"schedulableForVMs": "Yes", "taints": "dedicated=virt:NoSchedule",
		"kubeletVersion": "v1.34.2+abc", "osImage": "Red Hat Enterprise Linux CoreOS 9.6.20260101-0", "kernel": "5.14.0-570.el9.x86_64",
		"zone": "eu-de-2", "instanceType": "bx2d-metal-96x384", "cpuModel": "Cascadelake-Server-noTSX",
		"virtHandler": "Ready", "conditions": "none",
	}
	for k, w := range want {
		if c[k] != w {
			t.Errorf("%s = %#v, want %#v", k, c[k], w)
		}
	}
	// 12 vCPUs over 95.5 allocatable cores = 0.1256...; 80 GiB over 376 GiB = 0.2127...
	if c["cpuOvercommit"] != int64(13) || c["memOvercommit"] != int64(21) {
		t.Errorf("overcommit cpu %v mem %v, want hundredths 13 and 21", c["cpuOvercommit"], c["memOvercommit"])
	}
}

func TestATaintWithAnEmptyValueShowsNoEqualsSign(t *testing.T) {
	node := func(taints string) nodeSnap {
		return nodeSnap{scope: fullRead, nodes: []string{`{"metadata":{"name":"n"},"spec":{"taints":` + taints + `}}`}}
	}
	for taints, want := range map[string]string{
		`[{"key":"node-role.kubernetes.io/master","effect":"NoSchedule"}]`:                        "node-role.kubernetes.io/master:NoSchedule",
		`[{"key":"a","value":"","effect":"NoExecute"}]`:                                           "a:NoExecute",
		`[{"key":"b","value":"v","effect":"NoSchedule"},{"key":"a","effect":"PreferNoSchedule"}]`: "a:PreferNoSchedule, b=v:NoSchedule",
		`[]`: "none",
	} {
		got := node(taints).cells(t)["taints"]
		if got != want {
			t.Errorf("%s -> %q, want %q", taints, got, want)
		}
		if s, _ := got.(string); strings.Contains(s, "=:") || strings.Contains(s, "=,") || strings.HasSuffix(s, "=") {
			t.Errorf("stray = in %q", s)
		}
	}
	if got := (nodeSnap{scope: fullRead, nodes: []string{`{"metadata":{"name":"n"}}`}}).cells(t)["taints"]; got != "none" {
		t.Errorf("a node with no spec.taints shows %q, want none", got)
	}
}

// The edge bundle's hand calculation, in miniature: a node with 7.5 allocatable
// cores and 30 GiB; 24 running vCPUs and 14 GiB.
func TestOvercommitIsRunningVCPUsOverAllocatableCoresAndMemoryOverAllocatableMemory(t *testing.T) {
	node := `{"metadata":{"name":"n1"},"status":{"capacity":{"cpu":"8","memory":"32Gi"},"allocatable":{"cpu":"7500m","memory":"30Gi"}}}`
	c := nodeSnap{scope: fullRead, nodes: []string{node},
		vmis: []string{running("n1", 1, 4, "2Gi"), running("n1", 2, 4, "4Gi"), running("n1", 1, 12, "8Gi")}}.cells(t)
	if c["vcpuAllocated"] != int64(24) || c["cpuOvercommit"] != int64(320) {
		t.Errorf("24 / 7.5 = 3.2: vcpus %v overcommit %v", c["vcpuAllocated"], c["cpuOvercommit"])
	}
	if c["memAllocated"] != int64(14)<<30 || c["memOvercommit"] != int64(47) {
		t.Errorf("14 / 30 = 0.4667 -> 0.47: memory %v overcommit %v", c["memAllocated"], c["memOvercommit"])
	}
	// Capacity does not enter into it: 24 / 8 would be 3.0.
	if c["cpuOvercommit"] == int64(300) {
		t.Error("overcommit used capacity instead of allocatable")
	}
}

func TestOvercommitRoundsToTheNearestHundredth(t *testing.T) {
	node := `{"metadata":{"name":"n1"},"status":{"allocatable":{"cpu":"3","memory":"3Gi"}}}`
	for vcpus, want := range map[int]int64{10: 333, 2: 67, 1: 33, 0: 0} {
		vmis := []string{}
		if vcpus > 0 {
			vmis = append(vmis, running("n1", 1, vcpus, "1Gi"))
		}
		c := nodeSnap{scope: fullRead, nodes: []string{node}, vmis: vmis}.cells(t)
		if c["cpuOvercommit"] != want {
			t.Errorf("%d vCPUs over 3 cores = %v, want %d", vcpus, c["cpuOvercommit"], want)
		}
	}
}

func TestOnlyInstancesOnThisNodeThatAreNotFinishedAreCounted(t *testing.T) {
	node := `{"metadata":{"name":"n1"},"status":{"allocatable":{"cpu":"10","memory":"10Gi"}}}`
	top := `"currentCPUTopology":{"sockets":1,"cores":2,"threads":1},"memory":{"guestCurrent":"1Gi"}`
	c := nodeSnap{scope: fullRead, nodes: []string{node}, vmis: []string{
		vmiOn("n1", "Running", top), vmiOn("n1", "Scheduled", top),
		vmiOn("n1", "Succeeded", top), vmiOn("n1", "Failed", top), vmiOn("n2", "Running", top),
		`{"metadata":{"name":"unscheduled","namespace":"n"},"status":{"phase":"Scheduling"}}`,
	}}.cells(t)
	if c["vmCount"] != int64(2) || c["vcpuAllocated"] != int64(4) || c["memAllocated"] != int64(2)<<30 {
		t.Errorf("count %v vcpus %v memory %v, want 2, 4 and 2 GiB", c["vmCount"], c["vcpuAllocated"], c["memAllocated"])
	}
}

func TestANodeWithNoInstancesHasZeroNotUnknown(t *testing.T) {
	c := nodeSnap{scope: fullRead, nodes: []string{`{"metadata":{"name":"n1"},"status":{"allocatable":{"cpu":"4","memory":"4Gi"}}}`}}.cells(t)
	if c["vmCount"] != int64(0) || c["vcpuAllocated"] != int64(0) || c["cpuOvercommit"] != int64(0) || c["memAllocated"] != int64(0) {
		t.Errorf("%v: the instances were read and there are none on the node", c)
	}
}

func TestAnInstanceWhoseSizeIsNotKnownMakesTheSumsUnknownNotUnderstated(t *testing.T) {
	node := `{"metadata":{"name":"n1"},"status":{"allocatable":{"cpu":"4","memory":"4Gi"}}}`
	c := nodeSnap{scope: fullRead, nodes: []string{node}, vmis: []string{running("n1", 1, 2, "1Gi"), vmiOn("n1", "Running", `"x":1`)}}.cells(t)
	if c["vmCount"] != int64(2) {
		t.Errorf("count %v", c["vmCount"])
	}
	for _, k := range []string{"vcpuAllocated", "cpuOvercommit", "memAllocated", "memOvercommit"} {
		if c[k] != nil {
			t.Errorf("%s = %v, want not known: one instance has no size, so a sum would understate the load", k, c[k])
		}
	}
}

func TestAnInstanceWithoutAnObservedTopologyFallsBackToItsSpec(t *testing.T) {
	node := `{"metadata":{"name":"n1"},"status":{"allocatable":{"cpu":"4","memory":"4Gi"}}}`
	vmi := `{"metadata":{"name":"v","namespace":"n"},"spec":{"domain":{"cpu":{"sockets":1,"cores":2,"threads":2},"memory":{"guest":"2Gi"}}},"status":{"nodeName":"n1","phase":"Scheduled"}}`
	c := nodeSnap{scope: fullRead, nodes: []string{node}, vmis: []string{vmi}}.cells(t)
	if c["vcpuAllocated"] != int64(4) || c["memAllocated"] != int64(2)<<30 {
		t.Errorf("vcpus %v memory %v", c["vcpuAllocated"], c["memAllocated"])
	}
}

func TestWithoutAReadOfEveryInstanceTheLoadColumnsAreNotKnown(t *testing.T) {
	node := `{"metadata":{"name":"n1"},"status":{"allocatable":{"cpu":"4","memory":"4Gi"}}}`
	vmis := []string{running("n1", 1, 2, "1Gi")}
	for name, n := range map[string]nodeSnap{
		"limited user":      {nodes: []string{node}, vmis: vmis, scope: snapshot.Scope{Namespaces: []string{"a"}}},
		"instances refused": {nodes: []string{node}, scope: snapshot.Scope{FullRead: true, Refusals: []snapshot.Refusal{{Resource: snapshot.ResVMIs, Verb: "list"}}}},
	} {
		c := n.cells(t)
		for _, k := range []string{"vmCount", "vcpuAllocated", "cpuOvercommit", "memAllocated", "memOvercommit"} {
			if c[k] != nil {
				t.Errorf("%s: %s = %v, want not known (the load on a node is the load of every namespace)", name, k, c[k])
			}
		}
		if c["cpuAllocatable"] != int64(4000) {
			t.Errorf("%s: allocatable must still show: %v", name, c["cpuAllocatable"])
		}
	}
	missing := nodeSnap{nodes: []string{node}, scope: fullRead, missing: []string{snapshot.ResVMIs}}.cells(t)
	if missing["vmCount"] != int64(0) {
		t.Errorf("KubeVirt is not installed, so there are no VMs on the node: %v", missing["vmCount"])
	}
}

func TestOvercommitIsNotKnownWithoutAllocatable(t *testing.T) {
	c := nodeSnap{scope: fullRead, nodes: []string{`{"metadata":{"name":"n1"}}`}, vmis: []string{running("n1", 1, 2, "1Gi")}}.cells(t)
	for _, k := range []string{"cpuCapacity", "cpuAllocatable", "memCapacity", "memAllocatable", "cpuOvercommit", "memOvercommit"} {
		if c[k] != nil {
			t.Errorf("%s = %v, want not known", k, c[k])
		}
	}
	if c["vcpuAllocated"] != int64(2) {
		t.Errorf("vcpuAllocated %v is a fact without allocatable", c["vcpuAllocated"])
	}
}

func TestStatusIsTheReadyConditionAndCordonedFromSpec(t *testing.T) {
	node := func(ready, spec string) string {
		conds := `[]`
		if ready != "" {
			conds = `[{"type":"Ready","status":"` + ready + `"}]`
		}
		return `{"metadata":{"name":"n"},"spec":{` + spec + `},"status":{"conditions":` + conds + `}}`
	}
	for _, tc := range []struct {
		ready, spec string
		want        tables.Cell
	}{
		{"True", "", "Ready"}, {"True", `"unschedulable":true`, "Ready, cordoned"},
		{"False", "", "Not ready"}, {"False", `"unschedulable":true`, "Not ready, cordoned"},
		{"Unknown", "", "Unknown"}, {"Unknown", `"unschedulable":true`, "Unknown, cordoned"},
		{"", "", nil}, {"", `"unschedulable":true`, nil},
	} {
		if got := (nodeSnap{scope: fullRead, nodes: []string{node(tc.ready, tc.spec)}}).cells(t)["status"]; got != tc.want {
			t.Errorf("Ready=%q %s -> %#v, want %#v", tc.ready, tc.spec, got, tc.want)
		}
	}
}

func TestRolesComeFromTheRoleLabelsAndNoRoleIsSaidSo(t *testing.T) {
	node := func(labels string) nodeSnap {
		return nodeSnap{scope: fullRead, nodes: []string{`{"metadata":{"name":"n","labels":{` + labels + `}}}`}}
	}
	for labels, want := range map[string]string{
		`"node-role.kubernetes.io/worker":""`: "worker",
		`"node-role.kubernetes.io/master":"","node-role.kubernetes.io/control-plane":"","node-role.kubernetes.io/worker":""`: "control-plane, master, worker",
		`"kubernetes.io/os":"linux"`: "none",
	} {
		if got := node(labels).cells(t)["roles"]; got != want {
			t.Errorf("%s -> %q, want %q", labels, got, want)
		}
	}
}

func TestVirtHandlerIsReadyNotReadyMissingOrNotKnown(t *testing.T) {
	node := `{"metadata":{"name":"n1"}}`
	handler := func(n nodeSnap) tables.Cell { return n.cells(t)["virtHandler"] }
	for name, tc := range map[string]struct {
		n    nodeSnap
		want tables.Cell
	}{
		"ready":         {nodeSnap{scope: fullRead, nodes: []string{node}, pods: []string{handlerPod("n1", "True")}}, "Ready"},
		"not ready":     {nodeSnap{scope: fullRead, nodes: []string{node}, pods: []string{handlerPod("n1", "False")}}, "Not ready"},
		"no pod":        {nodeSnap{scope: fullRead, nodes: []string{node}, pods: []string{handlerPod("n2", "True")}}, "Missing"},
		"one of two":    {nodeSnap{scope: fullRead, nodes: []string{node}, pods: []string{handlerPod("n1", "False"), handlerPod("n1", "True")}}, "Ready"},
		"pods refused":  {nodeSnap{scope: snapshot.Scope{FullRead: true, Refusals: []snapshot.Refusal{{Resource: snapshot.ResPods, Namespace: "openshift-cnv", Verb: "list"}}}, nodes: []string{node}}, nil},
		"pods missing":  {nodeSnap{scope: fullRead, nodes: []string{node}, missing: []string{snapshot.ResPods}}, nil},
		"limited, none": {nodeSnap{scope: snapshot.Scope{Namespaces: []string{"a"}, Refusals: []snapshot.Refusal{{Resource: snapshot.ResPods, Namespace: "openshift-cnv"}}}, nodes: []string{node}}, nil},
	} {
		if got := handler(tc.n); got != tc.want {
			t.Errorf("%s: %#v, want %#v (no pods read must never say Missing: that would be a finding with no data)", name, got, tc.want)
		}
	}
}

func TestSchedulableForVMsCpuModelZoneAndInstanceTypeAreKnownOnlyFromTheirLabels(t *testing.T) {
	c := nodeSnap{scope: fullRead, nodes: []string{`{"metadata":{"name":"n","labels":{"kubevirt.io/schedulable":"false"}}}`}}.cells(t)
	if c["schedulableForVMs"] != "No" {
		t.Errorf("schedulable %v", c["schedulableForVMs"])
	}
	c = nodeSnap{scope: fullRead, nodes: []string{`{"metadata":{"name":"n"}}`}}.cells(t)
	for _, k := range []string{"schedulableForVMs", "zone", "instanceType", "cpuModel", "kubeletVersion", "osImage", "kernel", "sockets", "cores", "conditions"} {
		if c[k] != nil {
			t.Errorf("%s = %#v, want not known", k, c[k])
		}
	}
}

func TestSocketsAndCoresAreNeverGuessed(t *testing.T) {
	cases := map[string]struct{ sockets, cores tables.Cell }{
		// The profile says 96 logical processors; with SMT on, 48 cores. No source says sockets.
		`"node.kubernetes.io/instance-type":"bx2d-metal-96x384","feature.node.kubernetes.io/cpu-hardware_multithreading":"true"`:  {nil, int64(48)},
		`"node.kubernetes.io/instance-type":"bx2d-metal-96x384","feature.node.kubernetes.io/cpu-hardware_multithreading":"false"`: {nil, int64(96)},
		// Without the SMT label the division is a guess.
		`"node.kubernetes.io/instance-type":"bx2d-metal-96x384"`: {nil, nil},
		// Not a bare metal profile, or not a profile at all.
		`"node.kubernetes.io/instance-type":"bx2-8x32","feature.node.kubernetes.io/cpu-hardware_multithreading":"true"`: {nil, nil},
		`"node.kubernetes.io/instance-type":"m5.metal","feature.node.kubernetes.io/cpu-hardware_multithreading":"true"`: {nil, nil},
		// An odd count cannot be halved.
		`"node.kubernetes.io/instance-type":"bx2d-metal-95x384","feature.node.kubernetes.io/cpu-hardware_multithreading":"true"`: {nil, nil},
		`"feature.node.kubernetes.io/cpu-hardware_multithreading":"true"`:                                                        {nil, nil},
	}
	for labels, want := range cases {
		c := nodeSnap{scope: fullRead, nodes: []string{`{"metadata":{"name":"n","labels":{` + labels + `}},"status":{"capacity":{"cpu":"96"}}}`}}.cells(t)
		if c["sockets"] != want.sockets || c["cores"] != want.cores {
			t.Errorf("%s -> sockets %#v cores %#v, want %#v %#v", labels, c["sockets"], c["cores"], want.sockets, want.cores)
		}
	}
}

// ROVS names its bare metal profiles with dots (mx3d.metal.64x512), IBM VPC
// with dashes. Both give the logical processors; the cores still need the
// hyper-threading label, which the lab nodes do not carry.
func TestCoresFromADottedProfileName(t *testing.T) {
	for _, c := range []struct {
		labels string
		want   tables.Cell
	}{
		{`"node.kubernetes.io/instance-type":"mx3d.metal.64x512","feature.node.kubernetes.io/cpu-hardware_multithreading":"true"`, int64(32)},
		{`"node.kubernetes.io/instance-type":"mx3d.metal.64x512","feature.node.kubernetes.io/cpu-hardware_multithreading":"false"`, int64(64)},
		{`"node.kubernetes.io/instance-type":"mx3d.metal.64x512"`, nil},
	} {
		got := nodeSnap{scope: fullRead, nodes: []string{`{"metadata":{"name":"n","labels":{` + c.labels + `}},"status":{"capacity":{"cpu":"64"}}}`}}.cells(t)["cores"]
		if got != c.want {
			t.Errorf("%s -> cores %#v, want %#v", c.labels, got, c.want)
		}
	}
}

func TestConditionsListsOnlyTheProblemsThatAreTrue(t *testing.T) {
	node := func(conds string) nodeSnap {
		return nodeSnap{scope: fullRead, nodes: []string{`{"metadata":{"name":"n"},"status":{"conditions":[` + conds + `]}}`}}
	}
	if got := node(`{"type":"Ready","status":"True"},{"type":"MemoryPressure","status":"True"},{"type":"DiskPressure","status":"False"},{"type":"NetworkUnavailable","status":"True"}`).cells(t)["conditions"]; got != "MemoryPressure, NetworkUnavailable" {
		t.Errorf("%v", got)
	}
	if got := node(`{"type":"Ready","status":"True"},{"type":"PIDPressure","status":"Unknown"}`).cells(t)["conditions"]; got != "PIDPressure (unknown)" {
		t.Errorf("a condition whose status is Unknown is not a clean bill of health: %v", got)
	}
	if got := node(`{"type":"Ready","status":"True"}`).cells(t)["conditions"]; got != nil {
		t.Errorf("a node that reports none of the four conditions has none known: %v", got)
	}
}

func TestRowsAreOrderedByNodeNameAndEachRowIDIsTheName(t *testing.T) {
	rows := nodeSnap{scope: fullRead, nodes: []string{`{"metadata":{"name":"b"}}`, `{"metadata":{"name":"a"}}`}}.rows(t)
	if len(rows) != 2 || rows[0].ID != "a" || rows[1].ID != "b" {
		t.Fatalf("%v", rows)
	}
}

func TestARefusedOrMissingNodesListIsAStateWithTheNodesNamedNotAnEmptyTable(t *testing.T) {
	tbl := nodesTable(t)
	st := tbl.State(&snapshot.Snapshot{Scope: snapshot.Scope{Namespaces: []string{"a"}, Refusals: []snapshot.Refusal{{Resource: snapshot.ResNodes, Verb: "list"}}}})
	if st.Kind != tables.StateRefused || !strings.Contains(st.Message, "listing nodes") {
		t.Fatalf("%+v", st)
	}
}

func TestCPUModelIsTheHostModelLabelAndNeverOneOfTheManySupportedModels(t *testing.T) {
	only := nodeSnap{scope: fullRead, nodes: []string{`{"metadata":{"name":"n","labels":{"cpu-model.node.kubevirt.io/Skylake-Server":"true","cpu-model.node.kubevirt.io/Cascadelake-Server":"true"}}}`}}.cells(t)
	if only["cpuModel"] != nil {
		t.Errorf("a node supports many models; choosing one of them is a guess: %v", only["cpuModel"])
	}
}

// The label and the profile name are both about the node, but the node's own
// capacity is what it reports: cores are not known unless they agree.
func TestCoresAreNotKnownUnlessTheProfileAgreesWithTheCapacityTheNodeReports(t *testing.T) {
	const labels = `"node.kubernetes.io/instance-type":"bx2d-metal-96x384","feature.node.kubernetes.io/cpu-hardware_multithreading":"false"`
	for capacity, want := range map[string]tables.Cell{`"96"`: int64(96), `"48"`: nil, `"96000m"`: int64(96), "null": nil} {
		status := `{"capacity":{"cpu":` + capacity + `}}`
		if capacity == "null" {
			status = `{}`
		}
		c := nodeSnap{scope: fullRead, nodes: []string{`{"metadata":{"name":"n","labels":{` + labels + `}},"status":` + status + `}`}}.cells(t)
		if c["cores"] != want {
			t.Errorf("capacity %s: cores %#v, want %#v", capacity, c["cores"], want)
		}
	}
}

func migrating(node, target, extra string) string {
	return `{"metadata":{"name":"m","namespace":"n"},"status":{"nodeName":"` + node + `","phase":"Running",
	 "currentCPUTopology":{"sockets":1,"cores":4,"threads":1},"memory":{"guestCurrent":"8Gi"},
	 "migrationState":{"targetNode":"` + target + `","sourceNode":"` + node + `"` + extra + `}}}`
}

func TestAMigratingInstanceCountsOnTheTargetNodeToo(t *testing.T) {
	two := []string{`{"metadata":{"name":"n1"},"status":{"allocatable":{"cpu":"8","memory":"32Gi"}}}`, `{"metadata":{"name":"n2"},"status":{"allocatable":{"cpu":"8","memory":"32Gi"}}}`}
	cells := func(vmi string) (a, b map[string]tables.Cell) {
		rows := nodeSnap{scope: fullRead, nodes: two, vmis: []string{vmi}}.rows(t)
		return rows[0].Cells, rows[1].Cells
	}
	src, dst := cells(migrating("n1", "n2", ""))
	for name, c := range map[string]map[string]tables.Cell{"source": src, "target": dst} {
		if c["vmCount"] != int64(1) || c["vcpuAllocated"] != int64(4) || c["memAllocated"] != int64(8)<<30 || c["cpuOvercommit"] != int64(50) {
			t.Errorf("%s: %v, want the migrating instance counted: 1 VM, 4 vCPUs, 8 GiB, 0.5", name, c)
		}
	}
	for name, extra := range map[string]string{"completed": `,"completed":true`, "failed": `,"failed":true`} {
		_, dst := cells(migrating("n1", "n2", extra))
		if dst["vmCount"] != int64(0) {
			t.Errorf("%s migration still counts on the target: %v", name, dst["vmCount"])
		}
	}
	src, _ = cells(migrating("n1", "n1", ""))
	if src["vmCount"] != int64(1) {
		t.Errorf("a target equal to the source counted twice: %v", src["vmCount"])
	}
}

func TestVirtHandlerIsReadyOnlyWhenThePodIsRunningAndReady(t *testing.T) {
	pod := func(phase string) string {
		return `{"metadata":{"name":"h","namespace":"openshift-cnv","labels":{"kubevirt.io":"virt-handler"}},"spec":{"nodeName":"n1"},"status":{"phase":"` + phase + `","conditions":[{"type":"Ready","status":"True"}]}}`
	}
	for phase, want := range map[string]string{"Running": "Ready", "Pending": "Not ready", "Failed": "Not ready", "Succeeded": "Not ready", "": "Not ready"} {
		got := nodeSnap{scope: fullRead, nodes: []string{`{"metadata":{"name":"n1"}}`}, pods: []string{pod(phase)}}.cells(t)["virtHandler"]
		if got != want {
			t.Errorf("phase %q with Ready=True: %v, want %s", phase, got, want)
		}
	}
}
