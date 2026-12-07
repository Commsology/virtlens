package migrationcheck_test

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/migrationcheck"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// ocpVM describes a VM on the cluster as a test writes it.
type ocpVM struct {
	ns, name     string
	serial, uuid string
	macs         []string
	sockets      int
	cores        int
	memory       string
	disks        []string // capacities, "50Gi"
	osLabel      string
	ips          []string // makes the VM run, reporting these addresses on its first interface
}

func (o ocpVM) object(t testing.TB) snapshot.Object {
	t.Helper()
	if o.sockets == 0 {
		o.sockets = 1
	}
	if o.cores == 0 {
		o.cores = 2
	}
	if o.memory == "" {
		o.memory = "4Gi"
	}
	var ifaces, nets, disks, vols []string
	for i, mac := range o.macs {
		n := fmt.Sprintf("nic%d", i)
		ifaces = append(ifaces, fmt.Sprintf(`{"name":%q,"macAddress":%q,"model":"virtio","masquerade":{}}`, n, mac))
		nets = append(nets, fmt.Sprintf(`{"name":%q,"pod":{}}`, n))
	}
	for i, c := range o.disks {
		n := fmt.Sprintf("disk%d", i)
		disks = append(disks, fmt.Sprintf(`{"name":%q,"disk":{"bus":"virtio"}}`, n))
		vols = append(vols, fmt.Sprintf(`{"name":%q,"emptyDisk":{"capacity":%q}}`, n, c))
	}
	fw := ""
	if o.serial != "" {
		fw += fmt.Sprintf(`"serial":%q,`, o.serial)
	}
	if o.uuid != "" {
		fw += fmt.Sprintf(`"uuid":%q,`, o.uuid)
	}
	fw = strings.TrimSuffix(fw, ",")
	tplMeta := ""
	if o.osLabel != "" {
		tplMeta = fmt.Sprintf(`"metadata":{"annotations":{"vm.kubevirt.io/os":%q}},`, o.osLabel)
	}
	raw := fmt.Sprintf(`{"metadata":{"namespace":%q,"name":%q,"uid":"obj-%s-%s"},"spec":{"template":{%s"spec":{
		"domain":{"cpu":{"sockets":%d,"cores":%d},"memory":{"guest":%q},"firmware":{%s},"devices":{"disks":[%s],"interfaces":[%s]}},
		"networks":[%s],"volumes":[%s]}}},"status":{"printableStatus":"Running"}}`,
		o.ns, o.name, o.ns, o.name, tplMeta, o.sockets, o.cores, o.memory, fw, strings.Join(disks, ","), strings.Join(ifaces, ","), strings.Join(nets, ","), strings.Join(vols, ","))
	var obj snapshot.Object
	if err := json.Unmarshal([]byte(raw), &obj); err != nil {
		t.Fatalf("%v\n%s", err, raw)
	}
	return obj
}

func (o ocpVM) instance(t testing.TB) snapshot.Object {
	t.Helper()
	var addrs []string
	for _, ip := range o.ips {
		addrs = append(addrs, fmt.Sprintf("%q", ip))
	}
	mac := ""
	if len(o.macs) > 0 {
		mac = o.macs[0]
	}
	raw := fmt.Sprintf(`{"metadata":{"namespace":%q,"name":%q},"status":{"phase":"Running","interfaces":[{"name":"nic0","mac":%q,"ipAddress":%q,"ipAddresses":[%s]}]}}`,
		o.ns, o.name, mac, o.ips[0], strings.Join(addrs, ","))
	var obj snapshot.Object
	if err := json.Unmarshal([]byte(raw), &obj); err != nil {
		t.Fatal(err)
	}
	return obj
}

func cluster(t testing.TB, vms ...ocpVM) *snapshot.Snapshot {
	t.Helper()
	var objs, vmis []snapshot.Object
	for _, v := range vms {
		objs = append(objs, v.object(t))
		if len(v.ips) > 0 {
			vmis = append(vmis, v.instance(t))
		}
	}
	return &snapshot.Snapshot{Objects: map[string][]snapshot.Object{snapshot.ResVMs: objs, snapshot.ResVMIs: vmis}}
}

func check(t testing.TB, s *snapshot.Snapshot, vms ...*rvVM) *migrationcheck.Report {
	t.Helper()
	f, err := migrationcheck.Parse(workbook(t, vms...))
	if err != nil {
		t.Fatal(err)
	}
	return migrationcheck.Check(f, s)
}

func one(t testing.TB, r *migrationcheck.Report) migrationcheck.Matched {
	t.Helper()
	if len(r.Matched) != 1 {
		t.Fatalf("matched %d, ambiguous %+v, unmatched %d", len(r.Matched), r.Ambiguous, len(r.Unmatched))
	}
	return r.Matched[0]
}

const (
	uuidA = "4220aaaa-1111-2222-3333-444444444444"
	uuidB = "4220bbbb-1111-2222-3333-444444444444"
)

// Forklift copies the VM's BIOS UUID into domain.firmware.serial
// (pkg/controller/plan/adapter/vsphere/builder.go, mapFirmware); firmware.uuid
// is left for KubeVirt to fill with a value of its own.
func TestAVMIsMatchedByBIOSUUIDInTheFirmwareSerialThatMTVWrites(t *testing.T) {
	s := cluster(t, ocpVM{ns: "mig", name: "renamed", serial: uuidA, uuid: "00000000-0000-4000-8000-000000000001"})
	m := one(t, check(t, s, vm("Totally Different Name", "SMBIOS UUID", strings.ToUpper(uuidA))))
	if m.Method != "BIOS UUID" || m.OpenShift.Name != "renamed" || m.OpenShift.Namespace != "mig" {
		t.Errorf("%+v", m)
	}
	if !strings.Contains(m.Via, "firmware.serial") {
		t.Errorf("via %q should say which field matched", m.Via)
	}
}

func TestAVMIsMatchedByBIOSUUIDInTheFirmwareUUIDToo(t *testing.T) {
	s := cluster(t, ocpVM{ns: "mig", name: "x", uuid: uuidA})
	m := one(t, check(t, s, vm("y", "VM UUID", uuidA)))
	if m.Method != "BIOS UUID" || !strings.Contains(m.Via, "firmware.uuid") {
		t.Errorf("%+v", m)
	}
}

// Forklift can write the serial in VMware's own format (uuid_to_vmware_serial.go).
func TestTheVMwareFormattedSerialMatchesItsUUID(t *testing.T) {
	serial := "VMware-42 20 aa aa 11 11 22 22-33 33 44 44 44 44 44 44"
	s := cluster(t, ocpVM{ns: "mig", name: "x", serial: serial})
	if m := one(t, check(t, s, vm("y", "SMBIOS UUID", uuidA))); m.Method != "BIOS UUID" {
		t.Errorf("%+v", m)
	}
}

func TestAVMIsMatchedByMACWhenNoUUIDFits(t *testing.T) {
	s := cluster(t, ocpVM{ns: "mig", name: "n1", macs: []string{"00:50:56:AA:00:01"}}, ocpVM{ns: "mig", name: "n2", macs: []string{"00:50:56:AA:00:02"}})
	m := one(t, check(t, s, vm("old", "SMBIOS UUID", uuidB).nic("00:50:56:aa:00:02")))
	if m.Method != "MAC address" || m.OpenShift.Name != "n2" {
		t.Errorf("%+v", m)
	}
}

func TestAVMIsMatchedByNameIgnoringCase(t *testing.T) {
	s := cluster(t, ocpVM{ns: "mig", name: "web-01"})
	m := one(t, check(t, s, vm("WEB-01")))
	if m.Method != "name" || m.Via != "same name, ignoring case" {
		t.Errorf("%+v", m)
	}
}

func TestAVMIsMatchedByTheNameMTVGivesIt(t *testing.T) {
	s := cluster(t, ocpVM{ns: "mig", name: "my-app.server-01"})
	m := one(t, check(t, s, vm("My_App.Server 01")))
	if m.Method != "name" || !strings.Contains(m.Via, "renamed") {
		t.Errorf("%+v", m)
	}
}

func TestMethodsAreTriedInOrderAndTheFirstThatFitsWins(t *testing.T) {
	s := cluster(t,
		ocpVM{ns: "a", name: "by-uuid", serial: uuidA},
		ocpVM{ns: "a", name: "by-mac", macs: []string{"00:50:56:00:00:09"}},
		ocpVM{ns: "a", name: "samename"})
	r := check(t, s,
		vm("one", "VM ID", "v1", "SMBIOS UUID", uuidA).nic("00:50:56:00:00:09"), // the UUID fits by-uuid and the MAC fits by-mac: the UUID wins
		vm("two", "VM ID", "v2").nic("00:50:56:00:00:09"),
		vm("SAMENAME", "VM ID", "v3"))
	got := map[string]string{}
	for _, m := range r.Matched {
		got[m.VMware] = m.OpenShift.Name + "/" + m.Method
	}
	want := map[string]string{"one": "by-uuid/BIOS UUID", "two": "by-mac/MAC address", "SAMENAME": "samename/name"}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: %q, want %q (all: %v)", k, got[k], v, got)
		}
	}
}

func TestTwoClusterVMsWithOneUUIDAreAmbiguousAndNeverGuessed(t *testing.T) {
	s := cluster(t, ocpVM{ns: "a", name: "x", serial: uuidA}, ocpVM{ns: "b", name: "y", serial: uuidA})
	r := check(t, s, vm("old", "SMBIOS UUID", uuidA))
	if len(r.Matched) != 0 || len(r.Ambiguous) != 1 || len(r.Ambiguous[0].Candidates) != 2 || r.Ambiguous[0].Method != "BIOS UUID" {
		t.Fatalf("%+v", r)
	}
	if len(r.Unmatched) != 0 || len(r.OpenShiftUnmatched) != 0 {
		t.Errorf("an ambiguous VM is in no other list: unmatched %d, openshift %d", len(r.Unmatched), len(r.OpenShiftUnmatched))
	}
}

func TestTwoClusterVMsSharingAMACAreAmbiguous(t *testing.T) {
	s := cluster(t, ocpVM{ns: "a", name: "x", macs: []string{"00:50:56:00:00:01"}}, ocpVM{ns: "b", name: "y", macs: []string{"00:50:56:00:00:01"}})
	r := check(t, s, vm("old").nic("00:50:56:00:00:01"))
	if len(r.Ambiguous) != 1 || r.Ambiguous[0].Method != "MAC address" || len(r.Matched) != 0 {
		t.Fatalf("%+v", r)
	}
}

func TestOneNameInTwoNamespacesIsAmbiguous(t *testing.T) {
	s := cluster(t, ocpVM{ns: "a", name: "app"}, ocpVM{ns: "b", name: "app"})
	r := check(t, s, vm("App"))
	if len(r.Ambiguous) != 1 || r.Ambiguous[0].Method != "name" || len(r.Matched) != 0 {
		t.Fatalf("%+v", r)
	}
}

func TestTwoVMwareVMsFittingOneClusterVMAreBothAmbiguous(t *testing.T) {
	s := cluster(t, ocpVM{ns: "a", name: "app"})
	r := check(t, s, vm("APP", "VM ID", "v1"), vm("app", "VM ID", "v2"))
	if len(r.Matched) != 0 || len(r.Ambiguous) != 2 {
		t.Fatalf("%+v", r)
	}
	if len(r.OpenShiftUnmatched) != 0 {
		t.Errorf("the cluster VM is a candidate, not unmatched: %+v", r.OpenShiftUnmatched)
	}
}

func TestAStrongerMatchKeepsItsClusterVMFromAWeakerClaim(t *testing.T) {
	s := cluster(t, ocpVM{ns: "a", name: "app", serial: uuidA})
	r := check(t, s, vm("something-else", "VM ID", "v1", "SMBIOS UUID", uuidA), vm("app", "VM ID", "v2"))
	if len(r.Matched) != 1 || r.Matched[0].VMware != "something-else" || len(r.Unmatched) != 1 || r.Unmatched[0].VMware != "app" {
		t.Fatalf("%+v", r)
	}
}

func TestUnmatchedVMsAreListedOnBothSides(t *testing.T) {
	s := cluster(t, ocpVM{ns: "a", name: "only-here"}, ocpVM{ns: "a", name: "both"})
	r := check(t, s, vm("both"), vm("only-there", "VM ID", "v9"))
	if len(r.Unmatched) != 1 || r.Unmatched[0].VMware != "only-there" || len(r.OpenShiftUnmatched) != 1 || r.OpenShiftUnmatched[0].Name != "only-here" {
		t.Fatalf("%+v", r)
	}
	if r.Summary.VMwareVMs != 2 || r.Summary.Matched != 1 || r.Summary.Unmatched != 1 || r.Summary.OpenShiftUnmatched != 1 || r.Summary.ByMethod["name"] != 1 {
		t.Errorf("summary %+v", r.Summary)
	}
}

func TestAnEmptyUUIDOrMACNeverMatches(t *testing.T) {
	s := cluster(t, ocpVM{ns: "a", name: "x"}, ocpVM{ns: "a", name: "y"})
	r := check(t, s, vm("p", "SMBIOS UUID", "").nic(""))
	if len(r.Matched)+len(r.Ambiguous) != 0 || len(r.Unmatched) != 1 {
		t.Fatalf("%+v", r)
	}
}

func diffs(m migrationcheck.Matched) map[string][2]string {
	out := map[string][2]string{}
	for _, d := range m.Differences {
		out[d.Field] = [2]string{d.VMware, d.OpenShift}
	}
	return out
}

func TestAMatchedPairThatAgreesHasNoDifferences(t *testing.T) {
	s := cluster(t, ocpVM{ns: "a", name: "web", sockets: 2, cores: 2, memory: "8Gi", disks: []string{"50Gi", "10Gi"}, macs: []string{"00:50:56:aa:00:01"}})
	v := vm("web", "CPUs", "4", "Memory", "8192", "Disks", "2", "NICs", "1").with("vCPU", "Sockets", "2", "Cores p/s", "2").
		disk("Hard disk 1", "51200").disk("Hard disk 2", "10240").nic("00:50:56:AA:00:01")
	m := one(t, check(t, s, v))
	if len(m.Differences) != 0 {
		t.Errorf("%+v", m.Differences)
	}
}

func TestEachDifferenceNamesTheTwoValues(t *testing.T) {
	s := cluster(t, ocpVM{ns: "a", name: "web", sockets: 1, cores: 2, memory: "4Gi", disks: []string{"50Gi"}, macs: []string{"00:50:56:aa:00:01", "00:50:56:aa:00:09"}, osLabel: ""})
	v := vm("web", "CPUs", "4", "Memory", "8192", "Disks", "2", "NICs", "1", "Primary IP Address", "10.0.0.5",
		"OS according to the VMware Tools", "Microsoft Windows Server 2019").
		with("vCPU", "Sockets", "2", "Cores p/s", "2").
		disk("Hard disk 1", "51200").disk("Hard disk 2", "10240").nic("00:50:56:AA:00:01", "10.0.0.5")
	d := diffs(one(t, check(t, s, v)))
	want := map[string][2]string{
		"vCPUs":            {"4", "2"},
		"Sockets x cores":  {"2 x 2", "1 x 2"},
		"Memory (MiB)":     {"8192", "4096"},
		"Disk count":       {"2", "1"},
		"Disk sizes (MiB)": {"10240, 51200", "51200"},
		"NIC count":        {"1", "2"},
		"MAC addresses":    {"00:50:56:aa:00:01", "00:50:56:aa:00:01, 00:50:56:aa:00:09"},
	}
	for field, w := range want {
		got, ok := d[field]
		if !ok {
			t.Errorf("no difference for %s; got %v", field, d)
			continue
		}
		if got != w {
			t.Errorf("%s: %q, want %q", field, got, w)
		}
	}
}

func TestAValueTheClusterDoesNotKnowIsNamedAndNotFlagged(t *testing.T) {
	// The cluster knows a VM's addresses only while it runs and reports them.
	s := cluster(t, ocpVM{ns: "a", name: "web"})
	m := one(t, check(t, s, vm("web", "CPUs", "2", "Primary IP Address", "10.0.0.5")))
	if _, flagged := diffs(m)["IP addresses"]; flagged {
		t.Errorf("an address the cluster does not know was flagged: %+v", m.Differences)
	}
	if !slices.Contains(m.NotCompared, "IP addresses") {
		t.Errorf("not compared: %v", m.NotCompared)
	}
}

func TestAddressesTheClusterReportsAreComparedWithTheFile(t *testing.T) {
	s := cluster(t, ocpVM{ns: "a", name: "web", macs: []string{"00:50:56:aa:00:01"}, ips: []string{"10.0.0.7"}})
	m := one(t, check(t, s, vm("web", "Primary IP Address", "10.0.0.5").nic("00:50:56:aa:00:01", "10.0.0.5")))
	if got := diffs(m)["IP addresses"]; got != [2]string{"10.0.0.5", "10.0.0.7"} {
		t.Errorf("%v from %+v", got, m)
	}
}

func TestOnlyAChangeOfOSFamilyIsReported(t *testing.T) {
	s := cluster(t, ocpVM{ns: "a", name: "same", osLabel: "rhel9"}, ocpVM{ns: "a", name: "moved", osLabel: "windows2019"})
	r := check(t, s,
		vm("same", "VM ID", "v1", "OS according to the VMware Tools", "Red Hat Enterprise Linux 9.4 (Plow)"),
		vm("moved", "VM ID", "v2", "OS according to the VMware Tools", "Red Hat Enterprise Linux 9.4 (Plow)"))
	for _, m := range r.Matched {
		got, flagged := diffs(m)["Operating system"]
		if m.VMware == "same" && flagged {
			t.Errorf("same family flagged: %v", got)
		}
		if m.VMware == "moved" && (!flagged || got[0] != "Red Hat Enterprise Linux 9.4 (Plow)" || got[1] != "windows2019") {
			t.Errorf("a change of family: %v %v", flagged, got)
		}
	}
}

func TestChangeVmNameFollowsForkliftsOwnTests(t *testing.T) {
	// Cases and results are from kubev2v/forklift, pkg/controller/plan/util/utils_test.go.
	for in, want := range map[string]string{
		"----------------Vm!@#$%^&*()_+-Name/.is,';[]-CorREct-<>123----------------------": "vm-name.is-correct-123",
		"mtv.func.-.rhel.-...8.8":                     "mtv.func.rhel.8.8",
		".....mtv.func..-...............rhel.-...8.8": "mtv.func.rhel.8.8",
		"vm with spaces in name":                      "vm-with-spaces-in-name",
		"vm+with+plus+signs":                          "vm-with-plus-signs",
		"vm---with----multiple-----dashes":            "vm-with-multiple-dashes",
		"vm   +++with   ---mixed+++   ---characters":  "vm-with-mixed-characters",
		"vm*with*asterisk*characters":                 "vm-with-asterisk-characters",
		strings.Repeat("a", 73):                       strings.Repeat("a", 63),
	} {
		if got := migrationcheck.ChangeVmName(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
	if got := migrationcheck.ChangeVmName(".__."); !strings.HasPrefix(got, "vm-") {
		t.Errorf("an empty result becomes vm-<suffix>: %q", got)
	}
}

func TestALimitedSnapshotOnlyMatchesTheVMsItHolds(t *testing.T) {
	// A limited user's snapshot holds only their namespace. A VMware VM that the
	// cluster would match in another namespace is unmatched for them, and the
	// other namespace's VM is never named.
	s := cluster(t, ocpVM{ns: "team-a", name: "a-vm", serial: uuidA})
	r := check(t, s, vm("b-vm", "VM ID", "v1", "SMBIOS UUID", uuidB), vm("a-vm", "VM ID", "v2", "SMBIOS UUID", uuidA))
	if len(r.Matched) != 1 || len(r.Unmatched) != 1 || r.Unmatched[0].VMware != "b-vm" {
		t.Fatalf("%+v", r)
	}
	body, _ := json.Marshal(r)
	if strings.Contains(string(body), "team-b") {
		t.Error("another namespace appears in the report")
	}
}
