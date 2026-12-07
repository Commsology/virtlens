package migrationcheck_test

import (
	"bytes"
	"fmt"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/migrationcheck"
	"github.com/xuri/excelize/v2"
)

// measure runs fn and returns how long it took and how many bytes it allocated.
func measure(fn func()) (time.Duration, uint64) {
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	start := time.Now()
	fn()
	d := time.Since(start)
	runtime.ReadMemStats(&after)
	return d, after.TotalAlloc - before.TotalAlloc
}

func TestAFileWithMoreThan10000VMsIsRefusedQuicklyAndWithBoundedMemory(t *testing.T) {
	var vms []*rvVM
	for i := range migrationcheck.MaxVMs + 1 {
		vms = append(vms, vm(fmt.Sprintf("vm-%d", i), "VM ID", fmt.Sprintf("vm-%d", i)))
	}
	data := workbook(t, vms...)
	var err error
	d, alloc := measure(func() { _, err = migrationcheck.Parse(data) })
	if err == nil || !strings.Contains(err.Error(), "10 000 VMs") {
		t.Fatalf("error %v", err)
	}
	// About 1 s normally; the race detector makes it several times slower. A file
	// with a million rows took 39 s before the limits.
	if d > 15*time.Second || alloc > 200<<20 {
		t.Errorf("refusing took %v and allocated %d MiB", d, alloc>>20)
	}
}

// A small file can hold a million rows: the reviewer's file was 5.7 MB. The
// worksheet is refused by the check's row limit after about 250 000 rows (it was refused
// from the zip headers while the expanded limit was 64 MiB).
func TestAMillionRowSheetIsRefusedQuicklyAndWithBoundedMemory(t *testing.T) {
	f := excelize.NewFile()
	sw, err := f.NewStreamWriter("Sheet1")
	if err != nil {
		t.Fatal(err)
	}
	_ = sw.SetRow("A1", []any{"VM"})
	for i := 2; i <= 1_200_000; i++ {
		cell, _ := excelize.CoordinatesToCellName(1, i)
		_ = sw.SetRow(cell, []any{"v"})
	}
	_ = sw.Flush()
	_ = f.SetSheetName("Sheet1", "vInfo")
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	var perr error
	d, alloc := measure(func() { _, perr = migrationcheck.Parse(buf.Bytes()) })
	if perr == nil {
		t.Fatal("a million-row sheet was accepted")
	}
	// About 1 s normally; the race detector on a busy machine makes it ten times slower.
	if d > 20*time.Second || alloc > 300<<20 {
		t.Errorf("refusing took %v and allocated %d MiB (file %d KiB)", d, alloc>>20, buf.Len()>>10)
	}
}

func TestTheFileSaysRoughlyHowMuchMemoryItHolds(t *testing.T) {
	small, _ := migrationcheck.Parse(workbook(t, vm("a").disk("d", "1")))
	var vms []*rvVM
	for i := range 200 {
		vms = append(vms, vm(fmt.Sprintf("vm-%d", i), "VM ID", fmt.Sprint(i)).disk("d", "1").nic("00:50:56:00:00:01"))
	}
	big, _ := migrationcheck.Parse(workbook(t, vms...))
	if small.ApproxBytes() <= 0 || big.ApproxBytes() < 50*small.ApproxBytes() {
		t.Errorf("small %d, big %d", small.ApproxBytes(), big.ApproxBytes())
	}
}
