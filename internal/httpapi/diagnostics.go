package httpapi

import (
	"context"
	"errors"
	"net/http"
	"time"

	"k8s.io/apimachinery/pkg/util/validation"

	"github.com/neil1taylor/virtlens/internal/diagnostics"
	"github.com/neil1taylor/virtlens/internal/export"
	"github.com/neil1taylor/virtlens/internal/session"
)

const (
	gzipContentType = "application/gzip"
	// DefaultDiagnosticsTimeout bounds one bundle: the reads of its logs and the writes to the client.
	DefaultDiagnosticsTimeout = 2 * time.Minute
)

// diagLimits are what keeps one slow or numerous download from holding the server.
type diagLimits struct {
	slots   chan struct{}
	timeout time.Duration
}

// maxBundles is how many bundles are built at once.
const maxBundles = 2

func newDiagLimits(timeout time.Duration) *diagLimits {
	if timeout == 0 {
		timeout = DefaultDiagnosticsTimeout
	}
	return &diagLimits{slots: make(chan struct{}, maxBundles), timeout: timeout}
}

// logsFor opens the logs of a request with the caller's own credentials, and
// wipes the copy when the request is done. It is nil in demo and recorded mode,
// which have no cluster.
type logsFor func(r *http.Request) (src diagnostics.LogSource, done func(), ok bool)

// diagnosticsBundle serves the bundle of one VM or node as a gzipped tar,
// streamed as it is built, from the snapshot the caller may read and, for logs,
// with the caller's own token. An object the caller cannot read is the same
// plain 404 as one that does not exist. A name that is not a Kubernetes name is
// a 404 too, so that no cluster text reaches a file name.
func diagnosticsBundle(kind diagnostics.Kind, src source, failed func(http.ResponseWriter, *http.Request, error), who caller, version string, logs logsFor, lim *diagLimits) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sub := diagnostics.Subject{Kind: kind, Namespace: r.PathValue("ns"), Name: r.PathValue("name")}
		missing := "No such VM."
		if kind == diagnostics.Node {
			missing = "No such node."
		}
		if (kind == diagnostics.VM && len(validation.IsDNS1123Label(sub.Namespace)) > 0) || len(validation.IsDNS1123Subdomain(sub.Name)) > 0 {
			writeError(w, http.StatusNotFound, missing)
			return
		}
		snap, err := src(r)
		if err != nil {
			failed(w, r, err)
			return
		}
		if !diagnostics.Exists(snap, sub) {
			writeError(w, http.StatusNotFound, missing)
			return
		}
		select {
		case lim.slots <- struct{}{}:
			defer func() { <-lim.slots }()
		default:
			w.Header().Set("Retry-After", "5")
			writeError(w, http.StatusTooManyRequests, "Other diagnostics bundles are being built. Try again in a few seconds.")
			return
		}
		in := diagnostics.Input{Snapshot: snap, Subject: sub, At: time.Now().UTC(), Version: version}
		_, fallback := who(r)
		in.Cluster = export.ClusterOf(snap, fallback).Name
		if logs != nil {
			source, done, ok := logs(r)
			if !ok {
				writeError(w, http.StatusUnauthorized, "Your session has ended.")
				return
			}
			defer done()
			in.Logs = source
		}
		ctx, cancel := context.WithTimeout(r.Context(), lim.timeout)
		defer cancel()
		// A client that stops reading must not hold the build, and a slot, for ever.
		// A writer that cannot take a deadline (a test recorder) is left alone.
		_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(lim.timeout))
		h := w.Header()
		h.Set("Content-Type", gzipContentType)
		h.Set("Content-Disposition", `attachment; filename="`+diagnostics.FileName(sub, in.Cluster, in.At)+`"`)
		h.Set("Cache-Control", "no-store")
		if err := diagnostics.Build(ctx, w, in); err != nil && !errors.Is(err, diagnostics.ErrNoSuchObject) {
			// The answer is already on its way, so the status cannot change; the
			// archive ends without its manifest, which a reader sees.
			panic(http.ErrAbortHandler)
		}
	}
}

// sessionLogs reads logs with the session's own credentials.
func sessionLogs(r *http.Request) (diagnostics.LogSource, func(), bool) {
	cfg, ok := sessionOf(r).Credentials()
	if !ok {
		return nil, nil, false
	}
	return diagnostics.KubeLogs(cfg), func() { session.Wipe(cfg) }, true
}
