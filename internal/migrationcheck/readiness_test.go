package migrationcheck_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/migrationcheck"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// A clean VM: a supported OS, an address, change tracking on, nothing exotic.
func clean(name string) *rvVM {
	return vm(name, "CPUs", "2", "Memory", "4096", "Disks", "1", "NICs", "1", "Primary IP Address", "10.0.0.9", "CBT", "True",
		"OS according to the configuration file", "Red Hat Enterprise Linux 9 (64-bit)",
		"OS according to the VMware Tools", "Red Hat Enterprise Linux 9.4 (Plow)", "FT State", "notConfigured").
		disk("Hard disk 1", "20480").nic("00:50:56:00:00:99", "10.0.0.9")
}

func readiness(t testing.TB, v *rvVM, types ...string) migrationcheck.Unmatched {
	t.Helper()
	s := &snapshot.Snapshot{Objects: map[string][]snapshot.Object{snapshot.ResVMs: nil}}
	if len(types) > 0 {
		s.Objects[snapshot.ResClusterInstancetypes] = instanceTypes(t, types...)
	}
	r := check(t, s, v)
	if len(r.Unmatched) != 1 {
		t.Fatalf("unmatched %d", len(r.Unmatched))
	}
	return r.Unmatched[0]
}

func instanceTypes(t testing.TB, specs ...string) []snapshot.Object {
	t.Helper()
	var out []snapshot.Object
	for _, sp := range specs { // "name:cpu:GiB"
		var name string
		var cpu, gib int
		if _, err := fmt.Sscanf(strings.ReplaceAll(sp, ":", " "), "%s %d %d", &name, &cpu, &gib); err != nil {
			t.Fatal(err)
		}
		var o snapshot.Object
		raw := fmt.Sprintf(`{"metadata":{"name":%q},"spec":{"cpu":{"guest":%d},"memory":{"guest":"%dGi"}}}`, name, cpu, gib)
		if err := json.Unmarshal([]byte(raw), &o); err != nil {
			t.Fatal(err)
		}
		out = append(out, o)
	}
	return out
}

func ids(u migrationcheck.Unmatched) map[string]migrationcheck.Finding {
	m := map[string]migrationcheck.Finding{}
	for _, f := range u.Findings {
		m[f.ID] = f
	}
	return m
}

func TestACleanVMHasNoFindings(t *testing.T) {
	if u := readiness(t, clean("ok")); len(u.Findings) != 0 {
		t.Errorf("%+v", u.Findings)
	}
}

func TestEachRuleFiresOnTheRVToolsValuesItReads(t *testing.T) {
	many := clean("many")
	for i := 2; i <= 166; i++ {
		many.disk(fmt.Sprintf("Hard disk %d", i), "1024")
	}
	hot := func(sheet, col string) *rvVM { return clean("hot").with(sheet, col, "True") }
	usb := clean("usb")
	usb.usb = 1
	snap := clean("snap")
	snap.snaps = 1
	for _, tc := range []struct {
		name     string
		v        *rvVM
		id, cat  string
		contains string
	}{
		{"rdm", clean("rdm").disk("Hard disk 2", "100", "Raw", "True"), "vmware.disk.rdm.detected", "Warning", "Hard disk 2"},
		{"multi-writer", clean("mw").disk("Hard disk 2", "100", "Sharing mode", "sharingMultiWriter"), "vmware.disk.shared.detected", "Warning", "sharingMultiWriter"},
		{"independent", clean("ind").disk("Hard disk 2", "100", "Disk Mode", "independent_nonpersistent"), "vmware.disk_mode.independent", "Warning", "independent_nonpersistent"},
		{"snapshot", snap, "vmware.snapshot.detected", "Information", "1 snapshot"},
		{"consolidation", vm("c", "Consolidation Needed", "True", "Primary IP Address", "10.0.0.1", "CBT", "True"), "vmware.consolidation_needed", "Warning", ""},
		{"cpu hot add", hot("vCPU", "Hot Add"), "vmware.cpu_memory.hotplug.enabled", "Warning", "CPU hot add"},
		{"cpu hot remove", hot("vCPU", "Hot Remove"), "vmware.cpu_memory.hotplug.enabled", "Warning", "CPU hot remove"},
		{"memory hot add", hot("vMemory", "Hot Add"), "vmware.cpu_memory.hotplug.enabled", "Warning", "memory hot add"},
		{"usb", usb, "vmware.usb_controller.detected", "Warning", "1 USB"},
		{"unsupported os", vm("os", "OS according to the VMware Tools", "CentOS 7 (64-bit)", "Primary IP Address", "10.0.0.1", "CBT", "True"), "vmware.os.unsupported", "Warning", "CentOS 7"},
		{"tools name unsupported beats supported config name", vm("os2", "OS according to the configuration file", "Red Hat Enterprise Linux 9 (64-bit)", "OS according to the VMware Tools", "Debian GNU/Linux 12", "Primary IP Address", "10.0.0.1", "CBT", "True"), "vmware.os.unsupported", "Warning", "Debian"},
		{"fault tolerance", vm("ft", "FT State", "running", "Primary IP Address", "10.0.0.1", "CBT", "True"), "vmware.fault_tolerance.enabled", "Information", "running"},
		{"too many disks", many, "vmware.disk.count.exceeds.limit", "Warning", "166"},
		{"zero capacity", clean("zero").disk("Hard disk 2", "0"), "vmware.disk.capacity.invalid", "Critical", "Hard disk 2"},
		{"invalid name", vm("My VM!", "Primary IP Address", "10.0.0.1", "CBT", "True"), "vmware.vm.name.invalid", "Warning", "my-vm"},
		{"cbt off", vm("cbt", "CBT", "False", "Primary IP Address", "10.0.0.1"), "vmware.changed_block_tracking.disabled", "Warning", ""},
		{"no ip", vm("noip", "CBT", "True"), "vmware.vm_missing_ip.detected", "Warning", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, ok := ids(readiness(t, tc.v))[tc.id]
			if !ok {
				t.Fatalf("no %s finding", tc.id)
			}
			if f.Category != tc.cat || !strings.Contains(f.Detail, tc.contains) {
				t.Errorf("%+v, want category %s and detail containing %q", f, tc.cat, tc.contains)
			}
		})
	}
}

func TestTheOSRuleReadsNamesTheWayForkliftsPolicyDoes(t *testing.T) {
	for _, tc := range []struct {
		cfg, tools string
		flagged    bool
	}{
		{"", "", false}, // nothing to judge
		{"Red Hat Enterprise Linux 9 (64-bit)", "", false},
		{"", "Microsoft Windows Server 2019 Standard", false},
		{"", "Windows 11", false},
		{"Ubuntu Linux (64-bit)", "", true},
		{"Red Hat Enterprise Linux 6 (64-bit)", "", true},
		{"Red Hat Enterprise Linux 9 (64-bit)", "Ubuntu 22.04", true},
	} {
		v := clean("os")
		v.info["OS according to the configuration file"], v.info["OS according to the VMware Tools"] = tc.cfg, tc.tools
		_, got := ids(readiness(t, v))["vmware.os.unsupported"]
		if got != tc.flagged {
			t.Errorf("config %q, tools %q: flagged %v, want %v", tc.cfg, tc.tools, got, tc.flagged)
		}
	}
}

func TestInstanceTypeIsTheNearestFamilyAndTheSmallestSizeThatFits(t *testing.T) {
	types := []string{"u1.large:2:8", "u1.xlarge:4:16", "cx1.large:2:4", "cx1.xlarge:4:8", "m1.large:2:16", "m1.xlarge:4:32", "o1.xlarge:4:16", "other.big:64:512"}
	for _, tc := range []struct {
		cpus, mib string
		want      string
	}{
		{"4", "16384", "u1.xlarge"},
		{"4", "8192", "cx1.xlarge"},
		{"2", "16384", "m1.large"},
		{"3", "6144", "cx1.xlarge"},
		{"1", "1024", "cx1.large"},
	} {
		v := vm("sized", "CPUs", tc.cpus, "Memory", tc.mib, "Primary IP Address", "10.0.0.1", "CBT", "True")
		got := readiness(t, v, types...).InstanceType
		if !strings.HasPrefix(got, tc.want) {
			t.Errorf("%s CPUs, %s MiB: %q, want %s", tc.cpus, tc.mib, got, tc.want)
		}
	}
}

func TestInstanceTypeSaysWhyWhenItCannotChoose(t *testing.T) {
	huge := vm("huge", "CPUs", "128", "Memory", "1048576", "Primary IP Address", "10.0.0.1", "CBT", "True")
	if got := readiness(t, huge, "u1.large:2:8").InstanceType; !strings.Contains(got, "no instance type") {
		t.Errorf("too big: %q", got)
	}
	if got := readiness(t, clean("none")).InstanceType; !strings.Contains(got, "not known") {
		t.Errorf("no instance types read: %q", got)
	}
	if got := readiness(t, vm("nosize", "Primary IP Address", "10.0.0.1", "CBT", "True"), "u1.large:2:8").InstanceType; !strings.Contains(got, "not known") {
		t.Errorf("no CPU and memory in the file: %q", got)
	}
}

func TestDiskBusAndNICModelAreWhatForkliftWrites(t *testing.T) {
	u := readiness(t, clean("bus"))
	if !strings.HasPrefix(u.DiskBus, "virtio") || !strings.Contains(u.DiskBus, "sata") || !strings.HasPrefix(u.NICModel, "virtio") || !strings.Contains(u.NICModel, "e1000e") {
		t.Errorf("bus %q, model %q", u.DiskBus, u.NICModel)
	}
}

func TestEveryRuleIsCitedToForkliftsPolicyAtAPinnedCommit(t *testing.T) {
	r := check(t, &snapshot.Snapshot{}, clean("x"))
	if len(r.Rules) < 10 {
		t.Fatalf("%d rules", len(r.Rules))
	}
	seen := map[string]bool{}
	for _, rule := range r.Rules {
		if seen[rule.ID] {
			t.Errorf("rule %s listed twice", rule.ID)
		}
		seen[rule.ID] = true
		if !strings.HasPrefix(rule.Source, "https://github.com/kubev2v/forklift/blob/") || !strings.Contains(rule.Source, "/validation/policies/io/konveyor/forklift/vmware/") ||
			!strings.HasSuffix(rule.Source, ".rego") || rule.Category == "" || rule.Reading == "" {
			t.Errorf("rule %+v", rule)
		}
	}
	for _, id := range []string{"vmware.disk.rdm.detected", "vmware.disk.shared.detected", "vmware.snapshot.detected", "vmware.os.unsupported", "vmware.disk_mode.independent"} {
		if !seen[id] {
			t.Errorf("rule %s missing", id)
		}
	}
}
