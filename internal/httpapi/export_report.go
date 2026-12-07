package httpapi

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/neil1taylor/virtlens/internal/export"
)

// DefaultExportMaxBytes is the most one report export may hold.
const DefaultExportMaxBytes = 64 << 20

// DefaultExportConcurrency is how many report exports may be built at once. Each
// may hold up to DefaultExportMaxBytes, so the pod's memory limit bounds this.
const DefaultExportConcurrency = 2

var errTooLarge = errors.New("export too large")

// capped collects what is written and fails once it holds more than max bytes,
// so a huge selection stops early and never becomes half a file.
type capped struct {
	buf bytes.Buffer
	max int64
}

func (c *capped) Write(p []byte) (int, error) {
	if int64(c.buf.Len()+len(p)) > c.max {
		return 0, errTooLarge
	}
	return c.buf.Write(p)
}

func sizeText(n int64) string {
	switch {
	case n >= 1<<20 && n%(1<<20) == 0:
		return strconv.FormatInt(n>>20, 10) + " MiB"
	case n >= 1<<10 && n%(1<<10) == 0:
		return strconv.FormatInt(n>>10, 10) + " KiB"
	}
	return strconv.FormatInt(n, 10) + " bytes"
}

// exportReport serves the selected tables and VMs, from the caller's own
// snapshot, as one file: HTML, JSON, an Ansible inventory or a one-page PDF
// summary. The request is read and checked first (an unknown format, section or
// name is a 400 that says which); the file is written in pieces to a buffer that stops at
// the size cap, so the answer is a whole file or a plain error, and at most a few
// exports are built at once.
func exportReport(src source, failed func(http.ResponseWriter, *http.Request, error), who caller, version string, max int64, slots chan struct{}) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if len(r.URL.RawQuery) > export.MaxQueryBytes {
			writeError(w, http.StatusBadRequest, fmt.Sprintf("the request is longer than %d characters; choose fewer sections or values", export.MaxQueryBytes))
			return
		}
		q := r.URL.Query()
		format, err := export.ParseFormat(q.Get("format"))
		if err != nil {
			writeRequestError(w, err)
			return
		}
		sel, err := export.ParseSelection(q)
		if err != nil {
			writeRequestError(w, err)
			return
		}
		// A place is taken before the file is built and kept until it is sent.
		select {
		case slots <- struct{}{}:
			defer func() { <-slots }()
		default:
			w.Header().Set("Retry-After", "5")
			writeError(w, http.StatusTooManyRequests, "Other exports are being built. Try again in a few seconds.")
			return
		}
		snap, err := src(r)
		if err != nil {
			failed(w, r, err)
			return
		}
		user, fallback := who(r)
		at := time.Now().UTC()
		rep := export.BuildReport(snap, export.Info{User: user, Version: version, At: at, ClusterFallback: fallback}, sel)
		out := &capped{max: max}
		write := map[export.Format]func(io.Writer) error{
			export.FormatHTML: rep.WriteHTML, export.FormatJSON: rep.WriteJSON, export.FormatAnsible: rep.WriteAnsible, export.FormatPDF: rep.WritePDF,
		}[format]
		if err := write(out); err != nil {
			if errors.Is(err, errTooLarge) {
				writeError(w, http.StatusRequestEntityTooLarge, "This export is larger than "+sizeText(max)+". Choose fewer sections, or narrow the virtual machines by namespace, node or label, and try again.")
				return
			}
			writeError(w, http.StatusInternalServerError, "could not build the export")
			return
		}
		h := w.Header()
		h.Set("Content-Type", format.ContentType())
		h.Set("Content-Disposition", `attachment; filename="`+export.ReportFileName(rep.Cluster.Name, at, format)+`"`)
		h.Set("Cache-Control", "no-store")
		if format == export.FormatHTML {
			// The file is saved and opened on its own; if it is opened from here it still may fetch nothing.
			h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'")
		}
		h.Set("Content-Length", strconv.Itoa(out.buf.Len()))
		_, _ = w.Write(out.buf.Bytes())
	}
}

func writeRequestError(w http.ResponseWriter, err error) {
	var re *export.RequestError
	if errors.As(err, &re) {
		writeError(w, http.StatusBadRequest, re.Msg)
		return
	}
	writeError(w, http.StatusInternalServerError, "could not read the request")
}
