package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/neil1taylor/virtlens/internal/migrationcheck"
	"github.com/neil1taylor/virtlens/internal/session"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/xlsxworker"
)

const (
	checkPath      = "/api/v1/migration-check"
	checkClearPath = "/api/v1/migration-check/clear"
	heldKey        = "migrationcheck"

	// maxUpload is the largest RVTools file accepted.
	maxUpload = 50 << 20
	// maxParsing is how many uploads may be read at once, by the migration check and the
	// workbook comparison together: a workbook is a zip that expands in memory. A read of
	// the largest workbook that the limits accept measured 505 MiB resident, so with the
	// chart's 2048 MiB pod limit one read fits and two do not
	// (upload_memory_internal_test.go works the sum). A comparison reads its two files one
	// after the other in its one slot.
	maxParsing = 1
	// maxReceiving is how many upload bodies may be on their way in at once. The body is
	// received in full before the parsing slot is taken, so a client that sends slowly
	// holds one of these places, never the slot, and one session may hold only one. Each
	// place holds at most one request's files: 50 MB, or 100 MB for a comparison.
	maxReceiving = 2
	// DefaultSlotWait is how long a received upload waits for the parsing slot.
	DefaultSlotWait = 30 * time.Second
	// maxHeld is the most one session may hold, counted as the parsed file plus twice
	// the size of its report as JSON (the report in memory is larger than its JSON).
	maxHeld = 64 << 20
	// The report is sent a page of each list at a time.
	// DefaultMemory is the most all sessions together may hold in uploaded files and
	// their reports, counted the same way, unless the server is told otherwise.
	DefaultMemory = 256 << 20
	// idleFree is how long a file may sit unused before it is freed.
	idleFree = 30 * time.Minute
	// DefaultUploadReadTimeout is how long the body of an upload may take to arrive.
	// A place to receive is held while it does, so a client that sends its headers and
	// stalls cannot keep the places from everyone else for longer.
	DefaultUploadReadTimeout = time.Minute
	defaultPageSize          = 50
	maxPageSize              = 200
)

// userError is an error whose text is a sentence for the person using the page.
type userError string

func (e userError) Error() string { return string(e) }

const (
	errBusy = userError("The server is holding too many migration checks; try again later.")
)

const errTooBigToHold = userError("The check for this file is too large to keep. Clear the file and upload one with fewer VMs.")

// heldFile is one parsed RVTools file, kept in memory for one session. The
// uploaded bytes are not kept.
type heldFile struct {
	file *migrationcheck.File
	name string
	at   time.Time

	mu     sync.Mutex
	cached *cachedReport
	size   int64 // what the file and its report count for, as the caps count
}

// cachedReport is the report for one snapshot. The matching is made again only
// when the snapshot changes, which is when the cluster was read again.
type cachedReport struct {
	snap   *snapshot.Snapshot
	report *migrationcheck.Report
}

// reportFor returns the report for the snapshot, making it only if the cached one is
// for another snapshot. It fails when the file and its report together exceed max.
func (h *heldFile) reportFor(snap *snapshot.Snapshot, max int64) (*migrationcheck.Report, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.cached != nil && h.cached.snap == snap {
		return h.cached.report, nil
	}
	r := migrationcheck.Check(h.file, snap)
	size, err := json.Marshal(r)
	if err != nil || h.file.ApproxBytes()+2*int64(len(size)) > max {
		h.cached = nil
		return nil, errTooBigToHold
	}
	h.cached = &cachedReport{snap: snap, report: r}
	h.size = h.file.ApproxBytes() + 2*int64(len(size))
	return r, nil
}

// checkState holds the file in demo mode, where there are no sessions: one slot
// for the process. It also hands out the CSRF token the page sends back, since
// demo mode has no session to carry one, and counts what every held file and its
// report cost, so that all sessions together stay under one cap.
type checkState struct {
	mu      sync.Mutex
	demo    *heldFile
	token   string
	parsing chan struct{} // the slots that read a received workbook
	// receiving holds a place for each upload body on its way in; inflight the sessions
	// (or demo mode, which has none) that have an upload on its way in.
	receiving chan struct{}
	inflight  map[any]bool
	slotWait  time.Duration     // how long a received upload waits for a parsing slot
	parser    xlsxworker.Runner // reads a received workbook: in a child process of the server, or in it for tests and the demo
	// bodyTimeout is how long an upload's body may take to arrive.
	bodyTimeout time.Duration
	maxHeld     int64 // per session
	cap         int64 // all sessions
	idle        time.Duration
	now         func() time.Time // the clock the idle time is read from; a test replaces it
	total       int64
	entries     map[*heldFile]*entry
}

// entry is what the process counts for one held file.
type entry struct {
	sess  *session.Session // nil in demo mode
	size  int64
	last  time.Time
	timer *time.Timer
}

func newCheckState() *checkState {
	return &checkState{token: session.RandomToken(), parsing: make(chan struct{}, maxParsing), receiving: make(chan struct{}, maxReceiving), inflight: map[any]bool{}, slotWait: DefaultSlotWait, parser: xlsxworker.InProcess{}, bodyTimeout: DefaultUploadReadTimeout, maxHeld: maxHeld, cap: DefaultMemory,
		idle: idleFree, now: time.Now, entries: map[*heldFile]*entry{}}
}

func (c *checkState) heldLocked(sess *session.Session) *heldFile {
	if sess != nil {
		h, _ := sess.Held(heldKey).(*heldFile)
		return h
	}
	return c.demo
}

func (c *checkState) setLocked(sess *session.Session, h *heldFile) {
	switch {
	case sess == nil:
		c.demo = h
	case h == nil:
		sess.Hold(heldKey, nil)
	default:
		sess.Hold(heldKey, h)
	}
}

func (c *checkState) forgetLocked(h *heldFile) {
	if e := c.entries[h]; e != nil {
		e.timer.Stop()
		c.total -= e.size
		delete(c.entries, h)
	}
}

// sweepLocked stops counting files whose session has ended: the session dropped them.
func (c *checkState) sweepLocked() {
	for h, e := range c.entries {
		if e.sess == nil {
			continue
		}
		select {
		case <-e.sess.Done():
			c.forgetLocked(h)
		default:
		}
	}
}

// get is the file this session holds, counted as used now.
func (c *checkState) get(sess *session.Session) *heldFile {
	c.mu.Lock()
	defer c.mu.Unlock()
	h := c.heldLocked(sess)
	if e := c.entries[h]; e != nil {
		e.last = c.now()
	}
	return h
}

// keep holds a new file for the session in place of its old one, unless all sessions
// together would then hold more than the cap.
func (c *checkState) keep(sess *session.Session, h *heldFile) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sweepLocked()
	old := c.heldLocked(sess)
	var oldSize int64
	if e := c.entries[old]; e != nil {
		oldSize = e.size
	}
	if c.total-oldSize+h.size > c.cap {
		return errBusy
	}
	c.forgetLocked(old)
	c.setLocked(sess, h)
	e := &entry{sess: sess, size: h.size, last: c.now()}
	e.timer = time.AfterFunc(c.idle, func() { c.expire(h) })
	c.entries[h] = e
	c.total += h.size
	return nil
}

// clear drops the file the session holds.
func (c *checkState) clear(sess *session.Session) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.forgetLocked(c.heldLocked(sess))
	c.setLocked(sess, nil)
}

// resize counts a file again after its report was made for a new snapshot. If the
// total would pass the cap the file is dropped.
func (c *checkState) resize(sess *session.Session, h *heldFile) error {
	h.mu.Lock()
	size := h.size
	h.mu.Unlock()
	c.mu.Lock()
	defer c.mu.Unlock()
	e := c.entries[h]
	if e == nil {
		return nil
	}
	if c.total-e.size+size > c.cap {
		c.forgetLocked(h)
		c.setLocked(sess, nil)
		return errBusy
	}
	c.total += size - e.size
	e.size = size
	return nil
}

// expire frees a file nobody has used for the idle time, and tries again later if it was used since.
func (c *checkState) expire(h *heldFile) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e := c.entries[h]
	if e == nil {
		return
	}
	if left := c.idle - c.now().Sub(e.last); left > 0 {
		e.timer.Reset(left)
		return
	}
	if c.heldLocked(e.sess) == h {
		c.setLocked(e.sess, nil)
	}
	c.forgetLocked(h)
}

func (c *checkState) csrf(sess *session.Session) string {
	if sess != nil {
		return sess.CSRFToken
	}
	return c.token
}

func sessionIn(r *http.Request) *session.Session {
	s, _ := r.Context().Value(ctxKey{}).(*session.Session)
	return s
}

type checkResponse struct {
	Loaded     bool                   `json:"loaded"`
	CSRFToken  string                 `json:"csrfToken"`
	FileName   string                 `json:"fileName,omitempty"`
	UploadedAt *time.Time             `json:"uploadedAt,omitempty"`
	Sheets     []string               `json:"sheets,omitempty"`
	Scope      *checkScope            `json:"scope,omitempty"`
	Report     *migrationcheck.Report `json:"report,omitempty"`
	// PageSize and Page say which rows of each list of the report are in it.
	PageSize int            `json:"pageSize,omitempty"`
	Page     map[string]int `json:"page,omitempty"`
}

// pages says which page of each list was asked for, and how big a page is.
type pages struct {
	size int
	of   map[string]int
}

var pageLists = map[string]string{"matched": "matchedPage", "ambiguous": "ambiguousPage", "unmatched": "unmatchedPage", "openshiftUnmatched": "openshiftUnmatchedPage"}

func readPages(r *http.Request) (pages, error) {
	q := r.URL.Query()
	p := pages{size: defaultPageSize, of: map[string]int{}}
	if v := q.Get("pageSize"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > maxPageSize {
			return p, errors.New("pageSize must be a whole number from 1 to " + strconv.Itoa(maxPageSize))
		}
		p.size = n
	}
	for list, param := range pageLists {
		p.of[list] = 1
		if v := q.Get(param); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil || n < 1 {
				return p, errors.New(param + " must be a whole number from 1")
			}
			p.of[list] = n
		}
	}
	return p, nil
}

func slicePage[T any](all []T, page, size int) []T {
	from := (page - 1) * size
	if from >= len(all) {
		return []T{}
	}
	return all[from:min(from+size, len(all))]
}

// paged is the report with one page of each list. The counts in its summary are of the whole.
func (p pages) paged(r *migrationcheck.Report) *migrationcheck.Report {
	out := *r
	out.Matched = slicePage(r.Matched, p.of["matched"], p.size)
	out.Ambiguous = slicePage(r.Ambiguous, p.of["ambiguous"], p.size)
	out.Unmatched = slicePage(r.Unmatched, p.of["unmatched"], p.size)
	out.OpenShiftUnmatched = slicePage(r.OpenShiftUnmatched, p.of["openshiftUnmatched"], p.size)
	return &out
}

type checkScope struct {
	FullRead   bool `json:"fullRead"`
	Namespaces int  `json:"namespaces"`
}

// body builds the answer from the held file and the snapshot the caller may read.
func (c *checkState) body(sess *session.Session, snap *snapshot.Snapshot, p pages) (checkResponse, error) {
	out := checkResponse{CSRFToken: c.csrf(sess)}
	h := c.get(sess)
	if h == nil {
		return out, nil
	}
	report, err := h.reportFor(snap, c.maxHeld)
	if err != nil {
		c.clear(sess)
		return out, err
	}
	if err := c.resize(sess, h); err != nil {
		return out, err
	}
	at := h.at
	out.Loaded, out.FileName, out.UploadedAt, out.Sheets = true, h.name, &at, h.file.Sheets
	out.Scope = &checkScope{FullRead: snap.Scope.FullRead, Namespaces: len(snap.Scope.Namespaces)}
	out.Report, out.PageSize, out.Page = p.paged(report), p.size, p.of
	return out, nil
}

// csrfOK checks the token on a request that changes state. A request the proxy
// authenticated with a bearer token cannot be forged from another site, so it needs none.
func (c *checkState) csrfOK(r *http.Request, sess *session.Session) bool {
	if sess != nil && !csrfNeeded(r) {
		return true
	}
	want := c.csrf(sess)
	return want != "" && equal(want, r.Header.Get(csrfHeader))
}

func migrationCheck(state *checkState, src source, failed func(http.ResponseWriter, *http.Request, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sess := sessionIn(r)
		if r.Method == http.MethodPost && !state.csrfOK(r, sess) {
			writeError(w, http.StatusForbidden, "The request was refused. Reload the page and try again.")
			return
		}
		p, err := readPages(r)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		snap, err := src(r)
		if err != nil {
			failed(w, r, err)
			return
		}
		if r.Method == http.MethodPost && !state.read(w, r, sess, snap) {
			return
		}
		out, err := state.body(sess, snap, p)
		switch err {
		case nil:
		case errBusy:
			w.Header().Set("Retry-After", "60")
			writeError(w, http.StatusTooManyRequests, err.Error())
			return
		default:
			writeError(w, http.StatusRequestEntityTooLarge, err.Error())
			return
		}
		writeJSON(w, out)
	}
}

func migrationCheckClear(state *checkState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sess := sessionIn(r)
		if !state.csrfOK(r, sess) {
			writeError(w, http.StatusForbidden, "The request was refused. Reload the page and try again.")
			return
		}
		state.clear(sess)
		w.WriteHeader(http.StatusNoContent)
	}
}

// read takes the file part of the upload into memory, parses it and keeps it.
// It never uses ParseMultipartForm, which spools any part over 32 MiB to a
// temporary file. It answers the request itself and returns false when it fails.
func (c *checkState) read(w http.ResponseWriter, r *http.Request, sess *session.Session, snap *snapshot.Snapshot) bool {
	// A place to receive is taken before the body is read, so that few bodies are ever
	// held; the parsing slot only after it has been received in full.
	release, ok := c.admit(w, sess)
	if !ok {
		return false
	}
	defer release()
	defer c.limitBodyTime(w)()
	r.Body = http.MaxBytesReader(w, r.Body, maxUpload+(1<<20))
	mr, err := r.MultipartReader()
	if err != nil {
		writeError(w, http.StatusBadRequest, "Send the RVTools file as a multipart form with the file in a part named file.")
		return false
	}
	var data []byte
	name := ""
	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return tooBigOrBad(w, err)
		}
		if part.FormName() != "file" {
			continue
		}
		name = displayName(part.FileName())
		data, err = readPart(part, r.ContentLength)
		if err != nil {
			return tooBigOrBad(w, err)
		}
		break
	}
	if data == nil {
		writeError(w, http.StatusBadRequest, "No file came with the request. Send the RVTools file in a part named file.")
		return false
	}
	if len(data) > maxUpload {
		writeError(w, http.StatusRequestEntityTooLarge, "The file is larger than 50 MB. Export fewer sheets or one vCenter at a time.")
		return false
	}
	slot, ok := c.waitForSlot(w, r)
	if !ok {
		return false
	}
	f, err := c.parser.RVTools(r.Context(), data)
	slot()
	if err != nil {
		readFailed(w, err, "")
		return false
	}
	h := &heldFile{file: f, name: name, at: time.Now().UTC()}
	if _, err := h.reportFor(snap, c.maxHeld); err != nil {
		writeError(w, http.StatusRequestEntityTooLarge, err.Error())
		return false
	}
	if err := c.keep(sess, h); err != nil {
		w.Header().Set("Retry-After", "60")
		writeError(w, http.StatusTooManyRequests, err.Error())
		return false
	}
	return true
}

// admit gives the request a place to receive its upload, and notes that its session
// has an upload on its way in. It answers 429 itself, and returns false, when the session
// already has one or every place is taken. release gives both back.
func (c *checkState) admit(w http.ResponseWriter, sess *session.Session) (release func(), ok bool) {
	var key any = sess
	if sess == nil {
		key = c // demo mode has no sessions: all its requests are one
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.inflight[key] {
		writeError(w, http.StatusTooManyRequests, "You already have a file being uploaded. Wait for it to finish.")
		return nil, false
	}
	select {
	case c.receiving <- struct{}{}:
	default:
		w.Header().Set("Retry-After", "10")
		writeError(w, http.StatusTooManyRequests, "VirtLens is reading other files. Try again in a moment.")
		return nil, false
	}
	c.inflight[key] = true
	return func() {
		c.mu.Lock()
		delete(c.inflight, key)
		c.mu.Unlock()
		<-c.receiving
	}, true
}

// waitForSlot waits, for at most slotWait, for a parsing slot. It answers 429 itself,
// and returns false, when none came free; release gives the slot back.
func (c *checkState) waitForSlot(w http.ResponseWriter, r *http.Request) (release func(), ok bool) {
	timer := time.NewTimer(c.slotWait)
	defer timer.Stop()
	select {
	case c.parsing <- struct{}{}:
		return func() { <-c.parsing }, true
	case <-r.Context().Done():
	case <-timer.C:
	}
	w.Header().Set("Retry-After", "10")
	writeError(w, http.StatusTooManyRequests, "VirtLens is reading other files. Try again in a moment.")
	return nil, false
}

// readPart reads the part of an upload into a buffer made as large as the request says
// its body is (when it says), so that the buffer does not grow by doubling and hold
// twice the file for a while.
func readPart(part io.Reader, hint int64) ([]byte, error) {
	var buf bytes.Buffer
	if hint > 0 {
		buf.Grow(int(min(hint, maxUpload+1)))
	}
	_, err := buf.ReadFrom(io.LimitReader(part, maxUpload+1))
	return buf.Bytes(), err
}

// readFailed answers a request whose workbook could not be read: 413 with the one plain
// sentence when the child could not read it within the limits, and 400 with the reason
// when the file is not what it should be. prefix, when it is not empty, starts the 400's text.
func readFailed(w http.ResponseWriter, err error, prefix string) {
	var unreadable *xlsxworker.Unreadable
	var unavailable *xlsxworker.Unavailable
	switch {
	case errors.As(err, &unreadable):
		writeError(w, http.StatusRequestEntityTooLarge, prefix+err.Error())
	case errors.As(err, &unavailable):
		w.Header().Set("Retry-After", "10")
		writeError(w, http.StatusServiceUnavailable, err.Error())
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		writeError(w, http.StatusServiceUnavailable, "The request was cancelled before the file was read.")
	default:
		writeError(w, http.StatusBadRequest, prefix+err.Error())
	}
}

func tooBigOrBad(w http.ResponseWriter, err error) bool {
	var big *http.MaxBytesError
	if errors.As(err, &big) {
		writeError(w, http.StatusRequestEntityTooLarge, "The file is larger than 50 MB. Export fewer sheets or one vCenter at a time.")
		return false
	}
	writeError(w, http.StatusBadRequest, "The upload could not be read.")
	return false
}

// displayName is the uploaded file's name for showing back: no directories, no
// control characters, at most 120 characters.
func displayName(n string) string {
	n = path.Base(strings.ReplaceAll(n, "\\", "/"))
	n = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, n)
	if r := []rune(n); len(r) > 120 {
		n = string(r[:120])
	}
	if n == "." || n == "/" {
		return ""
	}
	return n
}

// limitBodyTime gives the request's body bodyTimeout to arrive, and returns the
// function that lifts the limit so the connection's next request is not cut.
func (c *checkState) limitBodyTime(w http.ResponseWriter) func() {
	rc := http.NewResponseController(w)
	if err := rc.SetReadDeadline(time.Now().Add(c.bodyTimeout)); err != nil {
		return func() {}
	}
	return func() { _ = rc.SetReadDeadline(time.Time{}) }
}
