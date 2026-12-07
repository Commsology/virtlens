package diagnostics_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/neil1taylor/virtlens/internal/diagnostics"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

var hostile = []string{"../../../etc/cron.d/evil", "/etc/passwd", `a\b`, "line\nbreak", "tab\there", "ünï😀cödé", strings.Repeat("x", 300), ".hidden", "..", "a/../../b"}

func TestNamesFromTheClusterNeverEscapeTheArchive(t *testing.T) {
	for _, bad := range hostile {
		w := standard()
		w.of[kVMs] = []string{vmJSON(bad, bad)}
		w.of[kVMIs] = []string{vmiJSON(bad, bad, bad)}
		w.of[kNodes] = []string{`{"metadata":{"name":` + quote(bad) + `}}`}
		w.of[kPods] = []string{podJSON(bad, "virt-launcher-"+bad+"-abcde", bad, "virt-launcher"), podJSON("openshift-cnv", bad, bad, "virt-handler"), podJSON(bad, bad, bad, "virt-handler")}
		lg := &logs{lines: 2}
		for _, in := range []diagnostics.Input{vmInput(w.snapshot(t), bad, bad, lg.source()), nodeInput(w.snapshot(t), bad, lg.source())} {
			b := mustBuild(t, in) // checkName runs on every entry
			if !strings.HasPrefix(b.top, "virtlens-diagnostics-") {
				t.Errorf("%q: top directory %q", bad, b.top)
			}
			dir := t.TempDir()
			for name, body := range b.files {
				dest := filepath.Join(dir, b.top, filepath.FromSlash(name))
				if rel, err := filepath.Rel(dir, dest); err != nil || strings.HasPrefix(rel, "..") {
					t.Fatalf("%q extracts outside the folder: %s", name, dest)
				}
				if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(dest, body, 0o644); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
}

func TestTwoNamesThatCleanToTheSameNameGetTwoFiles(t *testing.T) {
	w := standard()
	w.of[kPods] = []string{podJSON("team-a", "virt-launcher-web-a/b", "node-1", "virt-launcher"), podJSON("team-a", "virt-launcher-web-a_b", "node-1", "virt-launcher")}
	w.of[kPods] = []string{podJSON("team-a", "virt-launcher-web-aaaaa", "node-1", "virt-launcher"), podJSON("team-a", "virt-launcher-web-aaaaa", "node-1", "virt-launcher")}
	lg := &logs{lines: 2}
	b := mustBuild(t, vmInput(w.snapshot(t), "team-a", "web", lg.source()))
	var n int
	for _, name := range b.names() {
		if strings.HasPrefix(name, "logs/") {
			n++
		}
	}
	if n != 2 {
		t.Errorf("%d log files, want 2: %v", n, b.names())
	}
}

func quote(s string) string { b, _ := json.Marshal(s); return string(b) }

func TestALogLongerThanTheLimitIsCutAndSaidToBe(t *testing.T) {
	lim := diagnostics.DefaultLimits()
	lim.EntryBytes, lim.LogLines = 64<<10, 1_000_000
	huge := func(context.Context, string, string, string, int) (io.ReadCloser, error) {
		return io.NopCloser(&endless{lines: 200000}), nil
	}
	in := vmInput(standard().snapshot(t), "team-a", "web", huge)
	in.Limits = lim
	b := mustBuild(t, in)
	body := b.text("logs/virt-launcher-web-abcde.log")
	if int64(len(body)) > lim.EntryBytes {
		t.Errorf("the log is %d bytes, over the limit %d", len(body), lim.EntryBytes)
	}
	if !strings.HasSuffix(body, "line 200000\n") {
		t.Errorf("the log lost its end, which is the part that matters: %q", body[max(0, len(body)-40):])
	}
	p, _ := b.part(b.manifest(), "logs/virt-launcher-web-abcde.log")
	if p.State != diagnostics.StatePartial || !strings.Contains(p.Reason, "limit") {
		t.Errorf("%+v", p)
	}
}

// endless writes "line N\n" for N up to lines, without holding them.
type endless struct {
	lines, next int
	pending     []byte
}

func (e *endless) Read(p []byte) (int, error) {
	if len(e.pending) == 0 {
		if e.next >= e.lines {
			return 0, io.EOF
		}
		e.next++
		e.pending = []byte("line " + itoa(e.next) + "\n")
	}
	n := copy(p, e.pending)
	e.pending = e.pending[n:]
	return n, nil
}

func TestTheCountOfFilesAndTheTotalSizeAreCapped(t *testing.T) {
	w := standard()
	var pods []string
	for i := range 300 {
		pods = append(pods, podJSON("team-a", "virt-launcher-web-p"+itoa(i), "node-1", "virt-launcher"))
	}
	w.of[kPods] = pods
	lg := &logs{lines: 100}
	lim := diagnostics.DefaultLimits()
	lim.Entries, lim.TotalBytes = 12, 40<<10
	in := vmInput(w.snapshot(t), "team-a", "web", lg.source())
	in.Limits = lim
	b := mustBuild(t, in)
	if len(b.files) > lim.Entries {
		t.Errorf("%d files, limit %d", len(b.files), lim.Entries)
	}
	var total int
	for _, body := range b.files {
		total += len(body)
	}
	if int64(total) > lim.TotalBytes {
		t.Errorf("%d bytes, limit %d", total, lim.TotalBytes)
	}
	m := b.manifest()
	skipped := 0
	for _, p := range m.Parts {
		if p.State == diagnostics.StateNotKnown && strings.Contains(p.Reason, "limit") {
			skipped++
		}
		if p.State != diagnostics.StateNotKnown && !b.has(p.Path) {
			t.Errorf("%s is listed as %s but has no file", p.Path, p.State)
		}
	}
	if skipped == 0 {
		t.Errorf("nothing was left out for the limit, or the manifest does not say so: %+v", m.Parts)
	}
	if !b.has("manifest.json") || !b.has("README.txt") {
		t.Errorf("the manifest and README must survive the limits: %v", b.names())
	}
}

func TestAListLongerThanTheEntryLimitIsCutAndSaidToBe(t *testing.T) {
	w := standard()
	var vmis []string
	for i := range 400 {
		vmis = append(vmis, vmiJSON("team-a", "vm-"+itoa(i), "node-1"))
	}
	w.of[kVMIs] = vmis
	lim := diagnostics.DefaultLimits()
	lim.EntryBytes = 20 << 10
	in := nodeInput(w.snapshot(t), "node-1", nil)
	in.Limits = lim
	b := mustBuild(t, in)
	if int64(len(b.files["objects/virtualmachineinstances.json"])) > lim.EntryBytes {
		t.Errorf("the list is %d bytes", len(b.files["objects/virtualmachineinstances.json"]))
	}
	var got []map[string]any
	b.json("objects/virtualmachineinstances.json", &got)
	p, _ := b.part(b.manifest(), "objects/virtualmachineinstances.json")
	if p.State != diagnostics.StatePartial || !strings.Contains(p.Reason, "of 400") || len(got) == 0 || len(got) >= 400 {
		t.Errorf("%d objects, part %+v", len(got), p)
	}
}

type countingWriter struct {
	n   atomic.Int64
	buf bytes.Buffer
}

func (c *countingWriter) Write(p []byte) (int, error) {
	c.n.Add(int64(len(p)))
	return c.buf.Write(p)
}

func TestTheFileCountLimitAloneLeavesPartsOutAndSaysSo(t *testing.T) {
	lim := diagnostics.DefaultLimits()
	lim.Entries = 6
	in := vmInput(standard().snapshot(t), "team-a", "web", nil)
	in.Limits = lim
	b := mustBuild(t, in)
	if len(b.files) > lim.Entries {
		t.Errorf("%d files, limit %d: %v", len(b.files), lim.Entries, b.names())
	}
	var left int
	for _, p := range b.manifest().Parts {
		if p.State == diagnostics.StateNotKnown && strings.Contains(p.Reason, "limit of 6 files") {
			left++
		}
	}
	if left == 0 || !b.has("manifest.json") || !b.has("README.txt") {
		t.Errorf("%d parts left out for the file limit: %v", left, b.names())
	}
}

func TestTheBundleIsStreamedNotHeldWhole(t *testing.T) {
	cw := &countingWriter{}
	var atLog int64 = -1
	src := func(_ context.Context, _, _, _ string, _ int) (io.ReadCloser, error) {
		atLog = cw.n.Load()
		return io.NopCloser(strings.NewReader("one line\n")), nil
	}
	in := vmInput(standard().snapshot(t), "team-a", "web", src)
	in.At = at
	if err := diagnostics.Build(t.Context(), cw, in); err != nil {
		t.Fatal(err)
	}
	if atLog < 100 {
		t.Errorf("when the log was read the writer had %d bytes: the files before it were held back, not streamed", atLog)
	}
}

func TestACancelledRequestStopsTheBuild(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	src := func(ctx context.Context, _, _, _ string, _ int) (io.ReadCloser, error) {
		cancel()
		return nil, ctx.Err()
	}
	in := vmInput(standard().snapshot(t), "team-a", "web", src)
	in.At = at
	if err := diagnostics.Build(ctx, io.Discard, in); err == nil {
		t.Errorf("a cancelled build reported success")
	}
}

var _ = snapshot.Object{}
