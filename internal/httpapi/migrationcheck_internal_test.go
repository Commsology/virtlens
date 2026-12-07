package httpapi

import (
	"bytes"
	"context"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/migrationcheck"
	"github.com/neil1taylor/virtlens/internal/session"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/xuri/excelize/v2"
)

func smallFile(t *testing.T) *migrationcheck.File {
	t.Helper()
	f := excelize.NewFile()
	_ = f.SetSheetName("Sheet1", "vInfo")
	_ = f.SetCellStr("vInfo", "A1", "VM")
	_ = f.SetCellStr("vInfo", "A2", "ghost")
	var b bytes.Buffer
	_ = f.Write(&b)
	parsed, err := migrationcheck.Parse(b.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

func checkHandler(state *checkState) http.HandlerFunc {
	snap := demo.Snapshot()
	return migrationCheck(state, func(*http.Request) (*snapshot.Snapshot, error) { return snap, nil },
		func(w http.ResponseWriter, _ *http.Request, _ error) { w.WriteHeader(500) })
}

// The report is made once for a file and a snapshot, not on every read.
func TestASecondReadReturnsTheCachedReport(t *testing.T) {
	state := newCheckState()
	_ = state.keep(nil, &heldFile{file: smallFile(t), name: "x.xlsx"})
	h := checkHandler(state)
	for range 2 {
		rec := httptest.NewRecorder()
		h(rec, httptest.NewRequest("GET", checkPath, nil))
		if rec.Code != 200 {
			t.Fatal(rec.Code, rec.Body)
		}
	}
	held := state.get(nil)
	first := held.cached.report
	rec := httptest.NewRecorder()
	h(rec, httptest.NewRequest("GET", checkPath+"?matchedPage=2", nil))
	if held.cached.report != first || first == nil {
		t.Error("the report was made again for the same file and snapshot")
	}
}

func TestANewSnapshotMakesTheReportAgain(t *testing.T) {
	state := newCheckState()
	_ = state.keep(nil, &heldFile{file: smallFile(t), name: "x.xlsx"})
	snap := demo.Snapshot()
	h := migrationCheck(state, func(*http.Request) (*snapshot.Snapshot, error) { return snap, nil }, nil)
	h(httptest.NewRecorder(), httptest.NewRequest("GET", checkPath, nil))
	first := state.get(nil).cached.report
	snap = demo.Snapshot()
	h(httptest.NewRecorder(), httptest.NewRequest("GET", checkPath, nil))
	if state.get(nil).cached.report == first {
		t.Error("a refreshed snapshot kept the old report")
	}
}

// The body of an upload is received before the parsing slot is taken, so a client that
// sends slowly holds a place to receive, not the slot. Places to receive are few, so
// that many 50 MB bodies are never held.
type countingBody struct{ read int }

func (c *countingBody) Read([]byte) (int, error) { c.read++; return 0, errors.New("read") }

func TestWhenEveryPlaceToReceiveIsTakenAnotherUploadIsRefusedWithoutReadingItsBody(t *testing.T) {
	state := newCheckState()
	state.token = "tok"
	for range maxReceiving {
		state.receiving <- struct{}{}
	}
	body := &countingBody{}
	req := httptest.NewRequest("POST", checkPath, body)
	req.Header.Set("Content-Type", "multipart/form-data; boundary=x")
	req.Header.Set("X-CSRF-Token", "tok")
	rec := httptest.NewRecorder()
	checkHandler(state)(rec, req)
	if rec.Code != 429 || body.read != 0 || rec.Header().Get("Retry-After") == "" {
		t.Errorf("status %d, body read %d times", rec.Code, body.read)
	}
}

// stalledUpload starts an upload as the session whose body never ends until release is
// called, and returns once the handler is reading it.
func stalledUpload(t *testing.T, h http.HandlerFunc, sess *session.Session) (release func(), done <-chan *httptest.ResponseRecorder) {
	t.Helper()
	pr, pw := io.Pipe()
	req := httptest.NewRequest("POST", checkPath, pr)
	req.Header.Set("Content-Type", "multipart/form-data; boundary=xx")
	req.Header.Set("X-CSRF-Token", sess.CSRFToken)
	req = req.WithContext(context.WithValue(req.Context(), ctxKey{}, sess))
	rec := httptest.NewRecorder()
	out := make(chan *httptest.ResponseRecorder, 1)
	go func() { h(rec, req); out <- rec }()
	_, _ = pw.Write([]byte("--xx\r\nContent-Disposition: form-data; name=\"file\"; filename=\"a.xlsx\"\r\n\r\nPK"))
	time.Sleep(100 * time.Millisecond)
	return func() { _ = pw.CloseWithError(errors.New("client gone")) }, out
}

func TestAClientThatStallsHoldsNoParsingSlot(t *testing.T) {
	state := newCheckState()
	h := checkHandler(state)
	release, done := stalledUpload(t, h, fakeSession("slow"))
	defer func() { release(); <-done }()
	if rec := uploadAs(t, h, fakeSession("quick")); rec.Code != 200 {
		t.Fatalf("while another session stalled, a good upload got %d %s", rec.Code, rec.Body)
	}
	if len(state.parsing) != 0 {
		t.Errorf("%d parsing slot(s) are held by a stalled upload", len(state.parsing))
	}
}

func TestOneSessionCannotHaveTwoUploadsInFlight(t *testing.T) {
	state := newCheckState()
	h := checkHandler(state)
	a := fakeSession("a")
	release, done := stalledUpload(t, h, a)
	rec := uploadAs(t, h, a)
	if rec.Code != 429 || !strings.Contains(rec.Body.String(), "already have a file") {
		t.Errorf("a second upload from one session got %d %s", rec.Code, rec.Body)
	}
	release()
	<-done
	if rec := uploadAs(t, h, a); rec.Code != 200 {
		t.Errorf("after the first ended, an upload got %d %s: the place was not freed", rec.Code, rec.Body)
	}
}

func TestAnUploadWaitsForTheParsingSlotButNotForever(t *testing.T) {
	state := newCheckState()
	state.slotWait = 150 * time.Millisecond
	h := checkHandler(state)
	for range maxParsing {
		state.parsing <- struct{}{}
	}
	start := time.Now()
	rec := uploadAs(t, h, fakeSession("a"))
	if rec.Code != 429 || rec.Header().Get("Retry-After") == "" || time.Since(start) < 100*time.Millisecond {
		t.Errorf("status %d after %v", rec.Code, time.Since(start))
	}
	go func() { time.Sleep(50 * time.Millisecond); <-state.parsing }()
	state.slotWait = 5 * time.Second
	if rec := uploadAs(t, h, fakeSession("b")); rec.Code != 200 {
		t.Errorf("an upload that waited for a slot got %d %s", rec.Code, rec.Body)
	}
}

func TestAFileTooBigToHoldIsRefusedAndNotKept(t *testing.T) {
	state := newCheckState()
	state.maxHeld = 100 // bytes, counted
	h := &heldFile{file: smallFile(t), name: "x"}
	if _, err := h.reportFor(demo.Snapshot(), state.maxHeld); err == nil {
		t.Error("a file over the cap was admitted")
	}
}

// ---- the process-wide cap on what uploaded files and their reports hold ----

func smallXLSX(t *testing.T) []byte {
	t.Helper()
	f := excelize.NewFile()
	_ = f.SetSheetName("Sheet1", "vInfo")
	_ = f.SetCellStr("vInfo", "A1", "VM")
	_ = f.SetCellStr("vInfo", "A2", "ghost")
	var b bytes.Buffer
	_ = f.Write(&b)
	return b.Bytes()
}

func fakeSession(id string) *session.Session {
	return session.Transient(id, session.User{Name: id}, "c", nil, true, time.Now())
}

func uploadAs(t *testing.T, h http.HandlerFunc, sess *session.Session) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	p, _ := w.CreateFormFile("file", "x.xlsx")
	_, _ = p.Write(smallXLSX(t))
	_ = w.Close()
	req := httptest.NewRequest("POST", checkPath, &body)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("X-CSRF-Token", sess.CSRFToken)
	req = req.WithContext(context.WithValue(req.Context(), ctxKey{}, sess))
	rec := httptest.NewRecorder()
	h(rec, req)
	return rec
}

// sizeOfOne is what one small upload counts for.
func sizeOfOne(t *testing.T) int64 {
	t.Helper()
	state := newCheckState()
	a := fakeSession("probe")
	if rec := uploadAs(t, checkHandler(state), a); rec.Code != 200 {
		t.Fatal(rec.Code, rec.Body)
	}
	return totalOf(state)
}

func TestAnUploadThatWouldPushTheProcessOverItsCapIsRefusedWith429(t *testing.T) {
	one := sizeOfOne(t)
	if one <= 0 {
		t.Fatalf("an upload counts for %d", one)
	}
	state := newCheckState()
	state.cap = one + one/2
	h := checkHandler(state)
	a, b := fakeSession("a"), fakeSession("b")
	if rec := uploadAs(t, h, a); rec.Code != 200 {
		t.Fatal(rec.Code, rec.Body)
	}
	rec := uploadAs(t, h, b)
	if rec.Code != 429 || !strings.Contains(rec.Body.String(), "holding too many migration checks; try again later") || rec.Header().Get("Retry-After") == "" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if b.Held(heldKey) != nil || totalOf(state) != one {
		t.Errorf("a refused upload was kept: total %d, want %d", totalOf(state), one)
	}
	// Clearing a file, or the end of its session, frees room.
	state.clear(a)
	if totalOf(state) != 0 {
		t.Errorf("total after clear %d", totalOf(state))
	}
	if rec := uploadAs(t, h, b); rec.Code != 200 {
		t.Errorf("after room was made: %d %s", rec.Code, rec.Body)
	}
	a2 := fakeSession("a2")
	b.End()
	if rec := uploadAs(t, h, a2); rec.Code != 200 {
		t.Errorf("after a session ended: %d %s", rec.Code, rec.Body)
	}
}

func TestANewUploadByTheSameSessionReplacesItsOldOneInTheCount(t *testing.T) {
	one := sizeOfOne(t)
	state := newCheckState()
	state.cap = one + one/2
	h := checkHandler(state)
	a := fakeSession("a")
	for range 3 {
		if rec := uploadAs(t, h, a); rec.Code != 200 {
			t.Fatal(rec.Code, rec.Body)
		}
	}
	if totalOf(state) != one {
		t.Errorf("total %d, want %d", totalOf(state), one)
	}
}

// fakeClock is a clock that moves only when the test moves it.
type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func (f *fakeClock) Now() time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.t
}

func (f *fakeClock) Advance(d time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.t = f.t.Add(d)
}

// The idle time is read from the state's clock, so the test moves a fake one and runs
// what the timer would run, instead of sleeping and hoping the machine is not busy.
func TestAFileIsFreedAfterItsIdleTimeOnThePage(t *testing.T) {
	clock := &fakeClock{t: time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)}
	state := newCheckState()
	state.now = clock.Now
	state.idle = time.Hour // the real timer never fires during the test
	h := checkHandler(state)
	a := fakeSession("a")
	uploadAs(t, h, a)
	held := a.Held(heldKey).(*heldFile)
	for range 3 { // reading keeps it: each read comes before the idle time has passed since the last
		clock.Advance(40 * time.Minute)
		req := httptest.NewRequest("GET", checkPath, nil)
		h(httptest.NewRecorder(), req.WithContext(context.WithValue(req.Context(), ctxKey{}, a)))
		state.expire(held) // the timer firing
	}
	if a.Held(heldKey) == nil {
		t.Fatal("a file in use was freed")
	}
	clock.Advance(61 * time.Minute)
	state.expire(held)
	if a.Held(heldKey) != nil || totalOf(state) != 0 {
		t.Errorf("idle file kept: held %v, total %d", a.Held(heldKey) != nil, totalOf(state))
	}
}

// The timer itself runs expire, on the real clock; nothing reads the file, so the wait
// cannot make it too late, only slow.
func TestAnUnreadFileIsFreedWhenItsTimerFires(t *testing.T) {
	state := newCheckState()
	state.idle = 20 * time.Millisecond
	h := checkHandler(state)
	a := fakeSession("a")
	uploadAs(t, h, a)
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) && a.Held(heldKey) != nil {
		time.Sleep(10 * time.Millisecond)
	}
	if a.Held(heldKey) != nil || totalOf(state) != 0 {
		t.Errorf("idle file kept: held %v, total %d", a.Held(heldKey) != nil, totalOf(state))
	}
}

func totalOf(c *checkState) int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.total
}

// The pages say 60 seconds for a body and 30 seconds for the slot; a test pins both, and that a new
// state starts with them.
func TestTheUploadTimeLimitsAreWhatThePagesSay(t *testing.T) {
	if DefaultUploadReadTimeout != time.Minute || DefaultSlotWait != 30*time.Second {
		t.Errorf("a body may take %v and a received upload waits %v for the slot", DefaultUploadReadTimeout, DefaultSlotWait)
	}
	state := newCheckState()
	if state.bodyTimeout != DefaultUploadReadTimeout || state.slotWait != DefaultSlotWait || cap(state.receiving) != maxReceiving || cap(state.parsing) != maxParsing {
		t.Errorf("a new state has body %v, slot wait %v, %d places, %d slots", state.bodyTimeout, state.slotWait, cap(state.receiving), cap(state.parsing))
	}
}
