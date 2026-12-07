package activity_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/activity"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

// Kind ids written out, so a test does not depend on the constants it tests.
const (
	kVMs      = "virtualmachines.kubevirt.io"
	kVMIs     = "virtualmachineinstances.kubevirt.io"
	kEvents   = "events"
	kVMIMs    = "virtualmachineinstancemigrations.kubevirt.io"
	kVMSnaps  = "virtualmachinesnapshots.snapshot.kubevirt.io"
	kRestores = "virtualmachinerestores.snapshot.kubevirt.io"
	kPlans    = "plans.forklift.konveyor.io"
	kVolSnaps = "volumesnapshots.snapshot.storage.k8s.io"
)

// now is the moment every world is taken.
var now = time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)

// world is a snapshot written as JSON strings by kind id.
type world struct {
	of      map[string][]string
	refused []string
	missing []string
	takenAt time.Time
}

func (w world) snapshot(t *testing.T) *snapshot.Snapshot {
	t.Helper()
	sc := snapshot.Scope{FullRead: true}
	for _, id := range w.refused {
		sc = snapshot.Scope{Refusals: append(sc.Refusals, snapshot.Refusal{Resource: id})}
	}
	at := w.takenAt
	if at.IsZero() {
		at = now
	}
	s := &snapshot.Snapshot{Scope: sc, Missing: w.missing, TakenAt: at, Objects: map[string][]snapshot.Object{}}
	for id, items := range w.of {
		if slices.Contains(w.refused, id) {
			continue // a kind the user may not list gives no objects
		}
		for _, raw := range items {
			var o snapshot.Object
			if err := json.Unmarshal([]byte(raw), &o); err != nil {
				t.Fatalf("%s: %v: %s", id, err, raw)
			}
			s.Objects[id] = append(s.Objects[id], o)
		}
	}
	return s
}

// rows is the activity of one VM, newest first.
func (w world) rows(t *testing.T, ns, vm string) []tables.Row {
	t.Helper()
	return activity.Of(w.snapshot(t), ns, vm)
}

// find is the one row whose task is the task, failing when there are none or several.
func find(t *testing.T, rows []tables.Row, task string) map[string]tables.Cell {
	t.Helper()
	var got []map[string]tables.Cell
	for _, r := range rows {
		if r.Cells["task"] == task {
			got = append(got, r.Cells)
		}
	}
	if len(got) != 1 {
		t.Fatalf("want one %q row, have %d: %s", task, len(got), dump(rows))
	}
	return got[0]
}

func tasks(rows []tables.Row) []string {
	var out []string
	for _, r := range rows {
		out = append(out, r.Cells["task"].(string))
	}
	return out
}

func dump(rows []tables.Row) string {
	var b strings.Builder
	for _, r := range rows {
		j, _ := json.Marshal(r.Cells)
		b.WriteString("\n  " + r.ID + " " + string(j))
	}
	return b.String()
}

func str(c tables.Cell) string { s, _ := c.(string); return s }

// vm and vmi are a VM and its instance, running since the given times.
func vm(name, extraSpec, extraStatus string) string {
	spec := `"runStrategy":"Always"`
	if extraSpec != "" {
		spec = extraSpec
	}
	return `{"metadata":{"name":"` + name + `","namespace":"prod","creationTimestamp":"2026-11-10T09:00:00Z"},"spec":{` + spec + `},"status":{` + extraStatus + `}}`
}

func vmi(name, phase string, stamps ...string) string {
	var list []string
	for i := 0; i+1 < len(stamps); i += 2 {
		list = append(list, `{"phase":"`+stamps[i]+`","phaseTransitionTimestamp":"`+stamps[i+1]+`"}`)
	}
	return `{"metadata":{"name":"` + name + `","namespace":"prod","creationTimestamp":"` + stamps[1] + `"},"status":{"phase":"` + phase + `","phaseTransitionTimestamps":[` + strings.Join(list, ",") + `]}}`
}

func event(name, kind, obj, typ, reason, at, message string) string {
	return `{"metadata":{"name":"` + name + `","namespace":"prod"},"involvedObject":{"kind":"` + kind + `","name":"` + obj + `"},"type":"` + typ +
		`","reason":"` + reason + `","message":"` + message + `","lastTimestamp":"` + at + `","source":{"component":"virt-controller"}}`
}
