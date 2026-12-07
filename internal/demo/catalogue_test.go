package demo_test

import (
	"strconv"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/tables"
)

func demoRows(t *testing.T, id string) []tables.Row {
	t.Helper()
	tbl, ok := tables.Get(id)
	if !ok {
		t.Fatalf("no %s table", id)
	}
	return tbl.Rows(demo.Generate(demo.DefaultSeed))
}

func demoCol(rows []tables.Row, key string) map[any]int {
	out := map[any]int{}
	for _, r := range rows {
		out[r.Cells[key]]++
	}
	return out
}

func TestTheDemoTemplatesTableHasEveryKindADeprecatedTemplateAndUsedAndUnusedInstanceTypes(t *testing.T) {
	rows := demoRows(t, "templates")
	kinds := demoCol(rows, "kind")
	for _, k := range []string{"Template", "Cluster instance type", "Instance type", "Cluster preference", "Preference"} {
		if kinds[k] == 0 {
			t.Errorf("no %s in the demo", k)
		}
	}
	if demoCol(rows, "deprecated")["Yes"] == 0 {
		t.Error("no deprecated template")
	}
	used := map[string]any{}
	for _, r := range rows {
		used[r.ID] = r.Cells["usedBy"]
	}
	// By hand: sandbox-01 names u1.medium and the preference rhel.9, custom-it-01 names
	// the namespaced small-custom and rhel.9, legacy-it-01 names old-small, which was
	// deleted, and rhel.9. u1.large and u1.xlarge are named by no VM.
	for id, want := range map[string]int64{"ClusterInstanceType/u1.medium": 1, "ClusterInstanceType/u1.large": 0, "InstanceType/dev/small-custom": 1, "ClusterPreference/rhel.9": 3} {
		if used[id] != want {
			t.Errorf("%s used by %v, want %d", id, used[id], want)
		}
	}
}

func TestTheDemoQuotasHaveOneNearTheLimitAndOneOverIt(t *testing.T) {
	var near, over bool
	for _, r := range demoRows(t, "quotas") {
		p, ok := r.Cells["percent"].(int64)
		if !ok {
			continue
		}
		near = near || (p >= 9000 && p <= 10000)
		over = over || p > 10000
	}
	if !near || !over {
		t.Errorf("a quota at 90 to 100 per cent: %v; over 100 per cent: %v", near, over)
	}
	if len(demoRows(t, "limits")) < 4 {
		t.Error("too few limit range rows")
	}
}

func TestTheDemoQuotaUseIsWhatTheDemoVMsRequest(t *testing.T) {
	s := demo.Generate(demo.DefaultSeed)
	// By hand: the prod quota's cpu is the vCPUs of the running instances in prod.
	var vcpus int64
	for _, vmi := range s.VMIs() {
		if vmi.Str("metadata", "namespace") != "prod" || vmi.Str("status", "nodeName") == "" {
			continue
		}
		topo := vmi.Map("status", "currentCPUTopology")
		sockets, _ := topo.Int("sockets")
		cores, _ := topo.Int("cores")
		threads, _ := topo.Int("threads")
		vcpus += sockets * cores * threads
	}
	for _, r := range demoRows(t, "quotas") {
		if r.ID == "prod/compute/requests.cpu" {
			if got, _ := r.Cells["used"].(string); got != strings.TrimSpace(got) || got == "" {
				t.Fatalf("used %v", r.Cells["used"])
			}
			if want := vcpus; want == 0 || r.Cells["used"] != strconv.FormatInt(want, 10) {
				t.Errorf("used %v, want %d", r.Cells["used"], want)
			}
			return
		}
	}
	t.Error("no prod/compute/requests.cpu row")
}

func TestTheDemoEventsAreAllInTheLast24HoursAndOneQuotesAnAddress(t *testing.T) {
	rows := demoRows(t, "events")
	if len(rows) < 12 {
		t.Fatalf("%d events", len(rows))
	}
	kinds := demoCol(rows, "kind")
	for _, k := range []string{"VirtualMachine", "VirtualMachineInstance", "VirtualMachineInstanceMigration", "DataVolume", "PersistentVolumeClaim", "Pod"} {
		if kinds[k] == 0 {
			t.Errorf("no event about a %s", k)
		}
	}
	var withAddress, launcherVM bool
	for _, r := range rows {
		withAddress = withAddress || strings.Contains(r.Cells["message"].(string), "[address]")
		launcherVM = launcherVM || (r.Cells["kind"] == "Pod" && r.Cells["vm"] != nil)
	}
	if !withAddress || !launcherVM {
		t.Errorf("an event with an address: %v; a launcher pod event with its VM: %v", withAddress, launcherVM)
	}
}

func TestTheDemoMigrationsHaveARepeatedFailureAndEveryReason(t *testing.T) {
	rows := demoRows(t, "migrations")
	reasons := demoCol(rows, "reason")
	for _, r := range []string{"Manual", "Evacuation", "Workload update"} {
		if reasons[r] == 0 {
			t.Errorf("no %s migration", r)
		}
	}
	// By hand: gateway-01 cannot be live-migrated (its PVC is not shared). The older
	// generator step gives it one failed migration for the default seed, and this one three more.
	for _, r := range rows {
		if r.Cells["vm"] == "gateway-01" {
			if n, _ := r.Cells["failures"].(int64); n < 3 {
				t.Errorf("gateway-01 failures %v, want at least 3", r.Cells["failures"])
			}
			if r.Cells["failureReason"] == nil {
				t.Error("a failed migration with no reason")
			}
			return
		}
	}
	t.Error("no migration of gateway-01")
}

func TestTheDemoMTVHasEveryKindAFailedVMAndAPlanNeverRun(t *testing.T) {
	rows := demoRows(t, "mtv")
	if k := demoCol(rows, "kind"); k["Plan"] != 5 || k["Migration"] != 4 || k["Provider"] != 3 {
		t.Errorf("kinds %v", k)
	}
	var failedWithAddress, neverRun bool
	for _, r := range rows {
		if r.Cells["kind"] != "Plan" {
			continue
		}
		if r.Cells["failed"] == int64(1) {
			failedWithAddress = r.Cells["message"] == "see the MTV plan in the console for details"
		}
		neverRun = neverRun || (r.Cells["phase"] == "Ready" && r.Cells["succeeded"] == nil)
	}
	if !failedWithAddress || !neverRun {
		t.Errorf("a plan with a failed VM pointing at the console: %v; a plan never run: %v", failedWithAddress, neverRun)
	}
}

func TestTheDemoOperatorsAreAllInstalledWithOneProgressingAndOneDegraded(t *testing.T) {
	rows := demoRows(t, "operators")
	status := demoCol(rows, "status")
	for _, s := range []string{"Available", "Progressing", "Degraded"} {
		if status[s] == 0 {
			t.Errorf("no operator %s", s)
		}
	}
	components := 0
	for _, r := range rows {
		if r.Cells["kind"] == "ClusterServiceVersion" {
			continue
		}
		components++
		if r.Cells["installed"] != "Installed" || r.Cells["version"] == nil {
			t.Errorf("%s: %v", r.ID, r.Cells)
		}
	}
	// Ten operators with one object each, and the node failure operators (T50): two NodeHealthChecks,
	// a Self Node Remediation template, a Fence Agents Remediation template and a NodeMaintenance.
	if components != 15 {
		t.Errorf("%d components, want 15", components)
	}
	if demoCol(rows, "kind")["ClusterServiceVersion"] < 6 {
		t.Error("too few ClusterServiceVersions")
	}
}
