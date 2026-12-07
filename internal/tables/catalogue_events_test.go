package tables_test

import (
	"slices"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/tables"
)

var evNow = time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC)

func evJSON(name, ns, kind, obj, last, extra string) string {
	return `{"metadata":{"name":"` + name + `","namespace":"` + ns + `"},"involvedObject":{"kind":"` + kind + `","name":"` + obj + `"},"lastTimestamp":"` + last + `"` + extra + `}`
}

func TestAnEventIsARowWithItsTimeTypeReasonObjectAndSource(t *testing.T) {
	s := catSnap{takenAt: evNow, of: map[string][]string{
		cEvents: {
			evJSON("e1", "prod", "VirtualMachineInstance", "db-01", "2026-11-19T08:30:00Z",
				`,"type":"Warning","reason":"FailedScheduling","message":"0/6 nodes are available","count":3,"source":{"component":"virt-controller"}`),
			evJSON("e2", "prod", "Pod", "virt-launcher-my-vm-with-dashes-x7k2p", "2026-11-19T08:00:00Z", `,"type":"Normal","reason":"Started","source":{"component":"kubelet","host":"node-1"}`),
			evJSON("e3", "prod", "VirtualMachineInstanceMigration", "kubevirt-migrate-vm-abc", "2026-11-19T07:00:00Z", `,"type":"Normal","reason":"Created","series":{"count":9,"lastObservedTime":"2026-11-19T08:45:00.000000Z"}`),
			evJSON("e4", "prod", "DataVolume", "db-01-root", "2026-11-19T06:00:00Z", `,"type":"Normal","reason":"Bound"`),
			evJSON("e5", "prod", "PersistentVolumeClaim", "db-01-root", "2026-11-19T05:00:00Z", `,"type":"Normal","reason":"Bound"`),
			evJSON("e6", "prod", "VirtualMachine", "db-01", "2026-11-19T04:00:00Z", `,"type":"Normal","reason":"SuccessfulCreate"`),
		},
		cVMIMs: {`{"metadata":{"name":"kubevirt-migrate-vm-abc","namespace":"prod"},"spec":{"vmiName":"db-01"}}`},
	}}
	catWant(t, "events", s.rows(t, "events"), map[string]map[string]tables.Cell{
		"prod/e1": {"time": "2026-11-19T08:30:00Z", "type": "Warning", "reason": "FailedScheduling", "kind": "VirtualMachineInstance", "object": "db-01", "namespace": "prod", "vm": "db-01",
			"message": "0/6 nodes are available", "count": int64(3), "source": "virt-controller"},
		// A launcher pod is named virt-launcher-<VM>-<5 characters>.
		"prod/e2": {"kind": "Pod", "object": "virt-launcher-my-vm-with-dashes-x7k2p", "vm": "my-vm-with-dashes", "source": "kubelet (node-1)", "count": nil, "message": nil},
		// A migration's VM is the one its migration object names; a series gives its own time and count.
		"prod/e3": {"kind": "VirtualMachineInstanceMigration", "vm": "db-01", "time": "2026-11-19T08:45:00Z", "count": int64(9), "source": nil},
		"prod/e4": {"kind": "DataVolume", "vm": nil}, "prod/e5": {"kind": "PersistentVolumeClaim", "vm": nil},
		"prod/e6": {"kind": "VirtualMachine", "vm": "db-01"},
	})
}

func TestEventsAreNewestFirstAndOnlyTheLast24HoursBeforeTheSnapshot(t *testing.T) {
	s := catSnap{takenAt: evNow, of: map[string][]string{cEvents: {
		evJSON("old", "prod", "VirtualMachine", "a", "2026-11-18T08:59:59Z", ""),
		evJSON("edge", "prod", "VirtualMachine", "a", "2026-11-18T09:00:00Z", ""),
		evJSON("mid", "prod", "VirtualMachine", "a", "2026-11-19T01:00:00Z", ""),
		evJSON("new", "prod", "VirtualMachine", "a", "2026-11-19T08:59:00Z", ""),
		`{"metadata":{"name":"no-time","namespace":"prod"},"involvedObject":{"kind":"VirtualMachine","name":"a"}}`,
		evJSON("node", "prod", "Node", "node-1", "2026-11-19T08:00:00Z", ""),
		evJSON("other-pod", "prod", "Pod", "web-1", "2026-11-19T08:00:00Z", ""),
	}}}
	if got, want := s.order(t, "events"), []string{"prod/new", "prod/mid", "prod/edge", "prod/no-time"}; !slices.Equal(got, want) {
		t.Errorf("rows %v, want %v", got, want)
	}
	if got := s.rows(t, "events")["prod/no-time"]["time"]; got != nil {
		t.Errorf("an event with no time shows %v", got)
	}
	// With no snapshot time there is no window to apply.
	s.takenAt = time.Time{}
	if len(s.order(t, "events")) != 5 {
		t.Errorf("without a snapshot time: %v", s.order(t, "events"))
	}
}

func TestAddressesInAnEventMessageAreReplacedWithAddressIncludingTheirPorts(t *testing.T) {
	msg := `dial tcp 10.1.2.3:8443: connect failed from fe80::1 and [fd00::5]:9000, mac 02:00:00:aa:bb:cc, via 192.168.0.9/24 at node ip-10-1-2-3.eu-de.compute.internal; version 4.21.17 stays`
	rows := catSnap{takenAt: evNow, of: map[string][]string{cEvents: {
		evJSON("e", "prod", "VirtualMachine", "a", "2026-11-19T08:00:00Z", `,"message":"`+msg+`"`)}}}.rows(t, "events")
	got, _ := rows["prod/e"]["message"].(string)
	want := `dial tcp [address]: connect failed from [address] and [address], mac [address], via [address] at node ip-10-1-2-3.eu-de.compute.internal; version 4.21.17 stays`
	if got != want {
		t.Errorf("message\n got %q\nwant %q", got, want)
	}
}

func TestTheEventsTableDefinesItsColumns(t *testing.T) {
	want := []string{"time", "type", "reason", "kind", "object", "namespace", "vm", "message", "count", "source"}
	if got := catColumns(t, "events"); !slices.Equal(got, want) {
		t.Errorf("columns %v, want %v", got, want)
	}
	tbl := catTable(t, "events")
	if c, _ := tbl.Column("time"); c.Type != tables.TypeTime || !c.Default {
		t.Errorf("time %+v", c)
	}
	if c, _ := tbl.Column("vm"); c.Type != tables.TypeLink || c.LinkTable != "vms" || c.LinkColumn != "name" {
		t.Errorf("vm %+v", c)
	}
	if tbl.Needs != "events" {
		t.Errorf("needs %q", tbl.Needs)
	}
}
