package xlsxworker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/export"
	"github.com/neil1taylor/virtlens/internal/tables"
	"github.com/neil1taylor/virtlens/internal/workbookdiff"
	"github.com/neil1taylor/virtlens/internal/xlsxguard/xlsxtest"
	"github.com/neil1taylor/virtlens/internal/xlsxworker/workertest"
)

func TestMain(m *testing.M) {
	code := m.Run()
	workertest.Clean()
	os.Exit(code)
}

func process(t *testing.T) *Process {
	p := &Process{Exe: workertest.Build(t, workertest.Plain), MemoryLimit: DefaultMemoryLimit, Timeout: DefaultTimeout}
	if !Limited {
		p.MemoryLimit = 0
	}
	return p
}

// runOne runs a child of any kind, with the deadline of one file.
func runOne(p *Process, kind string, data []byte) (*reply, error) {
	ctx, cancel := p.deadline(context.Background())
	defer cancel()
	return p.run(ctx, context.Background(), kind, data)
}

// within runs fn and fails fast, as an error, when it takes more than d: a child that is never killed
// would otherwise hold a test until the test binary's own ten minutes.
func within(d time.Duration, fn func() error) error {
	done := make(chan error, 1)
	go func() { done <- fn() }()
	select {
	case err := <-done:
		return err
	case <-time.After(d):
		return errors.New("took longer than the test allows: the child was not killed")
	}
}

func nativeWorkbook(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := export.Workbook(&b, demo.Snapshot(), export.Info{Version: "t", ClusterFallback: "demo"}); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestAWorkbookReadInAChildIsTheWorkbookReadInThisProcess(t *testing.T) {
	p := process(t)
	rv, _, _ := xlsxtest.RVToolsShape(50).Build()
	want, err := InProcess{}.RVTools(context.Background(), rv)
	if err != nil {
		t.Fatal(err)
	}
	got, err := p.RVTools(context.Background(), rv)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("an RVTools file read in a child differs: %d VMs against %d", len(got.VMs), len(want.VMs))
	}
	native := nativeWorkbook(t)
	a, err := InProcess{}.Native(context.Background(), native)
	if err != nil {
		t.Fatal(err)
	}
	b, err := p.Native(context.Background(), native)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(workbookdiff.Compare(a, a), workbookdiff.Compare(b, b)) || !reflect.DeepEqual(workbookdiff.Compare(a, b), workbookdiff.Compare(a, a)) {
		t.Error("a VirtLens workbook read in a child compares differently")
	}
}

func TestAProblemInTheFileIsTheSameProblemInAChild(t *testing.T) {
	p := process(t)
	_, inErr := InProcess{}.RVTools(context.Background(), []byte("just text"))
	_, err := p.RVTools(context.Background(), []byte("just text"))
	var prob Problem
	if !errors.As(err, &prob) || err.Error() != inErr.Error() {
		t.Errorf("in a child %v; here %v", err, inErr)
	}
	_, err = p.Native(context.Background(), []byte("just text"))
	if !errors.As(err, &prob) || !strings.Contains(err.Error(), "Excel") {
		t.Errorf("native: %v", err)
	}
}

func TestAChildThatCrashesHangsOrFloodsCostsAPlainRefusal(t *testing.T) {
	p := process(t)
	p.Timeout = 500 * time.Millisecond
	for _, kind := range []string{"test-crash", "test-hang", "test-flood"} {
		start := time.Now()
		var err error
		peak := xlsxtest.Measure(func() { err = within(10*time.Second, func() error { _, e := runOne(p, kind, []byte("x")); return e }) }).Peak
		if peak > 140<<20 {
			t.Errorf("%s: the server held %d MiB while the child sent its output", kind, peak>>20)
		}
		var u *Unreadable
		if !errors.As(err, &u) {
			t.Errorf("%s: %v, want an Unreadable", kind, err)
			continue
		}
		if !strings.Contains(u.Error(), "memory and time limits") {
			t.Errorf("%s: the sentence is %q", kind, u.Error())
		}
		if took := time.Since(start); took > 10*time.Second {
			t.Errorf("%s took %v", kind, took)
		}
	}
}

func TestTheChildIsGivenNothingOfTheEnvironmentAndAllOfTheInput(t *testing.T) {
	t.Setenv("S188_SECRET", "token-123")
	p := process(t)
	_, err := runOne(p, "test-env", nil)
	if err == nil || err.Error() != "secret=[]" {
		t.Errorf("the child saw the environment: %v", err)
	}
	_, err = runOne(p, "test-input", bytes.Repeat([]byte("x"), 3<<20))
	if err == nil || err.Error() != "read 3145728 bytes" {
		t.Errorf("the child read %v", err)
	}
}

func TestAnAskedForCancelStopsTheChildAndIsNotAnUnreadableFile(t *testing.T) {
	p := process(t)
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	p.Timeout = time.Minute
	start := time.Now()
	dctx, cancelD := p.deadline(ctx)
	defer cancelD()
	_, err := p.run(dctx, ctx, "test-hang", nil)
	var u *Unreadable
	if !errors.Is(err, context.DeadlineExceeded) || errors.As(err, &u) {
		t.Errorf("error %v: want the caller's own deadline, not an unreadable file", err)
	}
	if time.Since(start) > 10*time.Second {
		t.Errorf("took %v", time.Since(start))
	}
}

// ---- hostile files: the child is a safety net by itself, with the counting check off, and
// ---- the check refuses them first when it is on

var shapes = []struct {
	name string
	file func() []byte
}{
	{"20 million nested elements", func() []byte { return xlsxtest.NestedBomb(20_000_000) }},
	{"a 180 MiB comment", func() []byte { return xlsxtest.CommentBomb(180) }},
	{"180 MiB of CDATA in a cell", func() []byte { return xlsxtest.CDATABomb(180) }},
	{"99 nested elements of 60 000 namespace declarations", func() []byte { return xlsxtest.NamespaceBomb(60_000) }},
	{"the same part twice, the second 30 million nested elements", func() []byte { return xlsxtest.DuplicateEntryBomb(30_000_000) }},
	{"3.5 million shared strings", func() []byte { return xlsxtest.SharedStringBomb("vInfo", "VM", 3_500_000) }},
}

func TestWithTheCheckOffTheChildIsStillKilledAndTheServerStaysSmall(t *testing.T) {
	workertest.RequireLimited(t, Limited)
	p := process(t)
	p.Exe = workertest.Build(t, workertest.NoGuard) // reads without the counting check
	p.Timeout = 40 * time.Second
	var child Stats
	p.OnStats = func(_ string, s Stats) { child = s }
	for _, sh := range shapes {
		data := sh.file()
		child = Stats{}
		var err error
		s := xlsxtest.Measure(func() { _, err = p.RVTools(context.Background(), data) })
		var u *Unreadable
		var prob Problem
		t.Logf("%s: file %d KiB, %v, server heap %d MiB, child peak %d MiB resident, %d MiB data; %v", sh.name, len(data)>>10, s.Took, s.Peak>>20, child.VmHWM>>10, child.VmData>>10, err)
		if !errors.As(err, &u) && !errors.As(err, &prob) {
			t.Errorf("%s: %v", sh.name, err)
		}
		// The data is held here as well as sent; the server holds no more than that.
		if s.Peak > 3*uint64(len(data))+64<<20 {
			t.Errorf("%s: the server held %d MiB while the child read a %d KiB file", sh.name, s.Peak>>20, len(data)>>10)
		}
	}
}

func TestWithTheCheckOnEveryShapeIsRefusedAtOnceByTheChild(t *testing.T) {
	p := process(t)
	for _, sh := range shapes {
		data := sh.file()
		start := time.Now()
		_, err := p.RVTools(context.Background(), data)
		var prob Problem
		if !errors.As(err, &prob) {
			t.Errorf("%s: %v, want a refusal", sh.name, err)
		}
		if took := time.Since(start); took > 30*time.Second {
			t.Errorf("%s took %v", sh.name, took)
		}
	}
}

// The largest files the check accepts are read within the limit the server gives the child.
func TestTheLargestFilesTheCheckAcceptsAreReadWithinTheServersLimit(t *testing.T) {
	workertest.RequireLimited(t, Limited)
	p := New()
	p.Exe = workertest.Build(t, workertest.Plain)
	for _, e := range [][2]int{{750_000, 66}, {10, 185}, {420_000, 120}} {
		data := xlsxtest.Dense("vInfo", []string{"VM"}, e[0], 0, int64(e[1])<<20)
		var st Stats
		p.OnStats = func(_ string, s Stats) { st = s }
		_, err := p.RVTools(context.Background(), data)
		var prob Problem
		if err != nil && !errors.As(err, &prob) {
			t.Errorf("%d strings and %d MiB: %v", e[0], e[1], err)
		}
		t.Logf("%d strings and %d MiB: child resident %d MiB, data %d MiB of %d", e[0], e[1], st.VmHWM>>10, st.VmData>>10, p.MemoryLimit>>20)
	}
}

func TestTheChildLimitsItselfBeforeItReadsAndTellsTheKernelToStopItFirst(t *testing.T) {
	workertest.RequireLimited(t, Limited)
	p := process(t)
	var s Stats
	p.OnStats = func(_ string, got Stats) { s = got }
	if _, err := p.RVTools(context.Background(), []byte("x")); err == nil {
		t.Fatal("text was read as a workbook")
	}
	if s.DataLimit != int64(p.MemoryLimit>>10) || s.OomScoreAdj != 1000 || s.GoMemLimit != int64(p.MemoryLimit/4*3) {
		t.Errorf("the child reports a data limit of %d KiB, oom_score_adj %d and a Go limit of %d bytes; want %d, 1000 and %d", s.DataLimit, s.OomScoreAdj, s.GoMemLimit, p.MemoryLimit>>10, p.MemoryLimit/4*3)
	}
}

func TestTheChildKeepsWithinTheMemoryLimitItIsGiven(t *testing.T) {
	workertest.RequireLimited(t, Limited)
	p := process(t)
	var s Stats
	p.OnStats = func(_ string, got Stats) { s = got }
	rv, _, _ := xlsxtest.RVToolsShape(50).Build()
	if _, err := p.RVTools(context.Background(), rv); err != nil {
		t.Fatal(err)
	}
	if s.VmData <= 0 || s.VmData > int64(p.MemoryLimit>>10) {
		t.Errorf("the child's data was %d KiB with a limit of %d", s.VmData, p.MemoryLimit>>10)
	}
}

// The child's memory limit is 40% over the most that one read of the largest accepted file took
// (560 MiB of writable memory, measured on Linux; the pages say how).
func TestTheChildsLimitIs40PercentOverTheMostAReadTook(t *testing.T) {
	const measuredWorstDataMiB = 560
	if DefaultMemoryLimit < measuredWorstDataMiB*14/10<<20 || DefaultMemoryLimit > measuredWorstDataMiB*15/10<<20 {
		t.Errorf("the limit is %d MiB; 40%% over %d MiB is %d", DefaultMemoryLimit>>20, measuredWorstDataMiB, measuredWorstDataMiB*14/10)
	}
	if DefaultTimeout != time.Minute {
		t.Errorf("a child may run %v", DefaultTimeout)
	}
}

func TestAWorkbookThatIsStoredAsJSONFitsWhatTheChildMaySend(t *testing.T) {
	var b bytes.Buffer
	if err := json.NewEncoder(&b).Encode(&reply{Problem: "x"}); err != nil {
		t.Fatal(err)
	}
	if MaxOutput < 16<<20 || MaxOutput > 64<<20 || MaxInput < 50<<20 {
		t.Errorf("the child may read %d and send %d bytes", MaxInput, MaxOutput)
	}
}

func tinyNative(t *testing.T) []byte {
	t.Helper()
	vms, _ := tables.Get("vms")
	var heads []string
	for _, key := range []string{"name", "uid"} {
		for _, c := range vms.Columns {
			if c.Key == key {
				heads = append(heads, tables.HeaderOf(c))
			}
		}
	}
	return xlsxtest.Wide("Virtual machines", heads, 0, 2, 3)
}

func TestOnLinuxTheChildsMemoryCanBeLimited(t *testing.T) {
	if runtime.GOOS == "linux" && !Limited {
		t.Fatal("Limited is false on Linux: the server would read uploads in its own process")
	}
}

// A comparison reads two files in two children; the slot is held for one deadline, not two.
func TestAComparisonHoldsTheSlotNoLongerThanOneDeadline(t *testing.T) {
	p := process(t)
	p.Exe = workertest.Build(t, workertest.Slow) // waits half a second before it reads
	// How long one file takes here, start of the child included, depends on the load of the
	// machine, so the deadlines are taken from a measure and not fixed.
	p.Timeout = time.Minute
	one := time.Hour
	for range 5 { // the fastest of five: a read that a burst of load slowed would make the deadline too long
		begun := time.Now()
		if _, err := p.Native(context.Background(), tinyNative(t)); err != nil {
			t.Fatalf("one slow file: %v", err)
		}
		one = min(one, time.Since(begun))
	}
	if _, _, err := p.NativePair(context.Background(), tinyNative(t), tinyNative(t)); err != nil {
		t.Fatalf("two slow files in a deadline of a minute: %v", err)
	}
	p.Timeout = one * 3 / 2 // one file fits, two do not
	start := time.Now()
	_, _, err := p.NativePair(context.Background(), tinyNative(t), tinyNative(t))
	var u *Unreadable
	if !errors.As(err, &u) {
		t.Fatalf("%v, want an Unreadable", err)
	}
	if took := time.Since(start); took > p.Timeout+2*time.Second+one {
		t.Errorf("a comparison of two slow files held the slot for %v with a deadline of %v", took, p.Timeout)
	}
	p.Timeout = time.Minute
	if _, err := p.Native(context.Background(), tinyNative(t)); err != nil {
		t.Errorf("one file after a comparison that ran out of time: %v", err)
	}
}

func TestAChildThatCannotBeStartedIsUnavailableAndNotAFileThatCannotBeRead(t *testing.T) {
	p := &Process{Exe: "/nonexistent/virtlens", Timeout: time.Second}
	_, err := p.RVTools(context.Background(), []byte("x"))
	var un *Unavailable
	var ur *Unreadable
	if !errors.As(err, &un) || errors.As(err, &ur) || !strings.Contains(err.Error(), "Try again") {
		t.Errorf("error %v", err)
	}
	if _, _, err := p.NativePair(context.Background(), []byte("x"), []byte("x")); !errors.As(err, &un) {
		t.Errorf("a pair: %v", err)
	}
}

func TestAChildThatSendsAGoodReplyAndThenExitsWithAnErrorIsRefused(t *testing.T) {
	p := process(t)
	_, err := runOne(p, "test-badexit", nil)
	var u *Unreadable
	var prob Problem
	if !errors.As(err, &u) || errors.As(err, &prob) {
		t.Errorf("error %v: the exit status was ignored", err)
	}
}

// A child that sends for ever is killed as soon as it has sent the limit, not at the deadline.
func TestAChildThatSendsForEverIsKilledAtTheLimit(t *testing.T) {
	p := process(t)
	p.Timeout = 6 * time.Second
	start := time.Now()
	var err error
	peak := xlsxtest.Measure(func() {
		err = within(20*time.Second, func() error { _, e := runOne(p, "test-endless", nil); return e })
	}).Peak
	var u *Unreadable
	if !errors.As(err, &u) {
		t.Fatalf("error %v", err)
	}
	if took := time.Since(start); took > 40*time.Second {
		t.Errorf("took %v: the child was killed at the deadline and not at the limit", took)
	}
	if peak > 140<<20 {
		t.Errorf("the server held %d MiB", peak>>20)
	}
}

// Every child is waited for: none is left as a zombie of this process.
func TestNoChildIsLeftBehind(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("reads /proc")
	}
	p := process(t)
	p.Timeout = time.Second
	for _, kind := range []string{"test-crash", "test-hang", "test-flood", "test-badexit", "test-endless"} {
		_, _ = runOne(p, kind, nil)
	}
	_, _ = p.RVTools(context.Background(), []byte("x"))
	time.Sleep(100 * time.Millisecond)
	if kids := childrenOfThisProcess(t); len(kids) != 0 {
		t.Errorf("children left: %v", kids)
	}
}

func childrenOfThisProcess(t *testing.T) []string {
	t.Helper()
	entries, _ := filepath.Glob("/proc/[0-9]*/stat")
	me := os.Getpid()
	var out []string
	for _, f := range entries {
		raw, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		text := string(raw)
		rest := text[strings.LastIndex(text, ")")+2:]
		fields := strings.Fields(rest) // state, ppid, ...
		if len(fields) > 1 && fields[1] == strconv.Itoa(me) {
			out = append(out, f+" "+fields[0])
		}
	}
	return out
}

func TestAChildClosesItselfToOtherProcessesOfTheSameUser(t *testing.T) {
	workertest.RequireLimited(t, Limited)
	p := process(t)
	r, err := runOne(p, "test-harden", nil)
	if err != nil {
		t.Fatal(err)
	}
	if r.Stats.Dumpable != 0 {
		t.Errorf("the child is dumpable (%d) after Harden", r.Stats.Dumpable)
	}
	var s Stats
	p.OnStats = func(_ string, got Stats) { s = got }
	if _, err := p.RVTools(context.Background(), []byte("x")); err == nil {
		t.Fatal("text was read as a workbook")
	}
	if s.Dumpable != 0 {
		t.Errorf("the worker's own child is dumpable (%d) while it reads a file", s.Dumpable)
	}
}

func TestWhatTheChildWritesOnItsErrorOutputIsNeverLogged(t *testing.T) {
	for in, want := range map[string]string{
		"": "nothing", "fatal error: runtime: out of memory\ngoroutine 1": "out of memory",
		"fatal error: all goroutines are asleep": "a fatal error of the Go runtime",
		"panic: the cell said Jane Doe's salary": "a panic", "Jane Doe's salary": "text not logged",
	} {
		got := kindOfMessage(in)
		if got != want || strings.Contains(got, "Jane") {
			t.Errorf("%q is logged as %q, want %q", in, got, want)
		}
	}
}

// What the child could not do for itself it sends back, and the server logs it, once.
func TestAWarningOfTheChildIsLoggedOnce(t *testing.T) {
	workertest.RequireLimited(t, Limited)
	var logged bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })
	p := process(t)
	p.Exe = workertest.Build(t, workertest.NoOOM)
	for range 3 {
		if _, err := p.RVTools(context.Background(), []byte("x")); err == nil {
			t.Fatal("text was read as a workbook")
		}
	}
	if n := strings.Count(logged.String(), "could not do all it was meant to"); n != 1 || !strings.Contains(logged.String(), "oom_score_adj") {
		t.Errorf("the warning was logged %d times, want once: %s", n, logged.String())
	}
}

// A child that cannot limit its own memory has not read the file: it is not a file that cannot be read.
func TestAChildThatCannotLimitItsMemoryIsUnavailable(t *testing.T) {
	workertest.RequireLimited(t, Limited)
	p := process(t)
	p.Exe = workertest.Build(t, workertest.NoLimit)
	_, err := p.RVTools(context.Background(), []byte("x"))
	var un *Unavailable
	var ur *Unreadable
	if !errors.As(err, &un) || errors.As(err, &ur) {
		t.Errorf("error %v", err)
	}
}

// The reply of the child is read by the server, never by a page: "<", ">" and "&" are one byte in it, not
// the six that Go's JSON writes by default, so that text full of them is not refused for being larger
// than the 32 MiB a reply may be.
func TestTheChildWritesLessThanGreaterThanAndAmpersandAsOneByte(t *testing.T) {
	data := xlsxtest.ChangedFilled("Virtual machines", []string{"VM name", "UID"}, 4, 30, "&lt;&gt;&amp;", 2, "&lt;&gt;&amp;")
	var out bytes.Buffer
	if code := Main([]string{Native}, bytes.NewReader(data), &out); code != 0 {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(out.String(), "<>&") || strings.Contains(out.String(), `\u003c`) || strings.Contains(out.String(), `\u0026`) {
		t.Errorf("the reply writes them as escapes: %.300s", out.String())
	}
	var r reply
	if err := json.Unmarshal(out.Bytes(), &r); err != nil || r.Book == nil || r.Problem != "" {
		t.Errorf("%v %q", err, r.Problem)
	}
}
