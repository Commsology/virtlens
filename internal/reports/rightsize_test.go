package reports_test

import (
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/metrics"
	"github.com/neil1taylor/virtlens/internal/reports"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// One world, worked out by hand. Defaults: CPU under 20 % of vCPUs, memory under
// 40 % of guest memory, stopped over 30 days, 7 days of data needed.
//
//	a/web     4 vCPUs, p95 0.79 cores  = 19.75 %  -> fewer vCPUs
//	a/edge    4 vCPUs, p95 0.80 cores  = 20.00 %  -> not (the line is strict)
//	a/mem-lo  8 GiB, average 3435973836 B  (just under 40 % of 8589934592 = 3435973836.8) -> less memory
//	a/mem-eq  8 GiB, average 3435973837 B  (just over) -> not
//	a/young   3 days of data -> CPU and memory not known, with the days said
//	a/nomem   no memory series -> CPU known, memory not known
func rightsizeWorld(t *testing.T) world {
	t.Helper()
	w := world{}
	add := func(ns, name string, vcpus int, mem string) {
		vm, vmi := runningVM(ns, name, vcpus, mem, "n1", "")
		w.vms, w.vmis = append(w.vms, vm), append(w.vmis, vmi)
	}
	add("a", "web", 4, "8Gi")
	add("a", "edge", 4, "8Gi")
	add("a", "mem-lo", 4, "8Gi")
	add("a", "mem-eq", 4, "8Gi")
	add("a", "young", 4, "8Gi")
	add("a", "nomem", 4, "8Gi")
	w.usage = usageOf([]figure{
		{"a", "web", "0.79", "8000000000", 7, 0},
		{"a", "edge", "0.8", "8000000000", 7, 0},
		{"a", "mem-lo", "3", "3435973836", 7, 0},
		{"a", "mem-eq", "3", "3435973837", 7, 0},
		{"a", "young", "0.1", "1000000000", 3, 0},
		{"a", "nomem", "0.1", "", 7, 0},
	}, 30)
	return w
}

func TestTheCPUAndMemoryLinesAreStrictAndWorkedOutFromTheDefaults(t *testing.T) {
	rows := rightsizeWorld(t).rows(t, "rightsize")
	want := map[string][2]string{ // vcpuSuggestion, memorySuggestion
		"a/web":    {"Fewer vCPUs", "Within threshold"},
		"a/edge":   {"Within threshold", "Within threshold"},
		"a/mem-lo": {"Within threshold", "Less memory"},
		"a/mem-eq": {"Within threshold", "Within threshold"},
	}
	for id, w := range want {
		c := rows[id]
		if c["vcpuSuggestion"] != w[0] || c["memorySuggestion"] != w[1] {
			t.Errorf("%s: vCPUs %v, memory %v; want %v", id, c["vcpuSuggestion"], c["memorySuggestion"], w)
		}
	}
	// 0.79 of 4 vCPUs is 19.75 %, held in whole hundredths.
	if got := rows["a/web"]["cpuP95Percent"]; got != int64(1975) {
		t.Errorf("a/web cpuP95Percent = %v, want 1975", got)
	}
	if got := rows["a/web"]["cpuP95"]; got != int64(790) {
		t.Errorf("a/web cpuP95 = %v millicores, want 790", got)
	}
	// 3435973836 of 8589934592 is 39.99999999 %, whole hundredths: 4000 rounds from 3999.99.
	if got := rows["a/mem-lo"]["memUsedPercent"]; got != int64(4000) {
		t.Errorf("a/mem-lo memUsedPercent = %v", got)
	}
	if s, _ := rows["a/web"]["suggestions"].(string); s != "Fewer vCPUs" {
		t.Errorf("suggestions %q", s)
	}
	if s, _ := rows["a/edge"]["suggestions"].(string); s != "None" {
		t.Errorf("a VM within both lines has suggestions %q, want None", s)
	}
}

func TestAVMWithTooFewDaysOfDataHasNoSuggestionAndTheRowSaysWhy(t *testing.T) {
	rows := rightsizeWorld(t).rows(t, "rightsize")
	c := rows["a/young"]
	for _, k := range []string{"vcpuSuggestion", "memorySuggestion", "cpuP95", "cpuP95Percent", "memUsed", "memUsedPercent"} {
		if c[k] != nil {
			t.Errorf("a/young %s = %v, want not known", k, c[k])
		}
	}
	basis, _ := c["basis"].(string)
	if !strings.Contains(basis, "3 days") || !strings.Contains(basis, "7") {
		t.Errorf("basis %q should name 3 days of data and the 7 needed", basis)
	}
	if got := rows["a/web"]["basis"]; got != "Samples cover 100 % of the 7-day window" {
		t.Errorf("a/web basis %v", got)
	}
}

func TestAVMWithoutMemoryCountersStillGetsACPUSuggestion(t *testing.T) {
	c := rightsizeWorld(t).rows(t, "rightsize")["a/nomem"]
	if c["vcpuSuggestion"] != "Fewer vCPUs" {
		t.Errorf("vCPUs %v", c["vcpuSuggestion"])
	}
	if c["memorySuggestion"] != nil || c["memUsed"] != nil {
		t.Errorf("memory %v %v, want not known: the host's resident size is never used instead", c["memorySuggestion"], c["memUsed"])
	}
	if b, _ := c["basis"].(string); !strings.Contains(b, "memory counters") {
		t.Errorf("basis %q should say the guest reports no memory counters", b)
	}
}

func TestDataAgeJustUnderTheNeededDaysByLessThanTheStepIsEnough(t *testing.T) {
	w := rightsizeWorld(t)
	w.usage = usageOf([]figure{{"a", "web", "0.79", "8000000000", 6.9999, 0}, {"a", "edge", "0.1", "8000000000", 6.9, 0}}, 30)
	rows := w.rows(t, "rightsize")
	if rows["a/web"]["vcpuSuggestion"] != "Fewer vCPUs" {
		t.Errorf("6.9999 days of data (within one step of 7): %v", rows["a/web"]["vcpuSuggestion"])
	}
	if rows["a/edge"]["vcpuSuggestion"] != nil {
		t.Errorf("6.9 days of data was taken as 7: %v", rows["a/edge"]["vcpuSuggestion"])
	}
}

func TestWhenPrometheusKeepsLessThanTheWindowEveryFigureIsNotKnownAndTheReasonNamesTheRetention(t *testing.T) {
	w := rightsizeWorld(t)
	w.usage = usageOf([]figure{{"a", "web", "0.1", "1000", 3, 0}}, 3)
	r := w.report(t, "rightsize")
	rows := w.rows(t, "rightsize")
	if rows["a/web"]["vcpuSuggestion"] != nil {
		t.Errorf("a figure was shown from 3 days of data against a 7 day need: %v", rows["a/web"]["vcpuSuggestion"])
	}
	if b, _ := rows["a/web"]["basis"].(string); !strings.Contains(b, "keeps 3 days") {
		t.Errorf("basis %q should say Prometheus keeps 3 days", b)
	}
	wantUnknownCard(t, r, "fewer-vcpus", "keeps 3 days")
	wantUnknownCard(t, r, "less-memory", "keeps 3 days")
}

func TestAVMThatIsNotRunningIsNotAssessedForCPUOrMemory(t *testing.T) {
	w := rightsizeWorld(t)
	vm, vmi := runningVM("a", "paused", 4, "8Gi", "n1", "")
	w.vms, w.vmis = append(w.vms, withStatus(vm, "Paused")), append(w.vmis, vmi)
	w.usage = usageOf([]figure{{"a", "paused", "0", "1", 7, 0}}, 30)
	c := w.rows(t, "rightsize")["a/paused"]
	if c["vcpuSuggestion"] != nil || c["memorySuggestion"] != nil {
		t.Errorf("%v %v", c["vcpuSuggestion"], c["memorySuggestion"])
	}
	if b, _ := c["basis"].(string); !strings.Contains(b, "Not running") {
		t.Errorf("basis %q", b)
	}
}

func TestStoppedVMsAreJudgedByHowLongAgoTheirReadyConditionChanged(t *testing.T) {
	w := world{usage: usageOf(nil, 30)}
	for _, v := range []struct{ name, created, ready string }{
		{"s31", "2026-01-01T00:00:00Z", "2026-10-20T12:00:00Z"},   // 31 days ago
		{"s30", "2026-01-01T00:00:00Z", "2026-10-21T12:00:00Z"},   // exactly 30 days
		{"s29", "2026-01-01T00:00:00Z", "2026-10-22T12:00:00Z"},   // 29 days
		{"never", "2026-11-01T10:00:00Z", "2026-11-01T10:00:20Z"}, // changed 20 s after it was made
		{"unknown", "2026-01-01T00:00:00Z", ""},                   // no Ready condition at all
	} {
		w.vms = append(w.vms, stoppedVM("a", v.name, v.created, v.ready))
	}
	rows := w.rows(t, "rightsize")
	want := map[string]string{
		"a/s31": "Stopped past the threshold", "a/s30": "Stopped", "a/s29": "Stopped",
		"a/never": "Never started", "a/unknown": "Stopped, since not known",
	}
	for id, lifecycle := range want {
		if got := rows[id]["lifecycle"]; got != lifecycle {
			t.Errorf("%s lifecycle = %v, want %s", id, got, lifecycle)
		}
	}
	if got := rows["a/s31"]["stoppedFor"]; got != int64(31*86400) {
		t.Errorf("a/s31 stoppedFor = %v, want 31 days", got)
	}
	if rows["a/unknown"]["stoppedFor"] != nil || rows["a/never"]["stoppedFor"] != nil {
		t.Error("a stopped-for time was invented")
	}
	if got := rows["a/s31"]["suggestions"]; got != "Stopped past the threshold" {
		t.Errorf("suggestions %v", got)
	}
	if got := rows["a/never"]["suggestions"]; got != "Never started" {
		t.Errorf("suggestions %v", got)
	}
	r := w.report(t, "rightsize")
	wantCard(t, r, "stopped-long", 1)
	wantCard(t, r, "never-started", 1)
}

func TestARunningVMIsNotStopped(t *testing.T) {
	c := rightsizeWorld(t).rows(t, "rightsize")["a/web"]
	if c["lifecycle"] != "Not stopped" || c["stoppedFor"] != nil {
		t.Errorf("%v %v", c["lifecycle"], c["stoppedFor"])
	}
}

func TestTheSummaryCountsWhatTheRowsShow(t *testing.T) {
	r := rightsizeWorld(t).report(t, "rightsize")
	wantCard(t, r, "fewer-vcpus", 2) // web, and nomem (0.1 of 4 vCPUs is 2.5 %)
	wantCard(t, r, "less-memory", 1)
	wantCard(t, r, "stopped-long", 0)
	wantCard(t, r, "never-started", 0)
	// young has no CPU figure; nothing else lacks one.
	wantCard(t, r, "not-assessed", 1)
}

func TestWithoutUsageEveryFigureIsNotKnownAndTheReasonIsTheStateOfTheRead(t *testing.T) {
	cases := map[string]struct {
		usage *metrics.Sample
		say   string
	}{
		"not read":    {nil, "was not read"},
		"loading":     {&metrics.Sample{State: metrics.NoData, Loading: true, Reason: "usage loading"}, "being read"},
		"unreachable": {metrics.NewUnreachable("Prometheus refused your token (HTTP 403)."), "refused your token"},
		"no data":     {metrics.NewNoData("Prometheus holds no series."), "no series"},
	}
	for name, c := range cases {
		w := rightsizeWorld(t)
		w.usage = c.usage
		rows := w.rows(t, "rightsize")
		if rows["a/web"]["vcpuSuggestion"] != nil || rows["a/web"]["cpuP95"] != nil {
			t.Errorf("%s: a figure was shown without usage", name)
		}
		if b, _ := rows["a/web"]["basis"].(string); !strings.Contains(b, c.say) {
			t.Errorf("%s: basis %q should say %q", name, b, c.say)
		}
		wantUnknownCard(t, w.report(t, "rightsize"), "fewer-vcpus", c.say)
	}
}

func TestStoppedVMsStillShowTheirStateWithoutUsage(t *testing.T) {
	w := world{vms: []string{stoppedVM("a", "s31", "2026-01-01T00:00:00Z", "2026-10-20T12:00:00Z")}}
	if got := w.rows(t, "rightsize")["a/s31"]["lifecycle"]; got != "Stopped past the threshold" {
		t.Errorf("lifecycle %v", got)
	}
	wantCard(t, w.report(t, "rightsize"), "stopped-long", 1)
}

func TestTheThresholdsAreTheFlagsAndAreShownAsVirtLensOwn(t *testing.T) {
	t.Cleanup(func() { _ = reports.Configure(reports.DefaultSettings()) })
	s := reports.DefaultSettings()
	s.CPUPercent, s.MemoryPercent, s.StoppedDays, s.MinDataDays, s.WindowDays = 30, 50, 10, 5, 14
	if err := reports.Configure(s); err != nil {
		t.Fatal(err)
	}
	r := rightsizeWorld(t).report(t, "rightsize")
	got := map[string]string{}
	for _, th := range r.Thresholds {
		got[th.Flag] = th.Value
	}
	want := map[string]string{
		"--rightsize-cpu-percent": "30", "--rightsize-memory-percent": "50", "--rightsize-stopped-days": "10",
		"--rightsize-min-days": "5", "--rightsize-window-days": "14",
	}
	for f, v := range want {
		if got[f] != v {
			t.Errorf("%s = %q, want %q (all: %v)", f, got[f], v, got)
		}
	}
	if !strings.Contains(r.ThresholdsNote, "VirtLens's own thresholds") {
		t.Errorf("note %q", r.ThresholdsNote)
	}
	// 0.79 of 4 vCPUs is 19.75 %, under 30 %; 0.8 is 20 %, also under 30 %.
	rows := rightsizeWorld(t).rows(t, "rightsize")
	if rows["a/edge"]["vcpuSuggestion"] != "Fewer vCPUs" {
		t.Errorf("the changed line was not used: %v", rows["a/edge"]["vcpuSuggestion"])
	}
}

func TestSettingsThatCannotWorkAreRefused(t *testing.T) {
	t.Cleanup(func() { _ = reports.Configure(reports.DefaultSettings()) })
	bad := map[string]func(*reports.Settings){
		"cpu percent 0":         func(s *reports.Settings) { s.CPUPercent = 0 },
		"cpu percent 101":       func(s *reports.Settings) { s.CPUPercent = 101 },
		"memory percent 0":      func(s *reports.Settings) { s.MemoryPercent = 0 },
		"stopped days 0":        func(s *reports.Settings) { s.StoppedDays = 0 },
		"window 0":              func(s *reports.Settings) { s.WindowDays = 0 },
		"window 91":             func(s *reports.Settings) { s.WindowDays = 91 },
		"min days above window": func(s *reports.Settings) { s.MinDataDays = 8 },
		"min days 0":            func(s *reports.Settings) { s.MinDataDays = 0 },
		"negative rate":         func(s *reports.Settings) { v := -1.0; s.Rates.VCPUMonth = &v },
		"currency with a quote": func(s *reports.Settings) { s.Rates.Currency = `U"SD` },
		"currency over 8 chars": func(s *reports.Settings) { s.Rates.Currency = "ABCDEFGHI" },
	}
	for name, mutate := range bad {
		s := reports.DefaultSettings()
		mutate(&s)
		if err := reports.Configure(s); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestALimitedUsersRightsizeReportCountsOnlyTheirNamespacesAndSaysSo(t *testing.T) {
	w := rightsizeWorld(t)
	vm, vmi := runningVM("b", "theirs", 4, "8Gi", "n1", "")
	w.vms, w.vmis = w.vms[:1], w.vmis[:1] // the limited user's snapshot holds only a/web
	_, _ = vm, vmi
	w.scope = snapshot.Scope{Namespaces: []string{"a"}}
	r := w.report(t, "rightsize")
	if !strings.Contains(r.Scope, "namespaces you can read") {
		t.Errorf("scope %q", r.Scope)
	}
	wantCard(t, r, "fewer-vcpus", 1)
	if rows := w.rows(t, "rightsize"); len(rows) != 1 {
		t.Errorf("%d rows", len(rows))
	}
}

// A usage query that got no answer (a 7-day subquery timing out) leaves its
// series out, which looks like "no data". The row says the query failed.
func TestAUsageQueryThatFailedIsNamedAndNotReportedAsMissingData(t *testing.T) {
	const reason = "usage query failed or timed out"
	cases := map[string]struct {
		failed map[string]string
		// cell that must be not known, and the words the basis must not use.
		cell, notSaid string
		suggestion    string // the other figure, still judged
	}{
		"age":           {map[string]string{"u3-data-age": "timed out"}, "vcpuSuggestion", "no usage series", ""},
		"cpu":           {map[string]string{"u1-cpu-p95": "timed out"}, "vcpuSuggestion", "no CPU figure", "memorySuggestion"},
		"memory":        {map[string]string{"u2-mem-avg": "timed out"}, "memorySuggestion", "memory counters", "vcpuSuggestion"},
		"namespace cpu": {map[string]string{"a/u1-cpu-p95": "refused, HTTP 503"}, "vcpuSuggestion", "no CPU figure", "memorySuggestion"},
	}
	for name, c := range cases {
		w := rightsizeWorld(t)
		var skip []string
		for id := range c.failed {
			skip = append(skip, id[strings.LastIndex(id, "/")+1:])
		}
		w.usage = usageWithout([]figure{{"a", "web", "0.79", "8000000000", 7, 0}}, 30, skip...)
		w.usage.Failed = c.failed
		row := w.rows(t, "rightsize")["a/web"]
		basis, _ := row["basis"].(string)
		if !strings.Contains(basis, reason) {
			t.Errorf("%s: basis %q should say %q", name, basis, reason)
		}
		if strings.Contains(basis, c.notSaid) {
			t.Errorf("%s: basis %q wrongly says %q", name, basis, c.notSaid)
		}
		if row[c.cell] != nil {
			t.Errorf("%s: %s = %v, want not known", name, c.cell, row[c.cell])
		}
		if c.suggestion != "" && row[c.suggestion] == nil {
			t.Errorf("%s: %s should still be judged from the query that answered", name, c.suggestion)
		}
	}
}

// Days of data is the age of a VM's first sample (U3). A VM that has been there a
// month with a gap of three days has the age and not the data, so a suggestion
// also needs the window's five-minute samples to be mostly there.
//
//	coverage 0.80 -> 80 % -> enough (the line is 80 %, inclusive)
//	coverage 0.796 -> 79 % shown (rounded down, so it never reads as the line) -> not enough
func TestASuggestionNeedsEightyPercentOfTheWindowToHoldSamples(t *testing.T) {
	cases := []struct {
		gaps    float64
		enough  bool
		percent string
	}{{0, true, "100"}, {0.2, true, "80"}, {0.204, false, "79"}, {0.5, false, "50"}}
	for _, c := range cases {
		w := rightsizeWorld(t)
		w.usage = usageOf([]figure{{"a", "web", "0.79", "1000000000", 7, c.gaps}}, 30)
		row := w.rows(t, "rightsize")["a/web"]
		basis, _ := row["basis"].(string)
		if c.enough {
			if row["vcpuSuggestion"] != "Fewer vCPUs" || !strings.Contains(basis, c.percent+" % of the 7-day window") {
				t.Errorf("gaps %v: vCPUs %v, basis %q", c.gaps, row["vcpuSuggestion"], basis)
			}
			continue
		}
		for _, k := range []string{"vcpuSuggestion", "memorySuggestion", "cpuP95", "memUsed"} {
			if row[k] != nil {
				t.Errorf("gaps %v: %s = %v, want not known", c.gaps, k, row[k])
			}
		}
		if want := "not enough data (" + c.percent + " % of the window)"; !strings.Contains(basis, want) {
			t.Errorf("gaps %v: basis %q should say %q", c.gaps, basis, want)
		}
		if row["suggestions"] != nil {
			t.Errorf("gaps %v: suggestions %v, want not known", c.gaps, row["suggestions"])
		}
	}
}

func TestAVMWithNoCoverageFigureIsNotJudgedAndAFailedCoverageQueryIsNamed(t *testing.T) {
	w := rightsizeWorld(t)
	w.usage = usageWithout([]figure{{"a", "web", "0.79", "1000000000", 7, 0}}, 30, "u5-coverage")
	row := w.rows(t, "rightsize")["a/web"]
	if b, _ := row["basis"].(string); row["vcpuSuggestion"] != nil || !strings.Contains(b, "no coverage figure") {
		t.Errorf("vCPUs %v, basis %q", row["vcpuSuggestion"], b)
	}
	w.usage.Failed = map[string]string{"u5-coverage": "timed out"}
	row = w.rows(t, "rightsize")["a/web"]
	if b, _ := row["basis"].(string); row["vcpuSuggestion"] != nil || !strings.Contains(b, "usage query failed or timed out") || strings.Contains(b, "no coverage figure") {
		t.Errorf("vCPUs %v, basis %q", row["vcpuSuggestion"], b)
	}
}

// A VM has no fewer than one vCPU to give back, so a 1-vCPU VM is never advised to
// have fewer, however idle. Its CPU figure is still shown and its memory is still judged.
func TestAOneVCPUVMIsNeverAdvisedToHaveFewerVCPUs(t *testing.T) {
	w := world{}
	vm, vmi := runningVM("a", "tiny", 1, "8Gi", "n1", "")
	w.vms, w.vmis = []string{vm}, []string{vmi}
	w.usage = usageOf([]figure{{"a", "tiny", "0.01", "1000000000", 7, 0}}, 30)
	row := w.rows(t, "rightsize")["a/tiny"]
	if row["vcpuSuggestion"] != "Within threshold" {
		t.Errorf("vCPU suggestion %v", row["vcpuSuggestion"])
	}
	if row["cpuP95"] != int64(10) || row["memorySuggestion"] != "Less memory" {
		t.Errorf("cpuP95 %v, memory %v", row["cpuP95"], row["memorySuggestion"])
	}
	if row["suggestions"] != "Less memory" {
		t.Errorf("suggestions %v", row["suggestions"])
	}
}

// The rule is strict: spec and data model say a VM exactly on the memory line is within it.
// 40 % of 5 GiB is 2147483648 bytes exactly, so the line can be hit to the byte.
func TestTheMemoryLineIsStrictSoAVMUsingExactly40PercentIsWithinAndOneByteLessIsLessMemory(t *testing.T) {
	w := world{}
	for _, n := range []string{"under", "exact", "over"} {
		vm, vmi := runningVM("a", n, 4, "5Gi", "n1", "")
		w.vms, w.vmis = append(w.vms, vm), append(w.vmis, vmi)
	}
	w.usage = usageOf([]figure{
		{"a", "under", "3", "2147483647", 7, 0},
		{"a", "exact", "3", "2147483648", 7, 0},
		{"a", "over", "3", "2147483649", 7, 0},
	}, 30)
	rows := w.rows(t, "rightsize")
	want := map[string]string{"a/under": "Less memory", "a/exact": "Within threshold", "a/over": "Within threshold"}
	for id, suggestion := range want {
		if got := rows[id]["memorySuggestion"]; got != suggestion {
			t.Errorf("%s: memory suggestion %v, want %s", id, got, suggestion)
		}
	}
	if got := rows["a/exact"]["memUsedPercent"]; got != int64(4000) {
		t.Errorf("a/exact memUsedPercent = %v, want 4000", got)
	}
}

// The lab's case (20 November 2026): Prometheus holds 1.9 days, the report needs 7.
func TestTheRightSizingNoteSaysHowManyDaysPrometheusHoldsAndPointsToPersistentStorage(t *testing.T) {
	w := rightsizeWorld(t)
	w.usage = usageOf([]figure{{"a", "web", "0.1", "1000", 1.9, 0}}, 1.9)
	r := w.report(t, "rightsize")
	basis, _ := w.rows(t, "rightsize")["a/web"]["basis"].(string)
	note := strings.Join(r.Notes, " ")
	for _, want := range []string{"keeps 1.9 days of data", "7 needed for right-sizing"} {
		if !strings.Contains(basis, want) || !strings.Contains(note, want) {
			t.Errorf("basis %q or note %q lacks %q", basis, note, want)
		}
	}
	for _, want := range []string{"persistent storage", "docs.redhat.com"} {
		if !strings.Contains(note, want) {
			t.Errorf("note %q lacks %q", note, want)
		}
	}
	if strings.Contains(basis, "docs.redhat.com") {
		t.Errorf("the advice is repeated on every row: %q", basis)
	}
}
