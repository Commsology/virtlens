package demo_test

import (
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/metrics"
	"github.com/neil1taylor/virtlens/internal/reports"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

// blockClaimReason is what a dial says for a VM whose disks are block volumes: a real cluster cannot see inside
// those either, so the demo keeps that answer for them.
const blockClaimReason = "is a block volume"

func runningDemoVMs(t *testing.T) (names [][2]string) {
	t.Helper()
	s := demo.Snapshot()
	for _, v := range s.Of(snapshot.ResVMIs) {
		if v.Str("status", "phase") == "Running" && v.Str("status", "nodeName") != "" {
			names = append(names, [2]string{v.Str("metadata", "namespace"), v.Str("metadata", "name")})
		}
	}
	if len(names) < 14 {
		t.Fatalf("only %d running VMs in the demo", len(names))
	}
	return names
}

func TestEveryDialOfEveryRunningDemoVMHasAFigure(t *testing.T) {
	s := demo.Snapshot()
	withStorage := 0
	for _, id := range runningDemoVMs(t) {
		d, ok := tables.VMDialsOf(s, id[0], id[1])
		if !ok {
			t.Fatalf("%s/%s: no dials", id[0], id[1])
		}
		for name, dial := range map[string]tables.Dial{
			"cpu": d.CPU, "cpuReady": d.CPUReady, "memory": d.Memory, "netRx": d.NetRx, "netTx": d.NetTx,
			"iopsRead": d.IOPSRead, "iopsWrite": d.IOPSWrite, "latencyRead": d.LatencyRead, "latencyWrite": d.LatencyWrite,
		} {
			if dial.Value == nil {
				t.Errorf("%s/%s: the %s dial is empty: %s", id[0], id[1], name, dial.Reason)
			}
		}
		switch {
		case d.Storage.Value != nil:
			withStorage++
		case !strings.Contains(d.Storage.Reason, blockClaimReason):
			t.Errorf("%s/%s: the storage dial is empty for a reason that is not block volumes: %s", id[0], id[1], d.Storage.Reason)
		}
	}
	if withStorage < 5 {
		t.Errorf("only %d VMs show a storage dial", withStorage)
	}
}

func TestEveryDemoNodeShowsItsCPUAndMemoryUse(t *testing.T) {
	s := demo.Snapshot()
	tbl, _ := tables.Get("nodes")
	rows := tbl.Rows(s)
	if len(rows) == 0 {
		t.Fatal("no nodes")
	}
	for _, r := range rows {
		for _, k := range []string{"cpuUsage", "memUsage"} {
			if r.Cells[k] == nil {
				t.Errorf("%s: %s is empty", r.ID, k)
			}
		}
	}
}

func TestTheDemoRightSizingReportAssessesEveryRunningVMAndSaysTheUsageIsSample(t *testing.T) {
	s := demo.Snapshot()
	rep, _ := reports.Build(s, reports.Rightsize, reports.Rates{})
	if !strings.Contains(strings.Join(rep.Notes, " "), "made up by the demo") {
		t.Errorf("the report does not say the usage is sample data: %v", rep.Notes)
	}
	tbl, _ := tables.Get(reports.Rightsize)
	assessed := 0
	for _, r := range tbl.Rows(s) {
		status := r.Cells["status"]
		if status != "Running" {
			continue
		}
		for _, k := range []string{"cpuP95", "memUsed"} {
			if r.Cells[k] == nil {
				t.Errorf("%s: %s is empty (%v)", r.ID, k, r.Cells["basis"])
			}
		}
		assessed++
	}
	if assessed == 0 {
		t.Fatal("no running VM in the report")
	}
	wantSuggestion := false
	for _, r := range tbl.Rows(s) {
		if r.Cells["vcpuSuggestion"] == "Fewer vCPUs" || r.Cells["memorySuggestion"] == "Less memory" {
			wantSuggestion = true
		}
	}
	if !wantSuggestion {
		t.Error("the report makes no suggestion at all, so the demo shows nothing for it to say")
	}
}

func TestTheDemoHistoryHasEveryChartForEveryRangeAndAKnownAvailability(t *testing.T) {
	s := demo.Snapshot()
	now := time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC)
	ids := []string{"cpu", "cpu-ready", "mem-used", "net-rx", "net-tx", "iops-read", "iops-write", "latency-read", "latency-write"}
	for _, id := range runningDemoVMs(t) {
		for _, rng := range []metrics.Range{metrics.Range1h, metrics.Range24h, metrics.Range7d} {
			h := demo.History(s, id[0], id[1], rng, now.Add(-200*24*time.Hour), now)
			if h == nil || h.State != metrics.Connected {
				t.Fatalf("%s/%s %s: %+v", id[0], id[1], rng, h)
			}
			if !strings.Contains(h.Reason, "made up by the demo") {
				t.Errorf("history does not say it is sample data: %q", h.Reason)
			}
			want := int(rng.Span()/rng.Step()) + 1
			for _, sid := range ids {
				if got := len(h.Series[sid]); got != want {
					t.Errorf("%s/%s %s %s: %d points, want %d", id[0], id[1], rng, sid, got, want)
				}
				for _, p := range h.Series[sid] {
					if p.V < 0 {
						t.Fatalf("%s/%s %s %s: negative %v", id[0], id[1], rng, sid, p.V)
					}
				}
			}
		}
		h := demo.History(s, id[0], id[1], metrics.Range7d, now.Add(-200*24*time.Hour), now)
		a := h.Availability
		if !a.Known || a.Share < 0.9 || a.Share > 1 || a.Window != metrics.AvailabilityWindow || a.SinceCreated {
			t.Errorf("%s/%s: availability %+v", id[0], id[1], a)
		}
	}
	young := demo.History(s, "prod", "web-01", metrics.Range1h, now.Add(-10*24*time.Hour), now)
	if !young.Availability.Known || !young.Availability.SinceCreated || young.Availability.Window != 10*24*time.Hour {
		t.Errorf("a VM made 10 days ago is measured over its life: %+v", young.Availability)
	}
}

func TestTheDemoHistoryIsTheSameForTheSameMoment(t *testing.T) {
	s := demo.Snapshot()
	now := time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC)
	a := demo.History(s, "prod", "db-01", metrics.Range24h, now.Add(-100*24*time.Hour), now)
	b := demo.History(s, "prod", "db-01", metrics.Range24h, now.Add(-100*24*time.Hour), now)
	if len(a.Series["cpu"]) == 0 || a.Series["cpu"][5] != b.Series["cpu"][5] {
		t.Fatal("two reads of one moment differ")
	}
}

func TestTheDemoHasNoHistoryForAVMThatDoesNotRun(t *testing.T) {
	s := demo.Snapshot()
	now := time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC)
	h := demo.History(s, "prod", "report-01", metrics.Range24h, now.Add(-100*24*time.Hour), now)
	if len(h.Series) != 0 || h.Availability.Known || h.Availability.Reason == "" {
		t.Errorf("a stopped VM has no sample history: %+v", h)
	}
}
