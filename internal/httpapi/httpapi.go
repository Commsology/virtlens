// Package httpapi holds the routes, security headers, compression and static
// file serving of the VirtLens server.
package httpapi

import (
	"compress/gzip"
	"encoding/json"
	"errors"
	"github.com/neil1taylor/virtlens/internal/auditlog"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"path"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/neil1taylor/virtlens/internal/checkups"
	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/diagnostics"
	"github.com/neil1taylor/virtlens/internal/guest"
	"github.com/neil1taylor/virtlens/internal/metrics"
	"github.com/neil1taylor/virtlens/internal/objectgraph"
	"github.com/neil1taylor/virtlens/internal/snapcache"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/updatecheck"
	"github.com/neil1taylor/virtlens/internal/xlsxworker"
)

// Config is everything the handler needs. Static holds the built web app.
type Config struct {
	Static   fs.FS
	Cluster  demo.ClusterInfo
	Snapshot *snapshot.Snapshot // demo mode: what the tables read; nil means an empty cluster
	Auth     *Auth              // nil is demo mode: no sign-in
	History  func(s *snapshot.Snapshot, ns, name string, rng metrics.Range, created, now time.Time) *metrics.VMHistory
	// Cache, with Auth, reads the cluster for each signed-in user. Without it a
	// signed-in server has no inventory and says so.
	Cache *snapcache.Cache
	// Clusters, when set, make this a several-cluster server: each request names
	// one (cluster=<name>) or, on the table and workbook routes, all of them.
	// It cannot be combined with Cache, Auth.InCluster or Auth.Single.
	Clusters []Cluster
	// ClusterTimeout is how long the all-clusters view waits for any one cluster.
	// Zero means DefaultClusterTimeout.
	ClusterTimeout time.Duration
	// Version is the VirtLens version a workbook says it was made by.
	Version string
	// MigrationCheckMemory is the most all sessions together may hold in uploaded
	// RVTools files and their reports, in bytes. Zero means DefaultMemory.
	MigrationCheckMemory int64
	// UploadReadTimeout is how long the body of an upload may take to arrive. Zero means DefaultUploadReadTimeout.
	UploadReadTimeout time.Duration
	// WorkbookReader reads the workbooks that are uploaded. Nil means in this process, behind the
	// counting check; the server sets a reader that uses a child process of its own.
	WorkbookReader xlsxworker.Runner
	// DiagnosticsTimeout bounds one diagnostics bundle, its reads and its writes. Zero means DefaultDiagnosticsTimeout.
	DiagnosticsTimeout time.Duration
	// SearchesPerMinute is how many searches one session may make in a minute. Zero means DefaultSearchesPerMinute.
	SearchesPerMinute int
	// ExportMaxBytes is the most one report export may hold. Zero means DefaultExportMaxBytes.
	ExportMaxBytes int64
	// Checkups, when set, adds the routes that run KubeVirt checkups and delete their runs (spec D11, --enable-checkups).
	// It needs Auth and Cache. Nil, the default, registers none: no route can create anything.
	Checkups *checkups.Runner
	// Audit, when set, reads the cluster's audit log from a LokiStack for the activity of a VM, with the
	// signed-in user's own token. Nil, as in demo mode and for recorded data, reads none.
	Audit *auditlog.Reader
	// ExportConcurrency is how many report exports may be built at once. Zero means DefaultExportConcurrency.
	ExportConcurrency int
	// Manual, when set, serves the user manual at /docs and /docs/... It needs no sign-in: it holds no cluster data
	// and reads nothing, and a person who cannot sign in needs it most. Nil, as in most tests, leaves /docs to the app.
	Manual http.Handler
	// Help, when set, answers GET /api/v1/help: the manual page of every page of the web interface and the console
	// plugin. It needs no sign-in, like the manual. Nil answers 404.
	Help http.Handler
	// LoopbackHostOnly refuses, on a server with no sign-in, any request whose Host is not a loopback name. The
	// server sets it when it listens on loopback (--fixture, and --demo on loopback), so a web page on another site
	// cannot read the bundle by rebinding its own name to 127.0.0.1. Single-user mode applies the same rule on its
	// own. Unset, as for a --demo that listens on another address, answers any Host.
	LoopbackHostOnly bool
	// Update, when set, is the opt-in update check (spec D8) whose answer the status reports. Nil is the check
	// turned off, the default, and the status says so.
	Update *updatecheck.Checker
	// Logger receives one line per request: its id, method, path (never the query string), status, size and
	// duration. It never receives a token or a cookie. Probes are logged at debug level. Nil logs nothing.
	Logger *slog.Logger
}

const contentSecurityPolicy = "default-src 'self'; script-src 'self'; style-src 'self'; " +
	"style-src-attr 'unsafe-inline'; img-src 'self' data:; font-src 'self' data:; " +
	"connect-src 'self'; object-src 'none'; base-uri 'none'; form-action 'self'; " +
	"frame-ancestors 'none'"

// router is a ServeMux that remembers the patterns registered on it, so a test
// can compare the server's endpoints with the list the security test covers.
type router struct {
	mux      *http.ServeMux
	patterns []string
}

func (r *router) HandleFunc(pattern string, h http.HandlerFunc) {
	r.patterns = append(r.patterns, pattern)
	r.mux.HandleFunc(pattern, h)
}

func (r *router) Handle(pattern string, h http.Handler) {
	r.patterns = append(r.patterns, pattern)
	r.mux.Handle(pattern, h)
}

// New builds the server's handler.
func New(cfg Config) http.Handler {
	h, _ := NewWithRoutes(cfg)
	return h
}

// NewWithRoutes is New, and also returns every route pattern the handler
// registers.
func NewWithRoutes(cfg Config) (http.Handler, []string) {
	rt := &router{mux: http.NewServeMux()}
	rt.HandleFunc("GET /healthz", plainOK)
	rt.HandleFunc("GET /readyz", plainOK)
	a := newAuthn(cfg)
	var src source = func(*http.Request) (*snapshot.Snapshot, error) { return cfg.Snapshot, nil }
	usageSrc, guestSrc := src, src
	// In demo mode and with a recorded bundle the snapshot carries the guest data it was recorded with.
	getGuest := func(_ *http.Request, snap *snapshot.Snapshot, ns, name string) (*guest.VM, error) {
		if vm := snap.Guest.Of(ns, name); vm != nil {
			return vm, nil
		}
		return &guest.VM{}, nil
	}
	getGraph := func(_ *http.Request, snap *snapshot.Snapshot, ns, name string) (*objectgraph.Result, error) {
		return snap.ObjectGraphs.Of(ns, name), nil
	}
	failed := func(w http.ResponseWriter, _ *http.Request, _ error) {
		writeError(w, http.StatusInternalServerError, "could not read the inventory")
	}
	if a == nil {
		rt.HandleFunc("GET /api/v1/session", func(w http.ResponseWriter, _ *http.Request) {
			writeJSON(w, map[string]any{
				"cluster": clusterShown(cfg.Cluster.Name, cfg.Snapshot),
				"demo":    true,
			})
		})
		rt.HandleFunc("GET /api/v1/status", demoStatus(cfg.Snapshot, cfg.Update))
	} else {
		a.register(rt)
		if a.isMulti() {
			rt.HandleFunc("GET /api/v1/session", a.sessionMulti)
		} else {
			rt.Handle("GET /api/v1/session", a.guard(a.sessionInfo))
		}
		if a.cached() {
			src, failed = a.snapshotFor, a.snapshotFailed
			usageSrc, guestSrc = a.snapshotWithUsage, a.snapshotWithGuest
			getGuest = func(r *http.Request, _ *snapshot.Snapshot, ns, name string) (*guest.VM, error) {
				vm, supported, err := a.cacheOf(r).VMGuest(r.Context(), sessionOf(r), ns, name)
				if !supported {
					return &guest.VM{}, nil
				}
				return vm, err
			}
			getGraph = func(r *http.Request, snap *snapshot.Snapshot, ns, name string) (*objectgraph.Result, error) {
				res, supported, err := a.cacheOf(r).VMObjectGraph(r.Context(), sessionOf(r), ns, name)
				switch {
				case !supported:
					return nil, nil
				case err != nil && !errors.Is(err, snapcache.ErrSessionEnded):
					return &objectgraph.Result{State: objectgraph.Failed, Reason: err.Error()}, nil
				}
				return res, err
			}
			rt.Handle("GET /api/v1/status", a.guard(a.status))
			rt.Handle("POST /api/v1/refresh", a.guard(a.refresh))
		}
	}
	rt.Handle("GET /api/v1/tables", a.guardAll(listTables))
	who := callerOf(cfg.Cluster.Name)
	rt.Handle("GET /api/v1/tables/{id}", a.guardAll(a.inventoryReady(tableRows(reportAware(src, usageSrc, guestSrc), failed, who, a.allReader()))))
	rt.Handle("GET /api/v1/views/check", a.guardAll(viewCheck))
	rt.Handle("GET /api/v1/reports", a.guard(listReports))
	rt.Handle("GET /api/v1/reports/{id}", a.guard(a.inventoryReady(reportOf(src, usageSrc, failed))))
	rt.Handle("GET /api/v1/dashboard", a.guard(a.inventoryReady(dashboardOf(src, failed))))
	searches := cfg.SearchesPerMinute
	if searches == 0 {
		searches = DefaultSearchesPerMinute
	}
	now := time.Now
	if cfg.Auth != nil && cfg.Auth.Now != nil {
		now = cfg.Auth.Now
	}
	rt.Handle("GET /api/v1/search", a.guard(a.inventoryReady(search(src, failed, newLimiter(searches, now)))))
	exportMax := cfg.ExportMaxBytes
	if exportMax == 0 {
		exportMax = DefaultExportMaxBytes
	}
	exportSlots := cfg.ExportConcurrency
	if exportSlots == 0 {
		exportSlots = DefaultExportConcurrency
	}
	// One set of places for the workbook and the report export: each holds a whole file in memory.
	places := make(chan struct{}, exportSlots)
	rt.Handle("GET /api/v1/export.xlsx", a.guardAll(a.inventoryReady(exportWorkbook(guestSrc, failed, who, cfg.Version, a.allReader(), exportMax, places))))
	rt.Handle("GET /api/v1/export", a.guard(a.inventoryReady(exportReport(guestSrc, failed, who, cfg.Version, exportMax, places))))
	rt.Handle("GET /api/v1/vms/{ns}/{name}", a.guard(a.inventoryReady(vmDetail(src, failed))))
	history := func(r *http.Request, snap *snapshot.Snapshot, ns, name string, rng metrics.Range, created time.Time) (*metrics.VMHistory, bool, bool) {
		if !a.cached() {
			if cfg.History == nil {
				return nil, false, false
			}
			return cfg.History(snap, ns, name, rng, created, time.Now()), false, true
		}
		return a.cacheOf(r).VMHistory(sessionOf(r), snap, ns, name, rng, created)
	}
	rt.Handle("GET /api/v1/vms/{ns}/{name}/guest", a.guard(a.inventoryReady(vmGuest(src, failed, getGuest))))
	rt.Handle("GET /api/v1/vms/{ns}/{name}/metrics", a.guard(a.inventoryReady(vmMetrics(src, failed, history))))
	rt.Handle("GET /api/v1/vms/{ns}/{name}/activity", a.guard(a.inventoryReady(vmActivity(src, failed, auditOf(cfg.Audit)))))
	rt.Handle("GET /api/v1/vms/{ns}/{name}/findings", a.guard(a.inventoryReady(vmFindings(src, failed))))
	bundles := newDiagLimits(cfg.DiagnosticsTimeout)
	var logs logsFor
	if a.cached() {
		logs = sessionLogs
	}
	rt.Handle("GET /api/v1/vms/{ns}/{name}/diagnostics", a.guard(a.inventoryReady(diagnosticsBundle(diagnostics.VM, src, failed, who, cfg.Version, logs, bundles))))
	rt.Handle("GET /api/v1/nodes/{name}/findings", a.guard(a.inventoryReady(nodeFindings(src, failed))))
	rt.Handle("GET /api/v1/storageclasses/{name}/findings", a.guard(a.inventoryReady(storageClassFindings(src, failed))))
	rt.Handle("GET /api/v1/nodes/{name}/diagnostics", a.guard(a.inventoryReady(diagnosticsBundle(diagnostics.Node, src, failed, who, cfg.Version, logs, bundles))))
	rt.Handle("GET /api/v1/topology/{view}", a.guard(a.inventoryReady(topologyView(src, failed, getGraph))))
	rt.Handle("GET /api/v1/health", a.guard(a.inventoryReady(healthFindings(src, failed))))
	a.registerAcross(rt)
	check := newCheckState()
	if cfg.MigrationCheckMemory > 0 {
		check.cap = cfg.MigrationCheckMemory
	}
	if cfg.WorkbookReader != nil {
		check.parser = cfg.WorkbookReader
	}
	if cfg.UploadReadTimeout > 0 {
		check.bodyTimeout = cfg.UploadReadTimeout
	}
	rt.Handle("GET "+checkPath, a.guard(a.inventoryReady(migrationCheck(check, src, failed))))
	rt.Handle("POST "+checkPath, a.guard(a.inventoryReady(migrationCheck(check, src, failed))))
	rt.Handle("POST "+checkClearPath, a.guard(migrationCheckClear(check)))
	rt.Handle("GET "+diffPath, a.guard(workbookDiff(check)))
	rt.Handle("POST "+diffPath, a.guard(workbookDiff(check)))
	posts := append(a.postRoutes(), checkPath, checkClearPath, diffPath, mcpPath)
	if cfg.Checkups != nil && a != nil && a.cache != nil {
		api := newCheckupAPI(cfg.Checkups, now, src, failed)
		rt.Handle("POST "+checkupPreflightPath, a.guard(api.entry(api.preflight)))
		rt.Handle("POST "+checkupRunPath, a.guard(api.entry(api.run)))
		rt.Handle("POST "+checkupDeletePath, a.guard(api.entry(api.delete)))
		posts = append(posts, checkupPosts...)
	}
	rt.Handle(mcpPath, a.mcpEndpoint(newMCP(a, methods(rt.mux), cfg.Version)))
	rt.HandleFunc("/api/", http.NotFound)
	help := cfg.Help
	if help == nil {
		help = http.NotFoundHandler()
	}
	rt.Handle("GET /api/v1/help", help)
	if cfg.Manual != nil {
		rt.Handle("/docs", cfg.Manual)
		rt.Handle("/docs/", cfg.Manual)
	}
	rt.Handle("/", spa(cfg.Static))
	return observed(cfg.Logger, secure(a.loopbackHostOnly(cfg.LoopbackHostOnly && a == nil, longWrites(gzipped(methods(rt.mux, posts...)))))), rt.patterns
}

func plainOK(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = io.WriteString(w, "ok\n")
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(v)
}

// methods rejects everything but GET and HEAD: VirtLens is read-only. The
// exception is POST on the named sign-in and sign-out routes.
func methods(next http.Handler, postPaths ...string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet || r.Method == http.MethodHead {
			next.ServeHTTP(w, r)
			return
		}
		if r.Method == http.MethodPost && slices.Contains(postPaths, r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		allow := "GET, HEAD"
		if slices.Contains(postPaths, r.URL.Path) {
			allow += ", POST"
		}
		w.Header().Set("Allow", allow)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	})
}

// DownloadWriteTimeout is how long a download, an upload's answer or an MCP call may take to be built and sent.
// The server's own write time is short; see longWrites.
const DownloadWriteTimeout = 10 * time.Minute

// longWrites gives the routes that can be slow to build or to take DownloadWriteTimeout from the server's
// write time: the workbook and report exports, a table as CSV, the two upload pages, and the MCP endpoint. Every
// other route keeps the server's, so a client that stops reading cannot hold a connection long. A writer that
// cannot take a deadline (a test recorder) is left alone. The diagnostics bundle sets its own.
func longWrites(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch p := r.URL.Path; {
		case p == "/api/v1/export.xlsx", p == "/api/v1/export", p == mcpPath, p == checkPath, p == diffPath,
			strings.HasPrefix(p, "/api/v1/tables/") && strings.HasSuffix(p, ".csv"):
			_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(DownloadWriteTimeout))
		}
		next.ServeHTTP(w, r)
	})
}

func secure(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", contentSecurityPolicy)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		if overHTTPS(r) {
			h.Set("Strict-Transport-Security", "max-age=31536000")
		}
		next.ServeHTTP(w, r)
	})
}

// spa serves files from the built app and falls back to index.html for
// client-side routes.
func spa(static fs.FS) http.Handler {
	files := http.FileServerFS(static)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if name == "" {
			name = "index.html"
		}
		// A missing file with an extension is a broken asset link, not a page route.
		if _, err := fs.Stat(static, name); err != nil && path.Ext(name) == "" {
			r = r.Clone(r.Context())
			r.URL.Path = "/"
		}
		files.ServeHTTP(w, r)
	})
}

var gzipPool = sync.Pool{New: func() any { return gzip.NewWriter(io.Discard) }}

// gzipWriter decides whether to compress when the status is known: a 206 body
// is a byte range of the uncompressed file and a 304 has no body, so neither
// may carry Content-Encoding.
type gzipWriter struct {
	http.ResponseWriter
	zw          *gzip.Writer
	wroteHeader bool
}

// Unwrap lets http.ResponseController reach the connection through the compressor.
func (g *gzipWriter) Unwrap() http.ResponseWriter { return g.ResponseWriter }

func (g *gzipWriter) WriteHeader(code int) {
	if g.wroteHeader {
		return
	}
	g.wroteHeader = true
	// A workbook is a zip file and a diagnostics bundle a gzip file already; compressing them again only costs time.
	if code != http.StatusPartialContent && code != http.StatusNotModified && g.Header().Get("Content-Type") != xlsxContentType && g.Header().Get("Content-Type") != gzipContentType {
		h := g.Header()
		h.Set("Content-Encoding", "gzip")
		h.Del("Content-Length")
		g.zw = gzipPool.Get().(*gzip.Writer)
		g.zw.Reset(g.ResponseWriter)
	}
	g.ResponseWriter.WriteHeader(code)
}

func (g *gzipWriter) Write(b []byte) (int, error) {
	g.WriteHeader(http.StatusOK)
	if g.zw == nil {
		return g.ResponseWriter.Write(b)
	}
	return g.zw.Write(b)
}

func (g *gzipWriter) close() {
	if g.zw != nil {
		_ = g.zw.Close()
		gzipPool.Put(g.zw)
	}
}

func gzipped(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Add("Vary", "Accept-Encoding")
		gw := &gzipWriter{ResponseWriter: w}
		defer func() {
			gw.WriteHeader(http.StatusOK)
			gw.close()
		}()
		next.ServeHTTP(gw, r)
	})
}
