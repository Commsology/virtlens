package tables_test

import (
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

const (
	GiB          = int64(1) << 30
	MiB          = int64(1) << 20
	edgePrefix   = "../../fixtures/edge/"
	consoleHost  = "https://console-openshift-console.apps.edge.example.test"
	vmKindPrefix = "/k8s/ns/"
)

func loadSnap(t *testing.T, path string) *snapshot.Snapshot {
	t.Helper()
	b, err := fixtures.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b.Snapshot()
}

// edgeCells returns the vms table's cells of one edge bundle, by VM name.
func edgeCells(t *testing.T, name string) (map[string]map[string]tables.Cell, *snapshot.Snapshot) {
	t.Helper()
	s := loadSnap(t, edgePrefix+name+".tar.gz")
	tbl, _ := tables.Get("vms")
	out := map[string]map[string]tables.Cell{}
	for _, r := range tbl.Rows(s) {
		out[r.Cells["name"].(string)] = r.Cells
	}
	return out, s
}

func expect(t *testing.T, vm string, cells map[string]tables.Cell, want map[string]tables.Cell) {
	t.Helper()
	for k, w := range want {
		if cells[k] != w {
			t.Errorf("%s: %s = %#v, want %#v", vm, k, cells[k], w)
		}
	}
}

func TestTheVMsTableAddsTheMetricColumnsAndEveryOtherColumnAfterTheOriginalNineAndShowsOnlyTheBoldOnes(t *testing.T) {
	tbl, _ := tables.Get("vms")
	keys := map[string]tables.Column{}
	bold := map[string]bool{"storage": true, "disks": true, "cpuUsage": true, "memUsage": true} // bold in docs/data-model.md; the other new columns are hidden
	for i, c := range tbl.Columns {
		keys[c.Key] = c
		if i >= 9 && c.Default != bold[c.Key] {
			t.Errorf("column %s: visible by default is %v, data-model.md says %v", c.Key, c.Default, bold[c.Key])
		}
		if c.Label == "" || c.Help == "" && i >= 9 {
			t.Errorf("column %s has no label or help", c.Key)
		}
	}
	for _, k := range []string{"vcpusConfigured", "memoryConfigured", "storage", "disks", "nics", "ips", "osConfigured", "hostname", "runStrategy",
		"evictionStrategy", "liveMigratable", "storageLiveMigratable", "instancetype", "preference", "machineType", "firmware", "tpm",
		"source", "created", "started", "uptime", "labels", "annotations", "restartRequired", "uid", "console"} {
		if _, ok := keys[k]; !ok {
			t.Errorf("no column %s", k)
		}
	}
	for _, k := range []string{"storageUsed", "availability30d"} {
		if _, ok := keys[k]; ok {
			t.Errorf("column %s needs a metric T14 does not read (M9, M10); it must not exist as an empty column", k)
		}
	}
	if keys["console"].Type != tables.TypeURL || keys["created"].Type != tables.TypeTime || keys["uptime"].Type != tables.TypeDuration {
		t.Errorf("types: console %s created %s uptime %s", keys["console"].Type, keys["created"].Type, keys["uptime"].Type)
	}
}

func TestInstanceTypeVMsShowTheInstanceTypesVCPUAndMemory(t *testing.T) {
	c, _ := edgeCells(t, "instancetype-only")
	expect(t, "it-cluster", c["it-cluster"], map[string]tables.Cell{
		"vcpus": int64(1), "memory": 4 * GiB, "vcpusConfigured": int64(1), "memoryConfigured": 4 * GiB,
		"instancetype": "u1.medium", "preference": "fedora", "status": "Stopped", "runStrategy": "Halted",
		"storage": 30 * GiB, "disks": int64(1), "nics": int64(1), "os": "fedora", "node": nil,
	})
	expect(t, "it-namespaced", c["it-namespaced"], map[string]tables.Cell{"vcpus": int64(2), "memory": 2 * GiB})
	expect(t, "it-running", c["it-running"], map[string]tables.Cell{
		"vcpus": int64(2), "memory": 8 * GiB, "vcpusConfigured": int64(2), "memoryConfigured": 8 * GiB, "node": "node-1"})
}

func TestAnInstanceTypeThatIsNotThereLeavesTheSizeNotKnownNotZero(t *testing.T) {
	c, _ := edgeCells(t, "instancetype-only")
	expect(t, "it-missing", c["it-missing"], map[string]tables.Cell{
		"vcpus": nil, "memory": nil, "vcpusConfigured": nil, "memoryConfigured": nil, "instancetype": "deleted-type"})
}

func TestVMsThatSaySpecRunningShowTheirStatusAndANeverZeroSize(t *testing.T) {
	c, _ := edgeCells(t, "stopped-spec-running")
	expect(t, "old-stopped", c["old-stopped"], map[string]tables.Cell{
		"status": "Stopped", "runStrategy": "Halted", "vcpus": int64(2), "memory": 2 * GiB, "node": nil, "agent": nil})
	expect(t, "old-running", c["old-running"], map[string]tables.Cell{"status": "Running", "runStrategy": "Always", "vcpus": int64(1), "node": "node-2"})
	expect(t, "no-sizing", c["no-sizing"], map[string]tables.Cell{"vcpus": nil, "memory": nil, "runStrategy": "Halted"})
	expect(t, "tiny-request", c["tiny-request"], map[string]tables.Cell{"vcpus": int64(1), "memory": 256 * MiB})
	for name, cells := range c {
		if cells["vcpus"] == int64(0) || cells["memory"] == int64(0) {
			t.Errorf("%s shows 0", name)
		}
	}
}

func TestRunningAndConfiguredCPUAndMemoryAreSeparateColumnsWhenAChangeIsWaiting(t *testing.T) {
	c, _ := edgeCells(t, "cpu-hotplug")
	expect(t, "hp-pending", c["hp-pending"], map[string]tables.Cell{"vcpus": int64(2), "vcpusConfigured": int64(4), "memory": 4 * GiB, "memoryConfigured": 4 * GiB})
	expect(t, "hp-impossible", c["hp-impossible"], map[string]tables.Cell{"vcpus": int64(2), "vcpusConfigured": int64(16)})
	expect(t, "hp-memory", c["hp-memory"], map[string]tables.Cell{"memory": 4 * GiB, "memoryConfigured": 8 * GiB, "vcpus": int64(2), "vcpusConfigured": int64(2)})
}

func TestTheDetailSaysWhetherAWaitingChangeIsPendingOrImpossible(t *testing.T) {
	_, s := edgeCells(t, "cpu-hotplug")
	note := func(name, title string) string {
		d, ok := tables.VMDetailOf(s, "hot", name)
		if !ok {
			t.Fatalf("no detail for %s", name)
		}
		for _, n := range d.Notes {
			if n.Title == title {
				return n.Text
			}
		}
		return ""
	}
	if got := note("hp-pending", "vCPUs"); !strings.Contains(got, "waiting to be applied") || !strings.Contains(got, "4") {
		t.Errorf("pending: %q", got)
	}
	if got := note("hp-impossible", "vCPUs"); !strings.Contains(got, "cannot be applied") || !strings.Contains(got, "8") {
		t.Errorf("impossible: %q", got)
	}
	if got := note("hp-memory", "Memory"); !strings.Contains(got, "waiting to be applied") {
		t.Errorf("memory: %q", got)
	}
	if got := note("hp-pending", "Memory"); got != "" {
		t.Errorf("no memory change is waiting, but the detail says %q", got)
	}
}

func TestAVMOnASecondaryNetworkOnlyShowsItsAddressAndItsOneNIC(t *testing.T) {
	c, _ := edgeCells(t, "secondary-network-only")
	expect(t, "sec-running", c["sec-running"], map[string]tables.Cell{"ip": "198.51.100.10", "ips": "198.51.100.10", "nics": int64(1)})
	expect(t, "sec-stopped", c["sec-stopped"], map[string]tables.Cell{"ip": nil, "ips": nil, "nics": int64(1)})
	expect(t, "sec-no-nic", c["sec-no-nic"], map[string]tables.Cell{"nics": int64(0), "disks": nil})
}

func TestAWindowsVMShowsEveryNonMetricColumn(t *testing.T) {
	c, _ := edgeCells(t, "windows")
	expect(t, "win-01", c["win-01"], map[string]tables.Cell{
		"name": "win-01", "namespace": "win", "status": "Running", "vcpus": int64(4), "memory": 16 * GiB, "node": "node-4",
		"ip": "198.51.100.20", "os": "Windows Server 2022 Datacenter", "agent": "Connected",
		"vcpusConfigured": int64(4), "memoryConfigured": 16 * GiB, "storage": 80 * GiB, "disks": int64(2), "nics": int64(1), "ips": "198.51.100.20",
		"osConfigured": "windows2k22", "hostname": "WIN-01", "runStrategy": "Always", "evictionStrategy": "LiveMigrate",
		"liveMigratable": "No", "storageLiveMigratable": "Yes", "instancetype": nil, "preference": "windows.2k22.virtio",
		"machineType": "pc-q35-rhel9.6.0", "firmware": "efi (secure boot)", "tpm": "Yes (persistent)",
		"source": "Template: windows2k22-server-medium", "created": "2026-10-01T08:00:00Z", "started": "2026-11-18T08:01:00Z",
		"uptime": int64(24*3600 + 59*60), "labels": "app=win-01, team=ops", "annotations": "description=Windows test VM",
		"restartRequired": "Yes", "uid": "22222222-2222-4222-8222-222222222222",
		"console": consoleHost + vmKindPrefix + "win/kubevirt.io~v1~VirtualMachine/win-01",
	})
}

func TestTheConsoleLinkIsRightWithAndWithoutATrailingSlashOnTheConsoleURL(t *testing.T) {
	with, _ := edgeCells(t, "secondary-network-only") // console URL ends in a slash
	without, _ := edgeCells(t, "cpu-hotplug")         // console URL has none
	want := func(ns, name string) string {
		return consoleHost + vmKindPrefix + ns + "/kubevirt.io~v1~VirtualMachine/" + name
	}
	if got := with["sec-running"]["console"]; got != want("net", "sec-running") {
		t.Errorf("with trailing slash: %v", got)
	}
	if got := without["hp-pending"]["console"]; got != want("hot", "hp-pending") {
		t.Errorf("without trailing slash: %v", got)
	}
}

func TestNoConsoleLinkWithoutAWebURL(t *testing.T) {
	tbl, _ := tables.Get("vms")
	vm := objs(t, `{"metadata":{"name":"a","namespace":"n"}}`)
	for name, consoles := range map[string][]snapshot.Object{
		"no console object": nil,
		"not a web address": objs(t, `{"metadata":{"name":"cluster"},"status":{"consoleURL":"javascript:alert(1)"}}`),
		"empty":             objs(t, `{"metadata":{"name":"cluster"},"status":{}}`),
	} {
		s := &snapshot.Snapshot{Objects: map[string][]snapshot.Object{snapshot.ResVMs: vm, "consoles.config.openshift.io": consoles}}
		if got := tbl.Rows(s)[0].Cells["console"]; got != nil {
			t.Errorf("%s: console = %v, want nil", name, got)
		}
	}
}

func TestSourceIsTemplateMTVCloneOrCreated(t *testing.T) {
	withMeta := func(extra string) string {
		return `{"metadata":{"name":"a","namespace":"n"` + extra + `}}`
	}
	cases := map[string]struct{ vm, want string }{
		"template":  {withMeta(`,"labels":{"vm.kubevirt.io/template":"rhel9-small"}`), "Template: rhel9-small"},
		"mtv":       {withMeta(`,"labels":{"plan":"p","migration":"m","vmID":"v"}`), "MTV migration"},
		"mtv-plan":  {withMeta(`,"labels":{"plan":"p","vmID":"v"}`), "MTV migration"},
		"plan-only": {withMeta(`,"labels":{"plan":"p"}`), "Created"},
		"created":   {withMeta(``), "Created"},
	}
	for name, c := range cases {
		if got := one(t, c.vm)["source"]; got != c.want {
			t.Errorf("%s: source = %v, want %q", name, got, c.want)
		}
	}
	clone := `{"metadata":{"name":"a","namespace":"n"},"spec":{"dataVolumeTemplates":[{"metadata":{"name":"d"},"spec":{"source":{"pvc":{"name":"golden","namespace":"images"}}}}]}}`
	if got := one(t, clone)["source"]; got != "Cloned from images/golden" {
		t.Errorf("clone: %v", got)
	}
	ds := `{"metadata":{"name":"a","namespace":"n"},"spec":{"dataVolumeTemplates":[{"metadata":{"name":"d"},"spec":{"sourceRef":{"kind":"DataSource","name":"fedora","namespace":"openshift-virtualization-os-images"}}}]}}`
	if got := one(t, ds)["source"]; got != "Created: from fedora" {
		t.Errorf("data source: %v", got)
	}
	both := `{"metadata":{"name":"a","namespace":"n","labels":{"vm.kubevirt.io/template":"t"}},"spec":{"dataVolumeTemplates":[{"metadata":{"name":"d"},"spec":{"source":{"pvc":{"name":"g"}}}}]}}`
	if got := one(t, both)["source"]; got != "Template: t" {
		t.Errorf("template beats clone: %v", got)
	}
}

func TestEvictionStrategyIsTheVMsOwnElseTheRunningInstancesMarkedClusterDefault(t *testing.T) {
	vmi := `{"metadata":{"name":"a","namespace":"n"},"spec":{"evictionStrategy":"LiveMigrate"}}`
	own := `{"metadata":{"name":"a","namespace":"n"},"spec":{"template":{"spec":{"evictionStrategy":"None"}}}}`
	bare := `{"metadata":{"name":"a","namespace":"n"}}`
	if got := one(t, own, vmi)["evictionStrategy"]; got != "None" {
		t.Errorf("own: %v", got)
	}
	if got := one(t, bare, vmi)["evictionStrategy"]; got != "LiveMigrate (cluster default)" {
		t.Errorf("default: %v", got)
	}
	if got := one(t, bare)["evictionStrategy"]; got != nil {
		t.Errorf("not running and not set: %v, want nil", got)
	}
}

func TestSystemLabelsAreHiddenFromTheLabelsColumn(t *testing.T) {
	vm := `{"metadata":{"name":"a","namespace":"n","labels":{"kubevirt.io/domain":"a","vm.kubevirt.io/name":"a","kubemacpool.io/transaction":"x",
	  "app.kubernetes.io/managed-by":"helm","app.kubernetes.io/name":"shop","tier":"web","env":"prod"}}}`
	if got := one(t, vm)["labels"]; got != "app.kubernetes.io/name=shop, env=prod, tier=web" {
		t.Errorf("labels = %v", got)
	}
	if got := one(t, `{"metadata":{"name":"a","namespace":"n","labels":{"kubevirt.io/domain":"a"}}}`)["labels"]; got != nil {
		t.Errorf("only system labels: %v, want nil", got)
	}
}

func TestMissingInstanceAndStatusGiveNotKnownNeverAFalseAnswer(t *testing.T) {
	c := one(t, `{"metadata":{"name":"a","namespace":"n"}}`)
	for _, k := range []string{"started", "uptime", "liveMigratable", "storageLiveMigratable", "machineType", "restartRequired", "created", "ips", "ip", "instancetype", "preference", "osConfigured"} {
		if c[k] != nil {
			t.Errorf("%s = %v, want nil", k, c[k])
		}
	}
	if c["firmware"] != "bios" || c["tpm"] != "No" {
		t.Errorf("a VM with no instance type or preference and no firmware or vTPM setting is BIOS without a vTPM, got %v and %v", c["firmware"], c["tpm"])
	}
	if c["hostname"] != "a" || c["uid"] != nil {
		t.Errorf("hostname %v uid %v", c["hostname"], c["uid"])
	}
	withIT := one(t, `{"metadata":{"name":"a","namespace":"n"},"spec":{"preference":{"name":"fedora"}}}`)
	if withIT["firmware"] != nil || withIT["tpm"] != nil {
		t.Errorf("a preference may choose firmware and vTPM, so a stopped VM with one shows not known, got %v and %v", withIT["firmware"], withIT["tpm"])
	}
}

func TestRestartRequiredIsYesOnlyWhenTheConditionSaysSo(t *testing.T) {
	no := `{"metadata":{"name":"a","namespace":"n"},"status":{"conditions":[{"type":"Ready","status":"True"}]}}`
	if got := one(t, no)["restartRequired"]; got != "No" {
		t.Errorf("%v", got)
	}
}

func TestUIDIsTheFirmwareUUIDElseTheObjectUID(t *testing.T) {
	vm := `{"metadata":{"name":"a","namespace":"n","uid":"obj"}}`
	if got := one(t, vm)["uid"]; got != "obj" {
		t.Errorf("%v", got)
	}
}
