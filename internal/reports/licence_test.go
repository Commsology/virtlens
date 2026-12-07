package reports_test

import (
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

const (
	// A bare metal ROVS worker whose profile and hyper-threading label give 32 physical cores.
	metalNode = `{"metadata":{"name":"n1","labels":{"node.kubernetes.io/instance-type":"mx3d.metal.64x512","feature.node.kubernetes.io/cpu-hardware_multithreading":"true"}},"status":{"capacity":{"cpu":"64","memory":"512Gi"},"allocatable":{"cpu":"63500m","memory":"500Gi"}}}`
	// A worker with nothing to work the cores out from.
	plainNode = `{"metadata":{"name":"n2","labels":{}},"status":{"capacity":{"cpu":"16","memory":"64Gi"},"allocatable":{"cpu":"15500m","memory":"60Gi"}}}`
	// A worker whose label says hyper-threading is off.
	noHTNode = `{"metadata":{"name":"n3","labels":{"node.kubernetes.io/instance-type":"mx3d.metal.64x512","feature.node.kubernetes.io/cpu-hardware_multithreading":"false"}},"status":{"capacity":{"cpu":"64","memory":"512Gi"},"allocatable":{"cpu":"63500m","memory":"500Gi"}}}`
)

// Worked out by hand.
//
//	n1: win-1 (Windows Server 2022, 8 vCPUs), rhel-1 (RHEL 9.6, 4 vCPUs)         -> 2 VMs, 1 Windows with 8 vCPUs, 1 RHEL
//	n2: rhel-2 (annotation rhel9, 2 vCPUs, no guest agent), win-2 (annotation windows2k19, 6 vCPUs) -> 2 VMs, 1 Windows with 6 vCPUs, 1 RHEL
//	n3: ubuntu-1 (4 vCPUs)                                                       -> 1 VM, 0 Windows
//	stopped win-off (annotation windows2k22) is on no node
func licenceWorld(t *testing.T) world {
	t.Helper()
	w := world{nodes: []string{metalNode, plainNode, noHTNode}}
	add := func(ns, name string, vcpus int, node, osName, annotation string) {
		vm, vmi := runningVM(ns, name, vcpus, "8Gi", node, osName)
		if annotation != "" {
			vm = strings.Replace(vm, `"spec":{`, `"spec":{"__":0,`, 1)
			vm = strings.Replace(vm, `"template":{"spec"`, `"template":{"metadata":{"annotations":{"vm.kubevirt.io/os":"`+annotation+`"}},"spec"`, 1)
			vm = strings.Replace(vm, `"__":0,`, "", 1)
		}
		w.vms, w.vmis = append(w.vms, vm), append(w.vmis, vmi)
	}
	add("a", "win-1", 8, "n1", "Windows Server 2022 Standard", "")
	add("a", "rhel-1", 4, "n1", "Red Hat Enterprise Linux 9.6 (Plow)", "")
	add("a", "rhel-2", 2, "n2", "", "rhel9")
	add("a", "win-2", 6, "n2", "", "windows2k19")
	add("a", "ubuntu-1", 4, "n3", "Ubuntu 24.04.2 LTS", "")
	off := strings.Replace(stoppedVM("a", "win-off", "2026-01-01T00:00:00Z", "2026-10-01T00:00:00Z"), `"template":{"spec"`, `"template":{"metadata":{"annotations":{"vm.kubevirt.io/os":"windows2k22"}},"spec"`, 1)
	w.vms = append(w.vms, off)
	return w
}

func TestEachNodeCountsTheVMsPlacedOnItAndTheWindowsAndRHELOnes(t *testing.T) {
	rows := licenceWorld(t).rows(t, "licence")
	want := map[string]map[string]int64{
		"n1": {"vms": 2, "vcpus": 12, "windowsVMs": 1, "windowsVCPUs": 8, "rhelVMs": 1},
		"n2": {"vms": 2, "vcpus": 8, "windowsVMs": 1, "windowsVCPUs": 6, "rhelVMs": 1},
		"n3": {"vms": 1, "vcpus": 4, "windowsVMs": 0, "windowsVCPUs": 0, "rhelVMs": 0},
	}
	for node, cols := range want {
		for k, v := range cols {
			if got := rows[node][k]; got != v {
				t.Errorf("%s %s = %v, want %d", node, k, got, v)
			}
		}
	}
}

func TestSocketsAreNeverKnownAndCoresOnlyWhereTheNodeTableCanWorkThemOut(t *testing.T) {
	rows := licenceWorld(t).rows(t, "licence")
	for node, cores := range map[string]any{"n1": int64(32), "n2": nil, "n3": int64(64)} {
		if rows[node]["cores"] != cores {
			t.Errorf("%s cores = %v, want %v", node, rows[node]["cores"], cores)
		}
		if rows[node]["sockets"] != nil {
			t.Errorf("%s sockets = %v, want not known: no source gives them", node, rows[node]["sockets"])
		}
	}
}

func TestHyperThreadingIsTheNodesOwnLabelOrNotKnown(t *testing.T) {
	rows := licenceWorld(t).rows(t, "licence")
	want := map[string]any{"n1": "Yes", "n2": nil, "n3": "No"}
	for node, v := range want {
		if rows[node]["hyperthreading"] != v {
			t.Errorf("%s hyperthreading = %v, want %v", node, rows[node]["hyperthreading"], v)
		}
	}
}

func TestTheLicenceSummaryIsACountAndSaysWhatItCannotKnow(t *testing.T) {
	r := licenceWorld(t).report(t, "licence")
	wantCard(t, r, "nodes", 3)
	// The cores of one node are not known, so no total is given: a total that left it out would read as the whole.
	wantUnknownCard(t, r, "cores", "1 of 3 nodes")
	wantUnknownCard(t, r, "sockets", "no source")
	wantCard(t, r, "windows-vms", 3)    // win-1, win-2 and the stopped win-off
	wantCard(t, r, "windows-vcpus", 14) // the ones placed on nodes: 8 + 6
	wantCard(t, r, "rhel-vms", 2)
	for _, c := range r.Summary.Cards {
		low := strings.ToLower(c.Label + " " + c.Note + " " + c.Reason)
		if strings.Contains(low, "you need") || strings.Contains(low, "licences required") || strings.Contains(low, "licenses required") {
			t.Errorf("card %s makes a licensing judgement: %q", c.ID, low)
		}
	}
}

func TestWhenEveryNodesCoresAreKnownTheSummaryAddsThemUp(t *testing.T) {
	w := licenceWorld(t)
	w.nodes = []string{metalNode, noHTNode}
	wantCard(t, w.report(t, "licence"), "cores", 96) // 32 + 64
}

func TestGuestOSCountsListEveryVMOnceIncludingTheOnesWithNoOSKnown(t *testing.T) {
	r := licenceWorld(t).report(t, "licence")
	var list []struct {
		Label string
		Value int64
	}
	for _, l := range r.Summary.Lists {
		if l.ID == "guest-os" {
			for _, row := range l.Rows {
				list = append(list, struct {
					Label string
					Value int64
				}{row.Label, row.Value})
			}
		}
	}
	got := map[string]int64{}
	var total int64
	for _, row := range list {
		got[row.Label] = row.Value
		total += row.Value
	}
	want := map[string]int64{
		"Windows Server 2022 Standard": 1, "Red Hat Enterprise Linux 9.6 (Plow)": 1, "rhel9": 1, "windows2k19": 1, "Ubuntu 24.04.2 LTS": 1, "windows2k22": 1,
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("guest OS %q = %d, want %d (all %v)", k, got[k], v, got)
		}
	}
	if total != 6 {
		t.Errorf("the list counts %d VMs, want 6", total)
	}
}

func TestAVMWithNoKnownOSIsCountedAsNotKnownAndNeverAsWindowsOrRHEL(t *testing.T) {
	w := world{nodes: []string{plainNode}}
	vm, vmi := runningVM("a", "mystery", 2, "4Gi", "n2", "")
	w.vms, w.vmis = []string{vm}, []string{vmi}
	r := w.report(t, "licence")
	wantUnknownCard(t, r, "windows-vms", "no known guest OS")
	wantUnknownCard(t, r, "rhel-vms", "no known guest OS")
	found := false
	for _, l := range r.Summary.Lists {
		for _, row := range l.Rows {
			found = found || (l.ID == "guest-os" && row.Label == "Not known" && row.Value == 1)
		}
	}
	if !found {
		t.Errorf("no 'Not known' guest OS row: %+v", r.Summary.Lists)
	}
}

func TestAUserWhoMayNotListNodesSeesTheLicenceTableRefused(t *testing.T) {
	w := licenceWorld(t)
	w.scope = snapshot.Scope{FullRead: false, Namespaces: []string{"a"}, Refusals: []snapshot.Refusal{{Resource: snapshot.ResNodes, Verb: "list"}}}
	w.nodes = nil
	tbl := mustTable(t, "licence")
	if st := tbl.State(w.snap(t)); st.Kind != "refused" || !strings.Contains(st.Message, "nodes") {
		t.Errorf("state %+v", st)
	}
}

func TestALimitedUsersLicenceCountsSayTheyCoverOnlyTheirNamespaces(t *testing.T) {
	w := licenceWorld(t)
	w.scope = snapshot.Scope{Namespaces: []string{"a"}}
	r := w.report(t, "licence")
	if !strings.Contains(r.Scope, "namespaces you can read") {
		t.Errorf("scope %q", r.Scope)
	}
	st := mustTable(t, "licence").State(w.snap(t))
	if !strings.Contains(st.Message, "namespaces you can read") {
		t.Errorf("table note %q", st.Message)
	}
	for _, c := range r.Summary.Cards {
		if c.ID == "windows-vms" && !strings.Contains(c.Note, "namespaces you can read") {
			t.Errorf("windows card note %q", c.Note)
		}
	}
}
