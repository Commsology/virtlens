package reports_test

import (
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/reports"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

func mustTable(t *testing.T, id string) tables.Table {
	t.Helper()
	tbl, ok := tables.Get(id)
	if !ok {
		t.Fatalf("no %s table", id)
	}
	return tbl
}

// Worked out by hand. Storage is the VM's provisioned storage (the vms table's), here from PVC-less VMs
// that set none, so every VM's storage is not known unless a data volume template gives it.
//
//	team-a: web (4 vCPUs, 8 GiB, running), db (8 vCPUs, 32 GiB, running), old (2 vCPUs, 4 GiB, stopped)
//	team-b: batch (2 vCPUs, 4 GiB, running)
//
// vCPUs and memory count the VMs that hold an instance (running, migrating, paused); the stopped one does not.
func showbackWorld(t *testing.T) world {
	t.Helper()
	w := world{}
	add := func(ns, name string, vcpus int, mem, storage string) {
		vm, vmi := runningVM(ns, name, vcpus, mem, "n1", "")
		if storage != "" {
			vm = strings.Replace(vm, `"spec":{"runStrategy":"Always",`, `"spec":{"runStrategy":"Always","dataVolumeTemplates":[{"metadata":{"name":"`+name+`-root"},"spec":{"storage":{"resources":{"requests":{"storage":"`+storage+`"}}}}}],`, 1)
			vm = strings.Replace(vm, `"domain":{`, `"volumes":[{"name":"root","dataVolume":{"name":"`+name+`-root"}}],"domain":{`, 1)
		}
		w.vms, w.vmis = append(w.vms, vm), append(w.vmis, vmi)
	}
	add("team-a", "web", 4, "8Gi", "100Gi")
	add("team-a", "db", 8, "32Gi", "500Gi")
	// Its only storage is a container disk, whose size VirtLens cannot read, so its storage is not known.
	old := strings.Replace(stoppedVM("team-a", "old", "2026-01-01T00:00:00Z", "2026-02-01T00:00:00Z"), `"domain":{`, `"volumes":[{"name":"ci","containerDisk":{"image":"quay.io/x/y"}}],"domain":{`, 1)
	w.vms = append(w.vms, old)
	add("team-b", "batch", 2, "4Gi", "50Gi")
	return w
}

func TestEachNamespaceAddsUpItsVMsVCPUsMemoryAndStorage(t *testing.T) {
	rows := showbackWorld(t).rows(t, "showback")
	if len(rows) != 2 {
		t.Fatalf("%d rows, want 2", len(rows))
	}
	a := rows["team-a"]
	if a["vms"] != int64(3) || a["vmsRunning"] != int64(2) {
		t.Errorf("team-a vms %v running %v", a["vms"], a["vmsRunning"])
	}
	if a["vcpus"] != int64(12) { // 4 + 8; the stopped VM's 2 are not held
		t.Errorf("team-a vcpus %v, want 12", a["vcpus"])
	}
	if a["memory"] != 40*gib { // 8 + 32 GiB
		t.Errorf("team-a memory %v, want 40 GiB", a["memory"])
	}
	b := rows["team-b"]
	if b["vms"] != int64(1) || b["vcpus"] != int64(2) || b["memory"] != 4*gib || b["storage"] != 50*gib {
		t.Errorf("team-b %v", b)
	}
}

func TestStorageIsNotKnownForANamespaceWhenAnyVMsStorageIsNotKnownAndTheCountSaysHowMany(t *testing.T) {
	// team-a's stopped VM sets no storage, so the namespace's total would read low if it were added up anyway.
	a := showbackWorld(t).rows(t, "showback")["team-a"]
	if a["storage"] != nil {
		t.Errorf("team-a storage = %v, want not known", a["storage"])
	}
	if a["storageUnknownVMs"] != int64(1) {
		t.Errorf("team-a storageUnknownVMs = %v, want 1", a["storageUnknownVMs"])
	}
	if got := showbackWorld(t).rows(t, "showback")["team-b"]["storageUnknownVMs"]; got != int64(0) {
		t.Errorf("team-b storageUnknownVMs = %v, want 0", got)
	}
}

func TestTheShowbackSummaryTotalsOnlyWhatIsKnown(t *testing.T) {
	r := showbackWorld(t).report(t, "showback")
	wantCard(t, r, "namespaces", 2)
	wantCard(t, r, "vms", 4)
	wantCard(t, r, "vcpus", 14)
	wantCard(t, r, "memory", 44*gib)
	wantUnknownCard(t, r, "storage", "1 VM")
}

func TestNoRatesMeansNoAmountsAndAnAmountIsNeverCalledABill(t *testing.T) {
	r := showbackWorld(t).report(t, "showback")
	if r.Amounts != nil {
		t.Errorf("amounts were worked out with no rate: %+v", r.Amounts)
	}
	rates := reports.Rates{Currency: "USD", VCPUMonth: f(10), MemoryGiBMonth: f(2), StorageGiBMonth: f(0.5)}
	w := showbackWorld(t)
	got, _ := reports.Build(w.snap(t), "showback", rates)
	if got.Amounts == nil || !strings.Contains(strings.ToLower(got.Amounts.Note), "not a bill") {
		t.Fatalf("amounts %+v", got.Amounts)
	}
}

func f(v float64) *float64 { return &v }

func TestAmountsAreRatesTimesTheCurrentAllocationAndANamespaceWithAnUnknownPartHasNoTotal(t *testing.T) {
	w := showbackWorld(t)
	rates := reports.Rates{Currency: "USD", VCPUMonth: f(10), MemoryGiBMonth: f(2), StorageGiBMonth: f(0.5)}
	r, _ := reports.Build(w.snap(t), "showback", rates)
	by := map[string]reports.Amount{}
	for _, a := range r.Amounts.Rows {
		by[a.Namespace] = a
	}
	// team-b: 2 vCPUs x 10 = 20; 4 GiB x 2 = 8; 50 GiB x 0.5 = 25; total 53.
	b := by["team-b"]
	if b.VCPU == nil || *b.VCPU != 20 || b.Memory == nil || *b.Memory != 8 || b.Storage == nil || *b.Storage != 25 || b.Total == nil || *b.Total != 53 {
		t.Errorf("team-b %+v", b)
	}
	// team-a: 12 x 10 = 120; 40 x 2 = 80; storage not known, so no total.
	a := by["team-a"]
	if a.VCPU == nil || *a.VCPU != 120 || a.Memory == nil || *a.Memory != 80 || a.Storage != nil || a.Total != nil {
		t.Errorf("team-a %+v", a)
	}
	if r.Amounts.Currency != "USD" {
		t.Errorf("currency %q", r.Amounts.Currency)
	}
	if r.Amounts.Total != nil {
		t.Errorf("a grand total was given while one namespace's is not known: %v", *r.Amounts.Total)
	}
}

func TestOnlyTheRatesGivenAreUsedAndTheOthersAreLeftOut(t *testing.T) {
	w := showbackWorld(t)
	r, _ := reports.Build(w.snap(t), "showback", reports.Rates{Currency: "EUR", VCPUMonth: f(1)})
	for _, a := range r.Amounts.Rows {
		if a.Memory != nil || a.Storage != nil {
			t.Errorf("an amount was worked out without a rate: %+v", a)
		}
		if a.Total == nil || a.VCPU == nil || *a.Total != *a.VCPU {
			t.Errorf("%s: total %v is not just the vCPU amount", a.Namespace, a.Total)
		}
	}
	if r.Amounts.Total == nil || *r.Amounts.Total != 14 {
		t.Errorf("grand total %v, want 14", r.Amounts.Total)
	}
}

func TestRatesFromTheFlagsAreTheDefaultAndTheRequestsOwnRatesReplaceThem(t *testing.T) {
	t.Cleanup(func() { _ = reports.Configure(reports.DefaultSettings()) })
	s := reports.DefaultSettings()
	s.Rates = reports.Rates{Currency: "GBP", VCPUMonth: f(3)}
	if err := reports.Configure(s); err != nil {
		t.Fatal(err)
	}
	w := showbackWorld(t)
	def, _ := reports.Build(w.snap(t), "showback", reports.Rates{})
	if def.Amounts == nil || def.Amounts.Currency != "GBP" {
		t.Fatalf("the flags' rates were not the default: %+v", def.Amounts)
	}
	over, _ := reports.Build(w.snap(t), "showback", reports.Rates{Currency: "JPY", VCPUMonth: f(100)})
	if over.Amounts.Currency != "JPY" || over.Amounts.Total == nil || *over.Amounts.Total != 1400 {
		t.Errorf("%+v", over.Amounts)
	}
}

func TestALimitedUsersShowbackCoversOnlyTheirNamespacesAndSaysSo(t *testing.T) {
	w := showbackWorld(t)
	w.vms, w.vmis = w.vms[3:], w.vmis[2:] // team-b only
	w.scope = snapshot.Scope{Namespaces: []string{"team-b"}}
	r := w.report(t, "showback")
	if !strings.Contains(r.Scope, "namespaces you can read") {
		t.Errorf("scope %q", r.Scope)
	}
	wantCard(t, r, "namespaces", 1)
	if rows := w.rows(t, "showback"); len(rows) != 1 || rows["team-a"] != nil {
		t.Errorf("rows %v", rows)
	}
}

func TestEveryReportTableIsRegisteredWithLinksThatLandOnAColumnThatTakesAnEqFilter(t *testing.T) {
	for _, id := range []string{"rightsize", "licence", "showback"} {
		tbl := mustTable(t, id)
		for _, c := range tbl.Columns {
			if c.Type != tables.TypeLink {
				continue
			}
			target := mustTable(t, c.LinkTable)
			tc, ok := target.Column(c.LinkColumn)
			if !ok || tc.Filter == tables.FilterNone || tc.Filter == tables.FilterRange {
				t.Errorf("%s.%s links to %s.%s which takes no eq filter", id, c.Key, c.LinkTable, c.LinkColumn)
			}
		}
	}
}

func TestAReportThatDoesNotExistIsNotFound(t *testing.T) {
	if _, ok := reports.Build(world{}.snap(t), "nonsense", reports.Rates{}); ok {
		t.Error("an unknown report was built")
	}
}

// A VM with a data volume and a container disk has a known storage that leaves the container disk out.
// The total counts the known part and the card says how many VMs have volumes it left out.
func TestTheStorageCardSaysHowManyVMsHaveVolumesItLeavesOut(t *testing.T) {
	w := leftOutWorld(t)
	c := cardOf(t, w.report(t, "showback"), "storage")
	if c.Value == nil || *c.Value != 600*gib+10*gib {
		t.Fatalf("storage card %+v, want the known 610 GiB", c)
	}
	if !strings.Contains(c.Note, "1 VM") || !strings.Contains(c.Note, "not in this total") {
		t.Errorf("the card's note %q must say 1 VM has volumes the total leaves out", c.Note)
	}
}

// The storage amount of a namespace is a rate times a lower bound when a VM has a disk with no readable
// size, so the note under the amounts must say so, or "not a bill" is the only warning.
func TestTheAmountsNoteSaysWhenStorageAmountsLeaveOutVMsDisks(t *testing.T) {
	rates := reports.Rates{Currency: "USD", StorageGiBMonth: f(0.5)}
	w := leftOutWorld(t)
	r, _ := reports.Build(w.snap(t), "showback", rates)
	if want := "Storage amounts leave out 1 VM's disk of a kind with no readable size"; !strings.Contains(r.Amounts.Note, want) {
		t.Errorf("note %q does not say %q", r.Amounts.Note, want)
	}
	two, _ := reports.Build(twoLeftOutWorld(t).snap(t), "showback", rates)
	if want := "Storage amounts leave out 2 VMs' disks of a kind with no readable size"; !strings.Contains(two.Amounts.Note, want) {
		t.Errorf("note %q does not say %q", two.Amounts.Note, want)
	}
	plain, _ := reports.Build(showbackWorld(t).snap(t), "showback", rates)
	if strings.Contains(plain.Amounts.Note, "leave out") {
		t.Errorf("note %q warns of a left-out disk where there is none", plain.Amounts.Note)
	}
}

// leftOutWorld is team-b with one VM that has a 10 GiB data volume and a container disk, beside team-a's two running VMs.
func leftOutWorld(t *testing.T) world {
	t.Helper()
	w := showbackWorld(t)
	w.vms = w.vms[:len(w.vms)-2] // drop team-a's stopped VM, whose storage is not known, and team-b's batch
	w.vmis = w.vmis[:len(w.vmis)-1]
	vm, vmi := runningVM("team-b", "ci", 2, "4Gi", "n1", "")
	vm = strings.Replace(vm, `"spec":{"runStrategy":"Always",`, `"spec":{"runStrategy":"Always","dataVolumeTemplates":[{"metadata":{"name":"ci-root"},"spec":{"storage":{"resources":{"requests":{"storage":"10Gi"}}}}}],`, 1)
	vm = strings.Replace(vm, `"domain":{`, `"volumes":[{"name":"root","dataVolume":{"name":"ci-root"}},{"name":"ci","containerDisk":{"image":"quay.io/x/y"}}],"domain":{`, 1)
	w.vms, w.vmis = append(w.vms, vm), append(w.vmis, vmi)
	return w
}

func twoLeftOutWorld(t *testing.T) world {
	t.Helper()
	w := leftOutWorld(t)
	vm, vmi := runningVM("team-b", "ci2", 2, "4Gi", "n1", "")
	vm = strings.Replace(vm, `"domain":{`, `"volumes":[{"name":"root","emptyDisk":{"capacity":"5Gi"}},{"name":"ci","hostDisk":{"path":"/x","type":"Disk"}}],"domain":{`, 1)
	w.vms, w.vmis = append(w.vms, vm), append(w.vmis, vmi)
	return w
}
