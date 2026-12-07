package tables_test

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

func objs(t *testing.T, items ...string) []snapshot.Object {
	t.Helper()
	var out []snapshot.Object
	for _, s := range items {
		var o snapshot.Object
		if err := json.Unmarshal([]byte(s), &o); err != nil {
			t.Fatal(err)
		}
		out = append(out, o)
	}
	return out
}

func vmRows(t *testing.T, vms, vmis []snapshot.Object) []tables.Row {
	t.Helper()
	tbl, ok := tables.Get("vms")
	if !ok {
		t.Fatal("vms table is not registered")
	}
	return tbl.Rows(&snapshot.Snapshot{Objects: map[string][]snapshot.Object{snapshot.ResVMs: vms, snapshot.ResVMIs: vmis}})
}

func one(t *testing.T, vm string, vmi ...string) map[string]tables.Cell {
	t.Helper()
	rows := vmRows(t, objs(t, vm), objs(t, vmi...))
	if len(rows) != 1 {
		t.Fatalf("got %d rows", len(rows))
	}
	return rows[0].Cells
}

func TestVMsTableDefinesTheTicketColumnsInOrderAllVisibleByDefault(t *testing.T) {
	tbl, _ := tables.Get("vms")
	var keys []string
	for i, c := range tbl.Columns {
		keys = append(keys, c.Key)
		// T07 added columns after the nine (owner approved this change); vms_columns_test.go tests their visibility.
		if i < 9 && !c.Default {
			t.Errorf("column %s is not visible by default; data-model.md marks all nine bold", c.Key)
		}
		if c.Label == "" {
			t.Errorf("column %s has no label", c.Key)
		}
	}
	want := []string{"name", "namespace", "status", "vcpus", "memory", "node", "ip", "os", "agent"}
	if len(keys) < len(want) {
		t.Fatalf("columns %v, want %v first", keys, want)
	}
	for i := range want {
		if keys[i] != want[i] {
			t.Fatalf("columns %v, want %v", keys, want)
		}
	}
}

const stoppedVM = `{"metadata":{"name":"web","namespace":"prod"},
 "spec":{"template":{"spec":{"domain":{"cpu":{"sockets":1,"cores":2,"threads":1},"memory":{"guest":"4Gi"}}}}},
 "status":{"printableStatus":"Stopped"}}`

func TestStoppedVMShowsConfiguredFactsAndNoRunningFacts(t *testing.T) {
	c := one(t, stoppedVM)
	if c["name"] != "web" || c["namespace"] != "prod" || c["status"] != "Stopped" {
		t.Errorf("identity cells: %v", c)
	}
	if c["vcpus"] != int64(2) {
		t.Errorf("vcpus = %v, want 2 from the template", c["vcpus"])
	}
	if c["memory"] != int64(4<<30) {
		t.Errorf("memory = %v, want 4 GiB from the template", c["memory"])
	}
	for _, k := range []string{"node", "ip", "agent"} {
		if c[k] != nil {
			t.Errorf("%s = %v for a VM with no instance, want nil (shown as a dash)", k, c[k])
		}
	}
}

func TestRunningVMShowsTheRunningCPUAndMemoryNotTheConfiguredOnes(t *testing.T) {
	vmi := `{"metadata":{"name":"web","namespace":"prod"},"status":{
	  "currentCPUTopology":{"sockets":2,"cores":2,"threads":1},
	  "memory":{"guestCurrent":"8Gi"},"nodeName":"node-3"}}`
	c := one(t, stoppedVM, vmi)
	if c["vcpus"] != int64(4) {
		t.Errorf("vcpus = %v, want 4 from the VMI (hot-plugged)", c["vcpus"])
	}
	if c["memory"] != int64(8<<30) {
		t.Errorf("memory = %v, want 8 GiB from the VMI", c["memory"])
	}
	if c["node"] != "node-3" {
		t.Errorf("node = %v", c["node"])
	}
}

func TestVCPUsFallBackToRequestsRoundedUpAndNeverShowZero(t *testing.T) {
	req := `{"metadata":{"name":"a","namespace":"n"},"spec":{"template":{"spec":{"domain":{"resources":{"requests":{"cpu":"500m","memory":"1Gi"}}}}}}}`
	c := one(t, req)
	if c["vcpus"] != int64(1) {
		t.Errorf("vcpus from 500m = %v, want 1", c["vcpus"])
	}
	if c["memory"] != int64(1<<30) {
		t.Errorf("memory from requests = %v", c["memory"])
	}
	none := `{"metadata":{"name":"a","namespace":"n"},"spec":{"instancetype":{"name":"u1.medium"}}}`
	c = one(t, none)
	if c["vcpus"] != nil || c["memory"] != nil {
		t.Errorf("a VM whose size comes only from an instance type that was not expanded must show not known, got vcpus=%v memory=%v", c["vcpus"], c["memory"])
	}
}

func TestCPUTopologyDefaultsMissingPartsToOne(t *testing.T) {
	vm := `{"metadata":{"name":"a","namespace":"n"},"spec":{"template":{"spec":{"domain":{"cpu":{"cores":4}}}}}}`
	if c := one(t, vm); c["vcpus"] != int64(4) {
		t.Errorf("vcpus = %v, want 4", c["vcpus"])
	}
}

func TestStatusIsNotKnownWhenTheClusterDoesNotSayIt(t *testing.T) {
	c := one(t, `{"metadata":{"name":"a","namespace":"n"}}`)
	if c["status"] != nil {
		t.Errorf("status = %v, want nil: a missing status must not read as Running or Stopped", c["status"])
	}
}

func TestIPPrefersThePrimaryPodNetworkAndSkipsLinkLocal(t *testing.T) {
	vm := `{"metadata":{"name":"a","namespace":"n"},"spec":{"template":{"spec":{"networks":[
	  {"name":"extra","multus":{"networkName":"vlan10"}},{"name":"default","pod":{}}]}}}}`
	vmi := `{"metadata":{"name":"a","namespace":"n"},"status":{"interfaces":[
	  {"name":"extra","ipAddress":"10.9.0.5"},{"name":"default","ipAddress":"10.131.0.20"}]}}`
	if c := one(t, vm, vmi); c["ip"] != "10.131.0.20" {
		t.Errorf("ip = %v, want the pod-network address", c["ip"])
	}
	linkLocal := `{"metadata":{"name":"a","namespace":"n"},"status":{"interfaces":[
	  {"name":"default","ipAddress":"fe80::1","ipAddresses":["fe80::1","169.254.1.1"]},
	  {"name":"extra","ipAddress":"10.9.0.5"}]}}`
	if c := one(t, vm, linkLocal); c["ip"] != "10.9.0.5" {
		t.Errorf("ip = %v, want the first non-link-local address", c["ip"])
	}
	onlyLL := `{"metadata":{"name":"a","namespace":"n"},"status":{"interfaces":[{"name":"default","ipAddress":"fe80::1"}]}}`
	if c := one(t, vm, onlyLL); c["ip"] != nil {
		t.Errorf("ip = %v, want nil when only link-local addresses exist", c["ip"])
	}
	noNet := `{"metadata":{"name":"a","namespace":"n"},"status":{"interfaces":[{"name":"x","ipAddresses":["fe80::1","192.168.1.9"]}]}}`
	if c := one(t, vm, noNet); c["ip"] != "192.168.1.9" {
		t.Errorf("ip = %v, want fallback to ipAddresses", c["ip"])
	}
}

func TestOSFallsBackToTheTemplateAnnotationThenThePreference(t *testing.T) {
	vmi := `{"metadata":{"name":"a","namespace":"n"},"status":{"guestOSInfo":{"prettyName":"Red Hat Enterprise Linux 9.6"}}}`
	vm := `{"metadata":{"name":"a","namespace":"n"},"spec":{"preference":{"name":"windows.2k22"},"template":{"metadata":{"annotations":{"vm.kubevirt.io/os":"rhel9"}}}}}`
	if c := one(t, vm, vmi); c["os"] != "Red Hat Enterprise Linux 9.6" {
		t.Errorf("os = %v", c["os"])
	}
	if c := one(t, vm); c["os"] != "rhel9" {
		t.Errorf("os = %v, want the template annotation", c["os"])
	}
	pref := `{"metadata":{"name":"a","namespace":"n"},"spec":{"preference":{"name":"windows.2k22"}}}`
	if c := one(t, pref); c["os"] != "windows.2k22" {
		t.Errorf("os = %v, want the preference name", c["os"])
	}
	if c := one(t, `{"metadata":{"name":"a","namespace":"n"}}`); c["os"] != nil {
		t.Errorf("os = %v, want nil", c["os"])
	}
}

func TestAgentIsConnectedNotConnectedOrNotKnown(t *testing.T) {
	vm := `{"metadata":{"name":"a","namespace":"n"}}`
	mk := func(conds string) string {
		return `{"metadata":{"name":"a","namespace":"n"},"status":{"conditions":[` + conds + `]}}`
	}
	if c := one(t, vm, mk(`{"type":"Ready","status":"True"},{"type":"AgentConnected","status":"True"}`)); c["agent"] != "Connected" {
		t.Errorf("agent = %v", c["agent"])
	}
	if c := one(t, vm, mk(`{"type":"AgentConnected","status":"False"}`)); c["agent"] != "Not connected" {
		t.Errorf("agent = %v", c["agent"])
	}
	if c := one(t, vm, mk(`{"type":"Ready","status":"True"}`)); c["agent"] != "Not connected" {
		t.Errorf("a running VM with no AgentConnected condition has no agent; agent = %v", c["agent"])
	}
	if c := one(t, vm); c["agent"] != nil {
		t.Errorf("a VM with no instance has no agent state to show; agent = %v", c["agent"])
	}
}

func TestRowsAreKeyedByNamespaceAndNameAndOrderedDeterministically(t *testing.T) {
	rows := vmRows(t, objs(t,
		`{"metadata":{"name":"b","namespace":"z"}}`,
		`{"metadata":{"name":"a","namespace":"z"}}`,
		`{"metadata":{"name":"c","namespace":"a"}}`), nil)
	var ids []string
	for _, r := range rows {
		ids = append(ids, r.ID)
	}
	want := []string{"a/c", "z/a", "z/b"}
	for i := range want {
		if ids[i] != want[i] {
			t.Fatalf("ids %v, want %v", ids, want)
		}
	}
}

func TestRegistryKnowsOnlyRegisteredTables(t *testing.T) {
	if _, ok := tables.Get("nope"); ok {
		t.Fatal("unknown table found")
	}
	all := tables.All()
	var ids []string
	for _, tbl := range all {
		ids = append(ids, tbl.ID)
	}
	want := []string{"vms", "nodes", "disks", "nics", "networks", "netPolicies", "nodeNetwork", "cpu", "memory", "nodeNics", "cdroms", "devices", "partitions", "storageClasses", "pvcs", "dataVolumes", "images", "snapshots", "snapshotContents",
		"templates", "quotas", "limits", "migrations", "mtv", "events", "operators", "certificates", "nodeRemediation", "checkups", "findings", "activity", "rightsize", "licence", "showback", "capacity", "drain", "drainVMs", "backups", "access", "drStatus"}
	if !reflect.DeepEqual(ids, want) {
		t.Fatalf("All = %v, want %v", ids, want)
	}
}

func TestCPUTopologyWithNoSocketsCoresOrThreadsFallsThroughToTheRequests(t *testing.T) {
	vm := `{"metadata":{"name":"a","namespace":"n"},"spec":{"template":{"spec":{"domain":{
	  "cpu":{"dedicatedCpuPlacement":true},"resources":{"requests":{"cpu":"4"}}}}}}}`
	if c := one(t, vm); c["vcpus"] != int64(4) {
		t.Errorf("vcpus = %v, want 4 from the request", c["vcpus"])
	}
	running := `{"metadata":{"name":"a","namespace":"n"},"status":{"currentCPUTopology":{}}}`
	if c := one(t, vm, running); c["vcpus"] != int64(4) {
		t.Errorf("an empty running topology must not count as 1; vcpus = %v", c["vcpus"])
	}
}

func TestZeroOrEmptyMemoryIsNotKnownNotZeroBytes(t *testing.T) {
	for _, mem := range []string{`"0"`, `""`, `"0Gi"`} {
		vm := `{"metadata":{"name":"a","namespace":"n"},"spec":{"template":{"spec":{"domain":{"memory":{"guest":` + mem + `}}}}}}`
		if c := one(t, vm); c["memory"] != nil {
			t.Errorf("guest memory %s shown as %v, want nil", mem, c["memory"])
		}
	}
	fall := `{"metadata":{"name":"a","namespace":"n"},"spec":{"template":{"spec":{"domain":{"memory":{"guest":"0"},"resources":{"requests":{"memory":"2Gi"}}}}}}}`
	if c := one(t, fall); c["memory"] != int64(2<<30) {
		t.Errorf("memory = %v, want the request", c["memory"])
	}
}
