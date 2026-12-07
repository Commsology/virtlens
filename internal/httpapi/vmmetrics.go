package httpapi

import (
	"math"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/neil1taylor/virtlens/internal/metrics"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

// historySource gives a request the history of one VM. loading says a read is
// running; supported is false when this server reads no Prometheus history
// (demo mode and recorded bundles).
type historySource func(r *http.Request, snap *snapshot.Snapshot, ns, name string, rng metrics.Range, created time.Time) (h *metrics.VMHistory, loading, supported bool)

type dialJSON struct {
	Value  *float64 `json:"value"`
	Max    *float64 `json:"max"`
	Unit   string   `json:"unit"`
	Reason string   `json:"reason,omitempty"`
	// Note says what a figure leaves out.
	Note string `json:"note,omitempty"`
}

type seriesJSON struct {
	// State is ready, loading or unavailable.
	State       string                  `json:"state"`
	Reason      string                  `json:"reason,omitempty"`
	StepSeconds int                     `json:"stepSeconds"`
	Data        map[string][][2]float64 `json:"data"`
}

type availabilityJSON struct {
	// State is known, not_known or loading.
	State         string   `json:"state"`
	Percent       *float64 `json:"percent"`
	WindowSeconds int      `json:"windowSeconds,omitempty"`
	SinceCreated  bool     `json:"sinceCreated,omitempty"`
	Reason        string   `json:"reason,omitempty"`
}

type vmMetricsJSON struct {
	Range   string `json:"range"`
	Running bool   `json:"running"`
	// Loading says the snapshot's metrics sample has not arrived yet, so the dials say so.
	Loading      bool                `json:"loading"`
	Dials        map[string]dialJSON `json:"dials"`
	Series       seriesJSON          `json:"series"`
	Availability availabilityJSON    `json:"availability"`
}

func dialOf(d tables.Dial) dialJSON {
	return dialJSON{Value: d.Value, Max: d.Max, Unit: d.Unit, Reason: d.Reason, Note: d.Note}
}

// vmMetrics serves the dials and short series of one VM. The dials are the
// figures of the snapshot's sample, the same as the tables'; the series and the
// availability are a background read of Prometheus with the user's own token,
// so the first answer may say loading. A VM the caller cannot read is a plain 404.
func vmMetrics(src source, failed func(http.ResponseWriter, *http.Request, error), hist historySource) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// A semicolon makes Go drop the whole pair, which would read as no range at all.
		if strings.Contains(r.URL.RawQuery, ";") {
			writeError(w, http.StatusBadRequest, "range must be 1h, 24h or 7d.")
			return
		}
		raw := r.URL.Query().Get("range")
		if _, set := r.URL.Query()["range"]; !set {
			raw = "1h"
		}
		rng, ok := metrics.ParseRange(raw)
		if !ok {
			writeError(w, http.StatusBadRequest, "range must be 1h, 24h or 7d.")
			return
		}
		snap, err := src(r)
		if err != nil {
			failed(w, r, err)
			return
		}
		ns, name := r.PathValue("ns"), r.PathValue("name")
		dials, ok := tables.VMDialsOf(snap, ns, name)
		if !ok {
			writeError(w, http.StatusNotFound, "No such VM.")
			return
		}
		out := vmMetricsJSON{Range: string(rng), Running: dials.Running, Loading: snap.Metrics != nil && snap.Metrics.Loading, Dials: map[string]dialJSON{
			"cpu": dialOf(dials.CPU), "cpuReady": dialOf(dials.CPUReady), "memory": dialOf(dials.Memory), "storage": dialOf(dials.Storage),
			"netRx": dialOf(dials.NetRx), "netTx": dialOf(dials.NetTx), "iopsRead": dialOf(dials.IOPSRead), "iopsWrite": dialOf(dials.IOPSWrite),
			"latencyRead": dialOf(dials.LatencyRead), "latencyWrite": dialOf(dials.LatencyWrite),
		}}
		out.Series = seriesJSON{State: "unavailable", StepSeconds: int(rng.Step() / time.Second), Data: map[string][][2]float64{}}
		out.Availability = availabilityJSON{State: "not_known"}
		var created time.Time
		if d, ok := tables.VMDetailOf(snap, ns, name); ok {
			created, _ = time.Parse(time.RFC3339, str(d.Cells["created"]))
		}
		h, loading, supported := hist(r, snap, ns, name, rng, created)
		switch {
		case !supported:
			const why = "This server shows recorded data, which holds no history."
			out.Series.Reason, out.Availability.Reason = why, why
		case h != nil:
			// An old read is served while a new one runs, so charts do not vanish.
			fillHistory(&out, h, snap)
		case loading:
			out.Series.State, out.Availability.State = "loading", "loading"
		}
		writeJSON(w, out)
	}
}

func str(c any) string {
	s, _ := c.(string)
	return s
}

func fillHistory(out *vmMetricsJSON, h *metrics.VMHistory, snap *snapshot.Snapshot) {
	if h.State == metrics.Connected {
		out.Series.State = "ready"
		out.Series.Reason = h.Reason
		ids := make([]string, 0, len(h.Series))
		for id := range h.Series {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		for _, id := range ids {
			pts := make([][2]float64, len(h.Series[id]))
			for i, p := range h.Series[id] {
				pts[i] = [2]float64{float64(p.T), p.V}
			}
			out.Series.Data[id] = pts
		}
	} else {
		out.Series.Reason = h.Reason
	}
	a := h.Availability
	if !a.Known {
		out.Availability.Reason = a.Reason
		if a.ShortHistory {
			out.Availability.Reason += " " + snap.HistoryAdvice()
		}
		return
	}
	pct := math.Round(a.Share*10000) / 100
	out.Availability = availabilityJSON{State: "known", Percent: &pct, WindowSeconds: int(a.Window / time.Second), SinceCreated: a.SinceCreated}
}
