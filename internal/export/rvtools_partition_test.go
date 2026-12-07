package export_test

import (
	"fmt"
	"testing"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/tables"
)

func TestVPartitionHasOneRowPerGuestFileSystemInRVToolsUnits(t *testing.T) {
	snap := demo.Snapshot()
	f := buildRV(t, snap)
	rs := rows(t, f, "vPartition")
	head := rs[0]
	col := func(h string) int {
		for i, x := range head {
			if x == h {
				return i
			}
		}
		t.Fatalf("vPartition has no %q", h)
		return -1
	}
	vmCol, power, disk, capacity, consumed, free, freePct := col("VM"), col("Powerstate"), col("Disk"), col("Capacity MiB"), col("Consumed MiB"), col("Free MiB"), col("Free %")

	tb, _ := tables.Get("partitions")
	var want []tables.Row
	for _, r := range tb.Select(snap, tables.Query{}) {
		if r.Cells["mountPoint"] != nil {
			want = append(want, r)
		}
	}
	if len(want) < 10 {
		t.Fatalf("only %d file systems in the demo", len(want))
	}
	if len(rs)-1 != len(want) {
		t.Fatalf("vPartition has %d rows, the table has %d file systems (a VM with a note and no file system is not a row)", len(rs)-1, len(want))
	}
	vmsTable, _ := tables.Get("vms")
	spread := map[string]int{}
	state := map[string]string{}
	for _, v := range vmsTable.Select(snap, tables.Query{}) {
		n, _ := v.Cells["name"].(string)
		ns, _ := v.Cells["namespace"].(string)
		st, _ := v.Cells["status"].(string)
		spread[n]++
		state[ns+"/"+n] = st
	}
	words := map[string]string{"Running": "poweredOn", "Migrating": "poweredOn", "Stopped": "poweredOff", "Paused": "suspended"}
	got := map[string][]string{}
	for _, r := range rs[1:] {
		got[cell(r, vmCol)+"|"+cell(r, disk)] = r
	}
	sawWindows := false
	for _, w := range want {
		vm, _ := w.Cells["vm"].(string)
		mount, _ := w.Cells["mountPoint"].(string)
		label := vm
		if spread[vm] > 1 {
			ns, _ := w.Cells["namespace"].(string)
			label = vm + " (" + ns + ")"
		}
		r := got[label+"|"+mount]
		if r == nil {
			t.Errorf("%s %s is missing from vPartition", label, mount)
			continue
		}
		total, used, fr := w.Cells["capacity"].(int64), w.Cells["used"].(int64), w.Cells["free"].(int64)
		if cell(r, capacity) != fmt.Sprint((total+(1<<19))>>20) || cell(r, consumed) != fmt.Sprint((used+(1<<19))>>20) || cell(r, free) != fmt.Sprint((fr+(1<<19))>>20) {
			t.Errorf("%s %s: sizes %d/%d/%d bytes are %q/%q/%q MiB", vm, mount, total, used, fr, cell(r, capacity), cell(r, consumed), cell(r, free))
		}
		pct := float64(w.Cells["freePct"].(int64)) / 100
		if cell(r, freePct) != fmt.Sprint(pct) {
			t.Errorf("%s %s: free %% is %q, want %v", vm, mount, cell(r, freePct), pct)
		}
		ns, _ := w.Cells["namespace"].(string)
		if cell(r, power) != words[state[ns+"/"+vm]] {
			t.Errorf("%s: powerstate %q, want %q", vm, cell(r, power), words[state[ns+"/"+vm]])
		}
		sawWindows = sawWindows || mount == `C:\`
	}
	if !sawWindows {
		t.Error(`no C:\ row: Disk must be the mount point, as RVTools writes it for Windows`)
	}
}
