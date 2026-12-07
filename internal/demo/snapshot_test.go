package demo_test

import (
	"reflect"
	"testing"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/tables"
)

func TestSnapshotIsDeterministicAndFillsTheVMsTable(t *testing.T) {
	a, b := demo.Snapshot(), demo.Snapshot()
	if !reflect.DeepEqual(a, b) {
		t.Fatal("demo snapshot changes between calls")
	}
	tbl, _ := tables.Get("vms")
	rows := tbl.Rows(a)
	if len(rows) < 26 {
		t.Fatalf("%d VMs; the default page is 25, so the demo must need a second page", len(rows))
	}
	seen := map[string]map[string]bool{}
	nulls := map[string]bool{}
	for _, r := range rows {
		for _, k := range []string{"namespace", "status", "agent", "node", "os"} {
			if seen[k] == nil {
				seen[k] = map[string]bool{}
			}
			if v, ok := r.Cells[k].(string); ok {
				seen[k][v] = true
			}
		}
		for k, v := range r.Cells {
			if v == nil {
				nulls[k] = true
			}
		}
	}
	for _, c := range []struct {
		col  string
		want []string
	}{
		{"status", []string{"Running", "Stopped", "Paused", "ErrorUnschedulable"}},
		{"agent", []string{"Connected", "Not connected"}},
	} {
		for _, w := range c.want {
			if !seen[c.col][w] {
				t.Errorf("no %s with value %q in the demo", c.col, w)
			}
		}
	}
	if len(seen["namespace"]) < 3 || len(seen["node"]) < 3 {
		t.Errorf("demo spans %d namespaces and %d nodes", len(seen["namespace"]), len(seen["node"]))
	}
	for _, k := range []string{"node", "ip", "agent", "vcpus", "memory", "os"} {
		if !nulls[k] {
			t.Errorf("no VM in the demo has an unknown %s; the dash state would never show", k)
		}
	}
}

func TestSnapshotHasAVMWhoseRunningCPUsDifferFromItsConfiguredOnes(t *testing.T) {
	s := demo.Snapshot()
	for _, vm := range s.VMs() {
		vmi := s.VMI(vm.Str("metadata", "namespace"), vm.Str("metadata", "name"))
		if vmi == nil {
			continue
		}
		cfg, _ := vm.Map("spec", "template", "spec", "domain", "cpu").Int("sockets")
		run, _ := vmi.Map("status", "currentCPUTopology").Int("sockets")
		if cfg != 0 && run != 0 && cfg != run {
			return
		}
	}
	t.Fatal("no hot-plugged VM: the demo cannot show running and configured facts differing")
}
