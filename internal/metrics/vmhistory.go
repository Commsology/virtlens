package metrics

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Point is one value of a series, at a time in Unix seconds.
type Point struct {
	T int64
	V float64
}

// Availability is D15 for one VM: the share of 5-minute samples with a running
// instance. When it is not Known there is no Share: never a 100 % or a 0 %
// that only means "no data".
type Availability struct {
	Known bool
	// Share is between 0 and 1.
	Share float64
	// Window is what the share covers: 30 days, or the time since the VM was
	// created when that is shorter (SinceCreated).
	Window       time.Duration
	SinceCreated bool
	// Reason says, in a sentence, why it is not known.
	Reason string
	// ShortHistory says the reason is that Prometheus keeps less history than the window, so a caller that can
	// read the monitoring configuration adds what it shows.
	ShortHistory bool
}

// VMHistory is what one VM's page reads from Prometheus with a range query for
// each chart and the availability.
type VMHistory struct {
	Range      Range
	Start, End time.Time
	Step       time.Duration
	State      State
	// Reason says why the state is not Connected.
	Reason string
	// Series holds a series by its RangeQuery ID; one with no points is absent.
	Series map[string][]Point
	// Failed names the queries that got no answer when others did.
	Failed       map[string]string
	Availability Availability
}

// endpoint says where a query for one namespace goes: the web port for a user
// who may read cluster-wide metrics, otherwise the namespace port with the
// namespace named, and only for a namespace the user may read. why is a sentence
// when no address can be used.
func (f *Fetcher) endpoint(ctx context.Context, req Request, ns string) (base, nsParam, why string) {
	if req.Token == "" {
		return "", "", "You are signed in with a certificate, and Prometheus accepts only a bearer token, so no metrics can be read for you. Sign in with a token."
	}
	if req.ClusterMetrics {
		base = f.o.WebURL
		if base == "" {
			if req.Discover == nil {
				return "", "", "VirtLens has no address for Prometheus. Give one with --prometheus-url."
			}
			var err error
			if base, err = req.Discover(ctx); err != nil {
				return "", "", "VirtLens could not find the monitoring route (" + err.Error() + "). Give the address of Prometheus with --prometheus-url."
			}
		}
		if w := checkURL(base); w != "" {
			return "", "", w
		}
		return base, "", ""
	}
	base = f.o.TenancyURL
	if base == "" {
		base = TenancyFor(f.o.WebURL)
	}
	if base == "" {
		return "", "", "You may read metrics only for your own namespaces, which Prometheus answers on its namespace port (9092), and VirtLens has no address for that port from here. Give it with --prometheus-tenancy-url."
	}
	if w := checkURL(base); w != "" {
		return "", "", w
	}
	for _, n := range req.Namespaces {
		if n == ns {
			return base, ns, ""
		}
	}
	return "", "", "You may not read metrics for this namespace."
}

// VMHistory reads the range queries and the availability of one VM, with the
// user's own token, in the namespace the VM is in. created is when the VM object
// was created: availability is over the 30 days, or over the VM's life when that
// is shorter. It never returns nil; a read that could not be made is Unreachable
// with the reason.
func (f *Fetcher) VMHistory(ctx context.Context, req Request, ns, name string, r Range, created time.Time) *VMHistory {
	now := time.Now()
	h := &VMHistory{Range: r, End: now, Start: now.Add(-r.Span()), Step: r.Step(), State: Connected, Series: map[string][]Point{}}
	h.Availability.Reason = "Availability was not read."
	sel, err := NewVMSelector(ns, name)
	if err != nil {
		h.State, h.Reason = Unreachable, "This VM's name cannot be used in a query."
		return h
	}
	base, nsParam, why := f.endpoint(ctx, req, ns)
	if why != "" {
		h.State, h.Reason = Unreachable, why
		h.Availability.Reason = why
		return h
	}

	window, sinceCreated := availabilityWindow(now, created)
	var availQ, earlyQ string
	if window > 0 {
		availQ, _ = sel.AvailabilityQuery(window)
		earlyQ, _ = sel.EarliestQuery(window)
	}

	type result struct {
		id   string
		raw  json.RawMessage
		err  error
		inst bool
	}
	type job struct {
		id   string
		do   func() (json.RawMessage, error)
		inst bool
	}
	var jobs []job
	for _, q := range sel.RangeTemplates() {
		jobs = append(jobs, job{id: q.ID, do: func() (json.RawMessage, error) {
			return f.queryRange(ctx, base, nsParam, q.PromQL, req.Token, h.Start, h.End, h.Step)
		}})
	}
	if window > 0 {
		jobs = append(jobs,
			job{id: "availability", inst: true, do: func() (json.RawMessage, error) { return f.query(ctx, base, nsParam, availQ, req.Token, f.o.Timeout) }},
			job{id: "earliest", inst: true, do: func() (json.RawMessage, error) { return f.query(ctx, base, nsParam, earlyQ, req.Token, f.o.Timeout) }})
	}
	results := make([]result, len(jobs))
	sem := make(chan struct{}, f.o.Concurrency)
	var wg sync.WaitGroup
	for i, j := range jobs {
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			raw, err := j.do()
			results[i] = result{j.id, raw, err, j.inst}
		}()
	}
	wg.Wait()

	answered := 0
	var firstErr error
	byID := map[string]result{}
	for _, res := range results {
		byID[res.id] = res
		if res.err != nil {
			if h.Failed == nil {
				h.Failed = map[string]string{}
			}
			h.Failed[res.id] = shortReason(res.err)
			if firstErr == nil || isRefusal(res.err) && !isRefusal(firstErr) {
				firstErr = res.err
			}
			continue
		}
		answered++
		if res.inst {
			continue
		}
		if pts, err := parseMatrix(res.raw); err != nil {
			h.Failed = withFailure(h.Failed, res.id, "the answer was not understood")
		} else if len(pts) > 0 {
			h.Series[res.id] = pts
		}
	}
	if answered == 0 {
		h.State, h.Reason, h.Series, h.Failed = Unreachable, unreachableReason(firstErr), map[string][]Point{}, nil
		h.Availability.Reason = h.Reason
		return h
	}
	if len(h.Failed) > 0 {
		h.Reason = "Prometheus did not answer some queries."
	}
	h.Availability = decideAvailability(window, sinceCreated, now, created, byAnswer(byID["availability"].raw, byID["availability"].err), byAnswer(byID["earliest"].raw, byID["earliest"].err))
	return h
}

func withFailure(m map[string]string, id, why string) map[string]string {
	if m == nil {
		m = map[string]string{}
	}
	m[id] = why
	return m
}

// availabilityWindow is the window availability covers: 30 days, or since the
// VM was created when that is shorter, rounded up to whole 5-minute steps. It is
// 0 when the VM is too new to have one sample.
func availabilityWindow(now, created time.Time) (time.Duration, bool) {
	w := AvailabilityWindow
	since := false
	if !created.IsZero() && now.Sub(created) < w {
		w, since = now.Sub(created), true
	}
	if w < availabilityStep {
		return 0, since
	}
	return ((w + availabilityStep - 1) / availabilityStep) * availabilityStep, since
}

// scalar is the single value of an instant answer, or ok false when it has none.
type scalar struct {
	v      float64
	ok     bool
	failed bool // the query itself failed, as against answering with no series
}

func byAnswer(raw json.RawMessage, err error) scalar {
	if err != nil {
		return scalar{failed: true}
	}
	if raw == nil {
		return scalar{}
	}
	ser, perr := parseAnswer(raw)
	if perr != nil || len(ser) == 0 {
		return scalar{}
	}
	return scalar{v: ser[0].value, ok: true}
}

func decideAvailability(window time.Duration, since bool, now, created time.Time, avail, earliest scalar) Availability {
	if window == 0 {
		return Availability{Reason: "The VM was created less than five minutes ago."}
	}
	if !earliest.ok || !avail.ok {
		if avail.failed || earliest.failed {
			return Availability{Reason: "A query that availability needs failed, so availability is not known."}
		}
		return Availability{Reason: "Prometheus holds no history for this namespace, so availability is not known."}
	}
	windowStart := now.Add(-window)
	e := time.Unix(int64(earliest.v), 0)
	// Two steps of slack: a subquery's first step and the staleness lookback.
	if e.After(windowStart.Add(2 * availabilityStep)) {
		what := "30 days"
		if since {
			what = "the VM's life"
		}
		return Availability{Reason: fmt.Sprintf("Prometheus keeps less history than %s: its earliest data for this namespace is from %s (%s days ago), and availability needs it from %s.",
			what, e.UTC().Format("2006-01-02 15:04 UTC"), FormatDays(now.Sub(e)), windowStart.UTC().Format("2006-01-02 15:04 UTC")), ShortHistory: true}
	}
	return Availability{Known: true, Share: math.Min(1, math.Max(0, avail.v)), Window: window, SinceCreated: since}
}

// parseMatrix reads a range answer's first series. A point that is not a finite
// number is left out.
func parseMatrix(raw json.RawMessage) ([]Point, error) {
	var a struct {
		Status string `json:"status"`
		Error  string `json:"error"`
		Data   struct {
			Result []struct {
				Values [][2]any `json:"values"`
			} `json:"result"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &a); err != nil {
		return nil, fmt.Errorf("not a Prometheus answer: %w", err)
	}
	if a.Status != "success" {
		return nil, fmt.Errorf("prometheus said %q: %s", a.Status, a.Error)
	}
	if len(a.Data.Result) == 0 {
		return nil, nil
	}
	var out []Point
	for _, p := range a.Data.Result[0].Values {
		ts, ok := p[0].(float64)
		str, ok2 := p[1].(string)
		if !ok || !ok2 {
			continue
		}
		v, err := strconv.ParseFloat(str, 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			continue
		}
		out = append(out, Point{T: int64(ts), V: v})
	}
	return out, nil
}

func (f *Fetcher) queryRange(ctx context.Context, base, namespace, promql, token string, start, end time.Time, step time.Duration) (json.RawMessage, error) {
	v := url.Values{
		"query": {promql}, "start": {strconv.FormatInt(start.Unix(), 10)}, "end": {strconv.FormatInt(end.Unix(), 10)},
		"step": {strconv.Itoa(int(step / time.Second))},
	}
	if namespace != "" {
		v.Set("namespace", namespace)
	}
	return f.get(ctx, base, "/api/v1/query_range", v, token, f.o.Timeout)
}

// get sends one query to the Prometheus API and returns the body of a
// successful answer.
func (f *Fetcher) get(ctx context.Context, base, path string, v url.Values, token string, timeout time.Duration) (json.RawMessage, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	u := strings.TrimRight(base, "/") + path + "?" + v.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	res, err := f.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = res.Body.Close() }()
	switch {
	case res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden:
		_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 1<<16))
		return nil, refusedError{res.StatusCode}
	case res.StatusCode != http.StatusOK:
		_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 1<<16))
		return nil, fmt.Errorf("the server answered HTTP %d", res.StatusCode)
	}
	return io.ReadAll(io.LimitReader(res.Body, maxAnswerBytes))
}
