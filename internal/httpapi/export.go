package httpapi

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/neil1taylor/virtlens/internal/export"
	"github.com/neil1taylor/virtlens/internal/session"
)

const xlsxContentType = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"

// caller names who is asking and the cluster name they signed in to, which is
// the name of last resort when the snapshot does not name the cluster. Without
// sign-in (demo and fixture mode) there is no user.
type caller func(r *http.Request) (user, cluster string)

func callerOf(demoCluster string) caller {
	return func(r *http.Request) (string, string) {
		if sess, ok := r.Context().Value(ctxKey{}).(*session.Session); ok && sess != nil {
			return sess.User.Name, sess.Cluster
		}
		return "no sign-in (demo or fixture)", demoCluster
	}
}

// exportWorkbook serves the whole inventory the caller may read as one XLSX
// workbook. It is built in memory first, so a failure is a plain error answer
// and never half a file. Two layouts exist: native (the default) and rvtools. It takes a
// place from the same slots as the report export, so only a few big files are built at
// once, and refuses a workbook larger than max (the workbook is still built whole in
// memory first, so the cap protects the reader and the network, not the build).
func exportWorkbook(src source, failed func(http.ResponseWriter, *http.Request, error), who caller, version string, all allReader, max int64, slots chan struct{}) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		layout := r.URL.Query().Get("layout")
		if layout != "" && layout != "native" && layout != "rvtools" {
			writeError(w, http.StatusBadRequest, "unknown layout "+strconv.Quote(layout)+"; use native or rvtools")
			return
		}
		select {
		case slots <- struct{}{}:
			defer func() { <-slots }()
		default:
			w.Header().Set("Retry-After", "5")
			writeError(w, http.StatusTooManyRequests, "Other exports are being built. Try again in a few seconds.")
			return
		}
		if allClustersAsked(r) {
			workbookAcross(w, r, layout, version, all)
			return
		}
		snap, err := src(r)
		if err != nil {
			failed(w, r, err)
			return
		}
		user, fallback := who(r)
		at := time.Now().UTC()
		buf := &capped{max: max}
		info := export.Info{User: user, Version: version, At: at, ClusterFallback: fallback}
		build, fileName := export.Workbook, export.FileName
		if layout == "rvtools" {
			build, fileName = export.RVToolsWorkbook, export.RVToolsFileName
		}
		if err := build(buf, snap, info); err != nil {
			if errors.Is(err, errTooLarge) {
				writeError(w, http.StatusRequestEntityTooLarge, "This workbook is larger than "+sizeText(max)+". Use the standalone VirtLens page or the scheduled export for a cluster this size.")
				return
			}
			writeError(w, http.StatusInternalServerError, "could not build the workbook")
			return
		}
		name := fileName(export.ClusterOf(snap, fallback).Name, at)
		h := w.Header()
		h.Set("Content-Type", xlsxContentType)
		h.Set("Content-Disposition", `attachment; filename="`+name+`"`)
		h.Set("Cache-Control", "no-store")
		h.Set("Content-Length", strconv.Itoa(buf.buf.Len()))
		_, _ = w.Write(buf.buf.Bytes())
	}
}
