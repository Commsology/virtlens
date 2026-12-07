package reports_test

import (
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/reports"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

// blindVM is a running VM that no source gives a vCPU count for: its template, its instance and its
// instance's topology say nothing about CPUs.
func blindVM(ns, name, node, osName string) (vm, vmi string) {
	vm, vmi = runningVM(ns, name, 4, "8Gi", node, osName)
	vm = strings.Replace(vm, `"cpu":{"sockets":4,"cores":1,"threads":1},`, "", 1)
	vmi = strings.Replace(vmi, `"currentCPUTopology":{"sockets":4,"cores":1,"threads":1},`, "", 1)
	return vm, vmi
}

// n1 holds a known Windows VM and a Windows VM with no vCPU figure; n2 holds a VM with a vCPU count and no
// guest OS. Every one is in namespace a.
func unknownWorld(t *testing.T) world {
	t.Helper()
	w := world{nodes: []string{metalNode, plainNode}}
	add := func(vm, vmi string) { w.vms, w.vmis = append(w.vms, vm), append(w.vmis, vmi) }
	add(runningVM("a", "win-ok", 4, "8Gi", "n1", "Windows Server 2022 Standard"))
	add(blindVM("a", "win-blind", "n1", "Windows Server 2022 Standard"))
	add(runningVM("a", "mystery", 2, "4Gi", "n2", ""))
	return w
}

func TestShowbackDoesNotAddAVMWithNoVCPUsAsZeroAndSaysHowManyAreLeftOut(t *testing.T) {
	w := unknownWorld(t)
	row := w.rows(t, "showback")["a"]
	if row["vcpus"] != nil {
		t.Errorf("namespace vcpus = %v, want not known", row["vcpus"])
	}
	if row["vcpusUnknownVMs"] != int64(1) {
		t.Errorf("vcpusUnknownVMs = %v, want 1", row["vcpusUnknownVMs"])
	}
	r := w.report(t, "showback")
	wantUnknownCard(t, r, "vcpus", "has no known vCPUs")
	r, _ = reports.Build(w.snap(t), "showback", reports.Rates{Currency: "USD", VCPUMonth: f(10)})
	if r.Amounts == nil || r.Amounts.Rows[0].VCPU != nil || r.Amounts.Rows[0].Total != nil || r.Amounts.Total != nil {
		t.Errorf("amounts priced a namespace whose vCPUs are not known: %+v", r.Amounts)
	}
}

func TestLicenceDoesNotAddAVMWithNoVCPUsAsZeroAndSaysHowManyAreLeftOut(t *testing.T) {
	w := unknownWorld(t)
	rows := w.rows(t, "licence")
	n1, n2 := rows["n1"], rows["n2"]
	if n1["vcpus"] != nil || n1["windowsVCPUs"] != nil {
		t.Errorf("n1 vcpus %v windowsVCPUs %v, want not known", n1["vcpus"], n1["windowsVCPUs"])
	}
	if n1["vcpusUnknownVMs"] != int64(1) || n1["windowsVMs"] != int64(2) {
		t.Errorf("n1 vcpusUnknownVMs %v windowsVMs %v", n1["vcpusUnknownVMs"], n1["windowsVMs"])
	}
	if n2["vcpus"] != int64(2) || n2["vcpusUnknownVMs"] != int64(0) {
		t.Errorf("n2 vcpus %v unknown %v", n2["vcpus"], n2["vcpusUnknownVMs"])
	}
	if n2["osUnknownVMs"] != int64(1) || n1["osUnknownVMs"] != int64(0) {
		t.Errorf("osUnknownVMs n1 %v n2 %v, want 0 and 1", n1["osUnknownVMs"], n2["osUnknownVMs"])
	}
	r := w.report(t, "licence")
	wantUnknownCard(t, r, "windows-vcpus", "has no known vCPUs")
}

func TestLicenceNamesTheVMsWhoseGuestSystemCouldNotBeReadInsteadOfCountingThemAsNeither(t *testing.T) {
	r := unknownWorld(t).report(t, "licence")
	for _, id := range []string{"windows-vms", "rhel-vms"} {
		if n := cardOf(t, r, id).Note; !strings.Contains(n, "1 VM has no known guest OS") {
			t.Errorf("card %s note %q does not say how many VMs were not classified", id, n)
		}
	}
}

func TestLicenceGuestOSListIsNotKnownAndNotEmptyWhenTheVMsCouldNotBeRead(t *testing.T) {
	w := unknownWorld(t)
	w.missing, w.vms, w.vmis = []string{snapshot.ResVMs}, nil, nil
	for _, l := range w.report(t, "licence").Summary.Lists {
		if l.ID != "guest-os" {
			continue
		}
		if len(l.Rows) != 0 || l.Reason == "" {
			t.Errorf("unreadable VMs: rows %v reason %q, want no rows and a reason", l.Rows, l.Reason)
		}
		return
	}
	t.Error("no guest-os list")
}

func TestTheDemoWithAVMLackingVCPUsAndAnotherLackingAnOSReportsNotKnownNeverZero(t *testing.T) {
	s := demo.Snapshot()
	nodes := s.Nodes()
	node := nodes[0].Str("metadata", "name")
	w := world{}
	bvm, bvmi := blindVM("hostile", "blind", node, "Windows Server 2022 Standard")
	mvm, mvmi := runningVM("hostile", "mystery", 2, "4Gi", node, "")
	w.vms, w.vmis = []string{bvm, mvm}, []string{bvmi, mvmi}
	extra := w.snap(t)
	hostile := &snapshot.Snapshot{TakenAt: s.TakenAt, Scope: s.Scope, Missing: s.Missing, Objects: map[string][]snapshot.Object{}}
	for k, v := range s.Objects {
		hostile.Objects[k] = v
	}
	hostile.Objects[snapshot.ResVMs] = append(append([]snapshot.Object{}, s.VMs()...), extra.VMs()...)
	hostile.Objects[snapshot.ResVMIs] = append(append([]snapshot.Object{}, s.VMIs()...), extra.VMIs()...)

	sb, _ := tables.Get("showback")
	for _, r := range sb.Rows(hostile) {
		if r.ID == "hostile" && (r.Cells["vcpus"] != nil || r.Cells["vcpusUnknownVMs"] != int64(1)) {
			t.Errorf("showback hostile namespace: %v", r.Cells)
		}
	}
	lic, _ := tables.Get("licence")
	for _, r := range lic.Rows(hostile) {
		if r.ID == node && (r.Cells["vcpus"] != nil || r.Cells["windowsVCPUs"] != nil || r.Cells["osUnknownVMs"].(int64) < 1) {
			t.Errorf("licence demo node %s: %v", node, r.Cells)
		}
	}
	rep, _ := reports.Build(hostile, reports.Licence, reports.Rates{})
	wantUnknownCard(t, rep, "windows-vcpus", "no known vCPUs")
	rep, _ = reports.Build(hostile, reports.Showback, reports.Rates{})
	wantUnknownCard(t, rep, "vcpus", "no known vCPUs")
}

// Dropping the guard in amountsOf (pricing 0 vCPUs when they are not known) prices the namespace at the
// other parts alone: with only a vCPU rate it would show 0.00 where the amount is not known.
func TestAnAmountIsNotKnownForANamespaceWhoseVCPUsAreNotKnownEvenWithOnlyAVCPURate(t *testing.T) {
	r, _ := reports.Build(unknownWorld(t).snap(t), "showback", reports.Rates{Currency: "USD", VCPUMonth: f(10)})
	if r.Amounts == nil || len(r.Amounts.Rows) != 1 {
		t.Fatalf("amounts %+v", r.Amounts)
	}
	row := r.Amounts.Rows[0]
	if row.VCPU != nil || row.Total != nil || r.Amounts.Total != nil {
		t.Errorf("a namespace with a VM of no known vCPUs was priced: vcpu %v total %v grand %v", row.VCPU, row.Total, r.Amounts.Total)
	}
}
