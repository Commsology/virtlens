package httpapi

import (
	"bytes"
	"context"
	"errors"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/migrationcheck"
	"github.com/neil1taylor/virtlens/internal/workbookdiff"
	"github.com/neil1taylor/virtlens/internal/xlsxworker"
)

// hangingReader is a reader whose child never answers until it is let go.
type hangingReader struct {
	xlsxworker.InProcess
	entered chan struct{}
	let     chan struct{}
}

func (h *hangingReader) wait(ctx context.Context) error {
	h.entered <- struct{}{}
	select {
	case <-h.let:
	case <-ctx.Done():
	case <-time.After(2 * time.Second): // a slot given back early lets the second upload in here: it must not hang the test
	}
	return errors.New("the child was let go")
}

func (h *hangingReader) RVTools(ctx context.Context, _ []byte) (*migrationcheck.File, error) {
	return nil, h.wait(ctx)
}

func (h *hangingReader) NativePair(ctx context.Context, _, _ []byte) (*workbookdiff.Book, *workbookdiff.Book, error) {
	return nil, nil, h.wait(ctx)
}

// The parsing slot is held for as long as the child reads, on both routes: a second upload has to wait
// behind a child that hangs, and gets the 429 when it has waited long enough. A slot given back before
// the child has answered would let many children run at once.
func TestTheParsingSlotIsHeldWhileTheChildReads(t *testing.T) {
	for name, route := range map[string]struct {
		path    string
		handler func(*checkState) http.HandlerFunc
		fields  []string
	}{
		"migration check": {checkPath, checkHandler, []string{"file"}},
		"comparison":      {diffPath, workbookDiff, []string{"old", "new"}},
	} {
		t.Run(name, func(t *testing.T) {
			state := newCheckState()
			state.slotWait = 150 * time.Millisecond
			reader := &hangingReader{entered: make(chan struct{}, 2), let: make(chan struct{})}
			state.parser = reader
			h := route.handler(state)
			post := func(user string) *httptest.ResponseRecorder {
				var body bytes.Buffer
				w := multipart.NewWriter(&body)
				for _, f := range route.fields {
					p, _ := w.CreateFormFile(f, f+".xlsx")
					_, _ = p.Write(smallXLSX(t))
				}
				_ = w.Close()
				sess := fakeSession(user)
				req := httptest.NewRequest("POST", route.path, &body)
				req.Header.Set("Content-Type", w.FormDataContentType())
				req.Header.Set("X-CSRF-Token", sess.CSRFToken)
				req = req.WithContext(context.WithValue(req.Context(), ctxKey{}, sess))
				rec := httptest.NewRecorder()
				h(rec, req)
				return rec
			}
			first := make(chan struct{})
			go func() { post("first"); close(first) }()
			select {
			case <-reader.entered:
			case <-time.After(5 * time.Second):
				t.Fatal("the first upload never reached the child")
			}
			if len(state.parsing) != maxParsing {
				t.Errorf("while the child reads, %d of %d parsing slots are held", len(state.parsing), maxParsing)
			}
			secondDone := make(chan *httptest.ResponseRecorder, 1)
			go func() { secondDone <- post("second") }()
			var rec *httptest.ResponseRecorder
			select {
			case rec = <-secondDone:
			case <-time.After(10 * time.Second): // a slot that is not held lets it into the child, and it would wait on a child that never answers
				close(reader.let)
				t.Fatal("the second upload was not answered within 10 seconds")
			}
			if rec.Code != 429 || rec.Header().Get("Retry-After") == "" {
				t.Errorf("a second upload behind a child that hangs got %d %s", rec.Code, rec.Body)
			}
			close(reader.let)
			select {
			case <-first:
			case <-time.After(10 * time.Second):
				t.Fatal("the first upload was not answered within 10 seconds of the child being let go")
			}
			if len(state.parsing) != 0 {
				t.Errorf("%d parsing slots are held after the child answered", len(state.parsing))
			}
		})
	}
}
