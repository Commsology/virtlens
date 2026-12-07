package migrationcheck_test

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/migrationcheck"
	"github.com/xuri/excelize/v2"
)

func TestParseReadsEachVMWithItsDisksAndNICs(t *testing.T) {
	data := workbook(t,
		vm("web-01", "SMBIOS UUID", "4220AAAA-0000-0000-0000-000000000001", "VM UUID", "5020BBBB-0000-0000-0000-000000000001",
			"CPUs", "4", "Memory", "8192", "Disks", "2", "NICs", "1", "Primary IP Address", "10.0.0.5",
			"OS according to the configuration file", "Red Hat Enterprise Linux 9 (64-bit)",
			"OS according to the VMware Tools", "Red Hat Enterprise Linux 9.4 (Plow)",
			"CBT", "True", "Consolidation Needed", "True", "FT State", "notConfigured").
			with("vCPU", "Sockets", "2", "Cores p/s", "2", "Hot Add", "True", "Hot Remove", "False").
			with("vMemory", "Hot Add", "True").
			disk("Hard disk 1", "51200").disk("Hard disk 2", "10240", "Raw", "True", "Disk Mode", "independent_persistent", "Sharing mode", "sharingMultiWriter").
			nic("00:50:56:AA:00:01", "10.0.0.5"),
		vm("tmpl", "Template", "True"),
	)
	f, err := migrationcheck.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if f.Templates != 1 || len(f.VMs) != 1 {
		t.Fatalf("templates %d, VMs %d; want 1 and 1", f.Templates, len(f.VMs))
	}
	v := f.VMs[0]
	if v.Name != "web-01" || v.BIOSUUID != "4220AAAA-0000-0000-0000-000000000001" || v.InstanceUUID != "5020BBBB-0000-0000-0000-000000000001" {
		t.Errorf("identity: %+v", v)
	}
	if v.CPUs != 4 || v.Sockets != 2 || v.CoresPerSocket != 2 || v.MemoryMiB != 8192 || v.DiskCount != 2 || v.PrimaryIP != "10.0.0.5" {
		t.Errorf("sizes: %+v", v)
	}
	if !v.CPUHotAdd || v.CPUHotRemove || !v.MemoryHotAdd || !v.ConsolidationNeeded || v.CBT != "True" || v.FTState != "notConfigured" {
		t.Errorf("flags: %+v", v)
	}
	if len(v.Disks) != 2 || v.Disks[0].CapacityMiB != 51200 || v.Disks[0].Raw || !v.Disks[1].Raw ||
		v.Disks[1].Mode != "independent_persistent" || v.Disks[1].Sharing != "sharingMultiWriter" {
		t.Errorf("disks: %+v", v.Disks)
	}
	if len(v.NICs) != 1 || v.NICs[0].MAC != "00:50:56:AA:00:01" || v.NICs[0].Adapter != "Vmxnet3" || len(v.NICs[0].IPs) != 1 || v.NICs[0].IPs[0] != "10.0.0.5" {
		t.Errorf("nics: %+v", v.NICs)
	}
}

func TestParseKeepsTwoVMsWithOneNameApartBySheetKey(t *testing.T) {
	a := vm("dup", "VM ID", "vm-1", "CPUs", "1").disk("Hard disk 1", "100")
	b := vm("dup", "VM ID", "vm-2", "CPUs", "2").disk("Hard disk 1", "200").disk("Hard disk 2", "300")
	f, err := migrationcheck.Parse(workbook(t, a, b))
	if err != nil {
		t.Fatal(err)
	}
	if len(f.VMs) != 2 || len(f.VMs[0].Disks) != 1 || len(f.VMs[1].Disks) != 2 {
		t.Fatalf("%+v", f.VMs)
	}
}

func TestParseCountsSnapshotsAndUSBDevicesPerVM(t *testing.T) {
	a := vm("a", "VM ID", "vm-1")
	a.snaps, a.usb = 2, 1
	f, err := migrationcheck.Parse(workbook(t, a, vm("b", "VM ID", "vm-2")))
	if err != nil {
		t.Fatal(err)
	}
	if f.VMs[0].Snapshots != 2 || f.VMs[0].USB != 1 || f.VMs[1].Snapshots != 0 {
		t.Fatalf("%+v", f.VMs)
	}
}

func TestParseRefusesAFileThatIsNotAnRVToolsWorkbook(t *testing.T) {
	notXLSX := []byte("this is not a workbook")
	if _, err := migrationcheck.Parse(notXLSX); err == nil {
		t.Error("a text file was accepted")
	}
	f := excelize.NewFile()
	_ = f.SetCellStr("Sheet1", "A1", "Hello")
	b, _ := f.WriteToBuffer()
	_, err := migrationcheck.Parse(b.Bytes())
	if err == nil || !strings.Contains(err.Error(), "vInfo") {
		t.Errorf("a workbook with no vInfo sheet: %v", err)
	}
}

func TestParseOfAnEmptyVInfoSaysSo(t *testing.T) {
	if _, err := migrationcheck.Parse(workbook(t)); err == nil || !strings.Contains(err.Error(), "no VMs") {
		t.Errorf("error %v", err)
	}
}

// excelize writes a worksheet or the shared strings larger than its default
// limit (16 MiB) to a temporary file. Parse must not let that happen.
func TestParseWritesNoFileEvenForALargeWorkbook(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	var vms []*rvVM
	for i := range 700 {
		// Each note is different, so the shared-strings part holds all of them.
		note := fmt.Sprintf("%06d", i) + strings.Repeat("x", 30000)
		vms = append(vms, vm(fmt.Sprintf("vm-%d", i), "VM ID", fmt.Sprintf("vm-%d", i), "Annotation", note))
	}
	data := workbook(t, vms...)
	if _, err := migrationcheck.Parse(data); err != nil {
		t.Fatal(err)
	}
	left, _ := os.ReadDir(tmp)
	if len(left) != 0 {
		t.Fatalf("Parse left %d file(s) in the temporary directory: %v", len(left), left[0].Name())
	}
}

func TestParseReadsTheOwnersSampleFile(t *testing.T) {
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
	if len(f.VMs) == 0 {
		t.Fatal("no VMs read from the sample file")
	}
	disks, nics := 0, 0
	for _, v := range f.VMs {
		disks += len(v.Disks)
		nics += len(v.NICs)
	}
	if disks == 0 || nics == 0 {
		t.Errorf("%d VMs but %d disks and %d NICs", len(f.VMs), disks, nics)
	}
	t.Logf("sample file: %d VMs, %d templates, %d disks, %d NICs", len(f.VMs), f.Templates, disks, nics)
}
