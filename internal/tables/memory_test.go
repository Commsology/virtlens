package tables_test

import (
	"reflect"
	"testing"

	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

func memCells(t *testing.T, vm string, vmi ...string) map[string]tables.Cell {
	t.Helper()
	k := kindsOf{snapshot.ResVMs: {vm}}
	if len(vmi) > 0 {
		k[snapshot.ResVMIs] = vmi
	}
	rows := rowsOf(t, "memory", snapFrom(t, k))
	if len(rows) != 1 {
		t.Fatalf("got %d rows", len(rows))
	}
	return rows[0].Cells
}

func TestTheMemoryTableDefinesTheDataModelColumnsAndShowsTheBoldOnes(t *testing.T) {
	tbl := tableOf(t, "memory")
	if tbl.Title != "Memory" || tbl.RVSheet != "vMemory" || tbl.Needs != snapshot.ResVMs {
		t.Errorf("title %q sheet %q needs %q", tbl.Title, tbl.RVSheet, tbl.Needs)
	}
	wantKeys := []string{"vm", "namespace", "guest", "used", "usedReason", "hostResident", "guestConfigured", "guestRequested", "maxGuest", "requests", "limits", "hugepages", "overcommitPercent", "console"}
	if got := columnKeys(tbl); !reflect.DeepEqual(got, wantKeys) {
		t.Errorf("columns %v, want %v (balloon, swap and launcher overhead are not built)", got, wantKeys)
	}
	if got, want := visibleKeys(tbl), []string{"vm", "namespace", "guest", "used"}; !reflect.DeepEqual(got, want) {
		t.Errorf("visible by default %v, want %v", got, want)
	}
	for _, c := range tbl.Columns {
		if c.Label == "" || c.Help == "" {
			t.Errorf("column %s has no label or help", c.Key)
		}
	}
	if vm, _ := tbl.Column("vm"); vm.Type != tables.TypeLink || vm.LinkTable != "vms" || vm.LinkColumn != "name" {
		t.Errorf("vm %+v", vm)
	}
	for _, k := range []string{"guest", "guestConfigured", "guestRequested", "maxGuest", "requests", "limits"} {
		if c, _ := tbl.Column(k); c.Type != tables.TypeBytes {
			t.Errorf("%s is %s, want bytes", k, c.Type)
		}
	}
}

func TestARunningVMShowsWhatTheGuestHasNowAndKeepsTheConfiguredMemoryApart(t *testing.T) {
	vm := `{"metadata":{"name":"b","namespace":"n"},"spec":{"template":{"spec":{"domain":{"memory":{"guest":"8Gi","maxGuest":"64Gi"},"resources":{"requests":{"memory":"8Gi"},"limits":{"memory":"10Gi"}}}}}}}`
	vmi := `{"metadata":{"name":"b","namespace":"n"},"spec":{"domain":{"memory":{"guest":"8Gi","maxGuest":"64Gi","hugepages":{"pageSize":"2Mi"}},"resources":{"requests":{"memory":"8Gi"},"limits":{"memory":"10Gi"}}}},
	  "status":{"memory":{"guestCurrent":"4Gi","guestRequested":"8Gi"}}}`
	want(t, "running", memCells(t, vm, vmi), map[string]tables.Cell{"vm": "b", "namespace": "n", "guest": int64(4 << 30), "guestConfigured": int64(8 << 30),
		"guestRequested": int64(8 << 30), "maxGuest": int64(64 << 30), "requests": int64(8 << 30), "limits": int64(10 << 30), "hugepages": "2Mi"})
	want(t, "stopped", memCells(t, vm), map[string]tables.Cell{"guest": int64(8 << 30), "guestConfigured": int64(8 << 30), "guestRequested": nil, "maxGuest": int64(64 << 30), "hugepages": "none"})
}

func TestMemoryThatIsZeroOrNotThereIsNotKnownNeverZero(t *testing.T) {
	for _, q := range []string{`"0"`, `""`, `"0Gi"`} {
		vm := `{"metadata":{"name":"z","namespace":"n"},"spec":{"template":{"spec":{"domain":{"memory":{"guest":` + q + `,"maxGuest":` + q + `},"resources":{"requests":{"memory":` + q + `}}}}}}}`
		vmi := `{"metadata":{"name":"z","namespace":"n"},"status":{"memory":{"guestCurrent":` + q + `,"guestRequested":` + q + `}}}`
		want(t, q, memCells(t, vm, vmi), map[string]tables.Cell{"guest": nil, "guestConfigured": nil, "guestRequested": nil, "maxGuest": nil, "requests": nil})
	}
}

func TestAVMSizedByAnInstanceTypeTakesItsMemoryAndHugePagesFromIt(t *testing.T) {
	vm := `{"metadata":{"name":"it","namespace":"n"},"spec":{"instancetype":{"name":"hp.large"},"template":{"spec":{"domain":{}}}}}`
	it := `{"metadata":{"name":"hp.large"},"spec":{"cpu":{"guest":2},"memory":{"guest":"8Gi","hugepages":{"pageSize":"1Gi"}}}}`
	got := cellsOfTable(t, "memory", snapFrom(t, kindsOf{snapshot.ResVMs: {vm}, snapshot.ResClusterInstancetypes: {it}}))["n/it"]
	want(t, "typed", got, map[string]tables.Cell{"guest": int64(8 << 30), "guestConfigured": int64(8 << 30), "hugepages": "1Gi"})
	// The instance type is not in the snapshot: whether it asks for huge pages is not known, so it is not "none".
	got = cellsOfTable(t, "memory", snapFrom(t, kindsOf{snapshot.ResVMs: {vm}}))["n/it"]
	want(t, "unreadable", got, map[string]tables.Cell{"guest": nil, "hugepages": nil})
}

func TestTheOvercommitPercentageIsTheClusterWideSettingOrNotKnown(t *testing.T) {
	vm := `{"metadata":{"name":"o","namespace":"n"},"spec":{"template":{"spec":{"domain":{"memory":{"guest":"1Gi"}}}}}}`
	with := `{"metadata":{"name":"kubevirt-hyperconverged","namespace":"openshift-cnv"},"spec":{"higherWorkloadDensity":{"memoryOvercommitPercentage":150}}}`
	without := `{"metadata":{"name":"kubevirt-hyperconverged","namespace":"openshift-cnv"},"spec":{}}`
	for name, tc := range map[string]struct {
		k    kindsOf
		want tables.Cell
	}{
		"set":         {kindsOf{snapshot.ResVMs: {vm}, hco: {with}}, int64(150)},
		"not set":     {kindsOf{snapshot.ResVMs: {vm}, hco: {without}}, nil},
		"not read":    {kindsOf{snapshot.ResVMs: {vm}}, nil},
		"set to zero": {kindsOf{snapshot.ResVMs: {vm}, hco: {`{"metadata":{"name":"h"},"spec":{"higherWorkloadDensity":{"memoryOvercommitPercentage":0}}}`}}, nil},
	} {
		if got := cellsOfTable(t, "memory", snapFrom(t, tc.k))["n/o"]["overcommitPercent"]; got != tc.want {
			t.Errorf("%s: %#v, want %#v", name, got, tc.want)
		}
	}
}
