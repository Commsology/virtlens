package tables_test

import (
	"net/url"
	"testing"

	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

// A VM's MAC address and the storage class of its disks are cells of the NICs and
// Disks tables, not of the VMs table. The VMs table's search must still find them.
func vmSearchSnapshot(t *testing.T) *snapshot.Snapshot {
	vm := func(name, mac, class string) string {
		return `{"metadata":{"name":"` + name + `","namespace":"prod"},"status":{"printableStatus":"Running"},
		 "spec":{"template":{"spec":{"domain":{"devices":{"interfaces":[{"name":"default","macAddress":"` + mac + `"}],
		 "disks":[{"name":"root"}]}},"networks":[{"name":"default","pod":{}}],
		 "volumes":[{"name":"root","persistentVolumeClaim":{"claimName":"` + name + `-root"}}]}}}}`
	}
	pvc := func(name, class string) string {
		return `{"metadata":{"name":"` + name + `-root","namespace":"prod"},"spec":{"storageClassName":"` + class + `"},"status":{"phase":"Bound"}}`
	}
	return &snapshot.Snapshot{Objects: map[string][]snapshot.Object{
		snapshot.ResVMs:  objs(t, vm("alpha", "02:00:00:2c:27:f7", ""), vm("beta", "02:00:00:aa:bb:cc", "")),
		snapshot.ResPVCs: objs(t, pvc("alpha", "ocs-storagecluster-ceph-rbd"), pvc("beta", "fast-nfs")),
	}}
}

func TestVMTableSearchFindsAMACAndAStorageClassWithoutAColumnForThem(t *testing.T) {
	tbl, _ := tables.Get("vms")
	for _, c := range []struct{ q, want string }{
		{"02:00:00:2c:27:f7", "prod/alpha"},
		{"02:00:00:AA:BB:CC", "prod/beta"},
		{"ceph-rbd", "prod/alpha"},
		{"FAST-NFS", "prod/beta"},
		{"nothing-like-this", ""},
	} {
		q, err := parse(t, "q="+url.QueryEscape(c.q))
		if err != nil {
			t.Fatalf("q=%s: %v", c.q, err)
		}
		if got := ids(tbl.Run(vmSearchSnapshot(t), q)); got != c.want {
			t.Errorf("q=%s: got %q, want %q", c.q, got, c.want)
		}
	}
	for _, col := range tbl.Columns {
		if col.Key == "mac" || col.Key == "storageClass" {
			t.Errorf("the VMs table gained a %s column; the search needs none", col.Key)
		}
	}
}
