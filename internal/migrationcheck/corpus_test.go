package migrationcheck_test

import (
	"os"
	"testing"

	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/migrationcheck"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

func labSnapshot(t *testing.T) *snapshot.Snapshot {
	t.Helper()
	b, err := fixtures.ReadFile("../../fixtures/lab-2026-11-21.tar.gz")
	if err != nil {
		t.Fatal(err)
	}
	return b.Snapshot()
}

// A file written from the lab bundle's own VMs (their firmware serial as the BIOS
// UUID, their MAC addresses, their names changed) must match by UUID every VM
// whose serial is its own. The lab has six clones that share one serial: each
// of them fits all six, so each is ambiguous, never guessed. The lab bundle is
// sanitised, so this checks the shape MTV leaves on real objects, not real UUIDs.
func TestAFileWrittenFromTheLabBundleMatchesEveryVMByUUID(t *testing.T) {
	s := labSnapshot(t)
	macs := map[string][]string{}
	nics, _ := tables.Get("nics")
	for _, r := range nics.Rows(s) {
		key := r.Cells["namespace"].(string) + "/" + r.Cells["vm"].(string)
		if m, ok := r.Cells["mac"].(string); ok {
			macs[key] = append(macs[key], m)
		}
	}
	var vms []*rvVM
	serials := map[string]int{}
	for _, o := range s.VMs() {
		serials[o.Str("spec", "template", "spec", "domain", "firmware", "serial")]++
	}
	shared := 0
	for _, o := range s.VMs() {
		if serials[o.Str("spec", "template", "spec", "domain", "firmware", "serial")] > 1 {
			shared++
		}
	}
	for _, o := range s.VMs() {
		ns, name := o.Str("metadata", "namespace"), o.Str("metadata", "name")
		serial := o.Str("spec", "template", "spec", "domain", "firmware", "serial")
		if serial == "" {
			t.Fatalf("lab VM %s/%s has no firmware serial", ns, name)
		}
		v := vm("VMWARE-"+name, "VM ID", "vm-"+name, "SMBIOS UUID", serial, "CPUs", "2")
		for _, m := range macs[ns+"/"+name] {
			v.nic(m)
		}
		vms = append(vms, v)
	}
	f, err := migrationcheck.Parse(workbook(t, vms...))
	if err != nil {
		t.Fatal(err)
	}
	r := migrationcheck.Check(f, s)
	sum := r.Summary
	if len(vms) == 0 || shared == 0 || sum.Matched != len(vms)-shared || sum.ByMethod["BIOS UUID"] != len(vms)-shared ||
		sum.Ambiguous != shared || sum.Unmatched != 0 || sum.OpenShiftUnmatched != 0 {
		t.Fatalf("%d lab VMs, %d sharing a serial: %+v", len(vms), shared, sum)
	}
	t.Logf("lab bundle: %d VMs matched by BIOS UUID, %d ambiguous (clones with one serial)", sum.Matched, sum.Ambiguous)
}

// A real RVTools export (path in VIRTLENS_RVTOOLS_SAMPLE) against the lab bundle: it is another
// organisation's estate, so nothing should match, and every VM must land in
// exactly one list.
func TestTheOwnersSampleFileAgainstTheLabBundleAccountsForEveryVM(t *testing.T) {
	path := os.Getenv("VIRTLENS_RVTOOLS_SAMPLE")
	if path == "" {
		t.Skip("set VIRTLENS_RVTOOLS_SAMPLE to the path of an RVTools export to run this test")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	f, err := migrationcheck.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	r := migrationcheck.Check(f, labSnapshot(t))
	s := r.Summary
	if s.Matched+s.Ambiguous+s.Unmatched != len(f.VMs) {
		t.Fatalf("%d VMs but %+v", len(f.VMs), s)
	}
	findings := map[string]int{}
	for _, u := range r.Unmatched {
		for _, x := range u.Findings {
			findings[x.ID]++
		}
	}
	t.Logf("sample vs lab: %d VMware VMs (%d templates left out): matched %d, ambiguous %d, unmatched %d; %d lab VMs unmatched; findings %v",
		len(f.VMs), f.Templates, s.Matched, s.Ambiguous, s.Unmatched, s.OpenShiftUnmatched, findings)
}
