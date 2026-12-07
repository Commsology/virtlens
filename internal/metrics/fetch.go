package metrics

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"
)

// Options configure a Fetcher.
type Options struct {
	// WebURL is the Thanos querier's web address (port 9091), which answers
	// queries about the whole cluster. Empty means it is discovered per request.
	WebURL string
	// TenancyURL is the namespace address (port 9092). Empty means it is derived
	// from WebURL when that ends in :9091, and otherwise not available.
	TenancyURL string
	// AlertmanagerURL is Alertmanager's web address (port 9094). Empty means it is
	// discovered per request.
	AlertmanagerURL string
	// Timeout bounds each query [20s].
	Timeout time.Duration
	// UsageTimeout bounds each usage query, which looks back over days [60s].
	UsageTimeout time.Duration
	// Concurrency is how many queries run at once [6].
	Concurrency int
	// RootCAs is what the servers' certificates are checked against, in addition
	// to the system's roots. Nil uses the system's alone.
	RootCAs *x509.CertPool
	// HTTPClient replaces the client built from the fields above. Tests use it.
	HTTPClient *http.Client
	// MaxNamespaces caps the namespaces one read asks about [50]; the rest are
	// left out and said to be.
	MaxNamespaces int
	// KeepRaw keeps the answers on the sample, for a fixture capture.
	KeepRaw bool
}

// Fetcher asks Prometheus. It holds no credentials: each Fetch is given the
// user's own token.
type Fetcher struct {
	o      Options
	client *http.Client
}

// NewFetcher returns a Fetcher with defaults filled in.
func NewFetcher(o Options) *Fetcher {
	if o.Timeout <= 0 {
		o.Timeout = 20 * time.Second
	}
	if o.UsageTimeout <= 0 {
		o.UsageTimeout = 60 * time.Second
	}
	if o.MaxNamespaces <= 0 {
		o.MaxNamespaces = 50
	}
	if o.Concurrency <= 0 {
		o.Concurrency = 6
	}
	f := &Fetcher{o: o, client: o.HTTPClient}
	if f.client == nil {
		pool := o.RootCAs
		if pool == nil {
			pool, _ = x509.SystemCertPool()
		}
		f.client = &http.Client{
			Transport: &http.Transport{
				Proxy:               http.ProxyFromEnvironment,
				TLSClientConfig:     &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: pool},
				TLSHandshakeTimeout: 10 * time.Second,
				MaxIdleConnsPerHost: o.Concurrency,
			},
			// A redirect could carry the token to another host.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		}
	}
	return f
}

// Request is one reading, for one user.
type Request struct {
	// Token is the user's own bearer token. Nothing else is ever sent.
	Token string
	// ClusterMetrics says the user may read cluster-wide metrics (the cluster
	// told them so when asked with their own token). Without it, only Namespaces
	// are asked about, on the tenancy port.
	ClusterMetrics bool
	// Namespaces are the namespaces the user may read, for a user without
	// ClusterMetrics.
	Namespaces []string
	// Discover finds the web address when none is configured.
	Discover func(ctx context.Context) (string, error)
	// AlertsAllowed says the user may read Alertmanager (the cluster told them
	// so when asked with their own token). Without it, Alertmanager is not asked
	// and the sample says the alerts were not read.
	AlertsAllowed bool
	// DiscoverAlerts finds Alertmanager's address when none is configured.
	DiscoverAlerts func(ctx context.Context) (string, error)
}

// TenancyFor derives the namespace address from a web address: the same host on
// port 9092. It is "" when the web address does not use port 9091, since then
// nothing says where the namespace port is.
func TenancyFor(web string) string {
	u, err := url.Parse(web)
	if err != nil || u.Hostname() == "" || u.Port() != "9091" {
		return ""
	}
	return u.Scheme + "://" + net.JoinHostPort(u.Hostname(), "9092")
}

// RouteURL is the address of a route given its host.
func RouteURL(host string) string { return "https://" + host }

type refusedError struct{ status int }

func (e refusedError) Error() string {
	return fmt.Sprintf("Prometheus refused the user's token (HTTP %d)", e.status)
}

const maxAnswerBytes = 64 << 20

// Fetch reads one sample. It never returns nil and never panics on a bad
// answer: a reading that could not be made is an Unreachable sample with the
// reason.
func (f *Fetcher) Fetch(ctx context.Context, req Request) *Sample {
	return f.fetch(ctx, req, f.o.Timeout, Templates)
}

// fetch asks the queries templates gives for each target, each with its own deadline.
func (f *Fetcher) fetch(ctx context.Context, req Request, timeout time.Duration, templates func(Selector) []Query) *Sample {
	now := time.Now()
	finish := func(s *Sample) *Sample {
		s.TakenAt = now
		s.ClusterWide = req.ClusterMetrics
		return s
	}
	if req.Token == "" {
		return finish(NewUnreachable("You are signed in with a certificate, and Prometheus accepts only a bearer token, so no metrics can be read for you. Sign in with a token."))
	}
	type target struct {
		base      string
		namespace string
		queries   []Query
	}
	var targets []target
	leftOut := 0
	if req.ClusterMetrics {
		base := f.o.WebURL
		if base == "" {
			if req.Discover == nil {
				return finish(NewUnreachable("VirtLens has no address for Prometheus. Give one with --prometheus-url."))
			}
			var err error
			if base, err = req.Discover(ctx); err != nil {
				return finish(NewUnreachable("VirtLens could not find the monitoring route (" + err.Error() + "). Give the address of Prometheus with --prometheus-url."))
			}
		}
		if why := checkURL(base); why != "" {
			return finish(NewUnreachable(why))
		}
		targets = append(targets, target{base: base, queries: templates(Selector{})})
	} else {
		base := f.o.TenancyURL
		if base == "" {
			base = TenancyFor(f.o.WebURL)
		}
		if base == "" {
			return finish(NewUnreachable("You may read metrics only for your own namespaces, which Prometheus answers on its namespace port (9092), and VirtLens has no address for that port from here. Give it with --prometheus-tenancy-url."))
		}
		if why := checkURL(base); why != "" {
			return finish(NewUnreachable(why))
		}
		seen := map[string]bool{}
		for _, ns := range req.Namespaces {
			sel, err := NewSelector(ns)
			if err != nil || ns == "" || seen[ns] {
				continue
			}
			seen[ns] = true
			targets = append(targets, target{base: base, namespace: ns, queries: templates(sel)})
		}
		sort.Slice(targets, func(i, j int) bool { return targets[i].namespace < targets[j].namespace })
		if len(targets) == 0 {
			return finish(NewNoData("You can read no namespace, so there are no metrics to ask for."))
		}
		if len(targets) > f.o.MaxNamespaces {
			leftOut = len(targets) - f.o.MaxNamespaces
			targets = targets[:f.o.MaxNamespaces]
		}
	}

	type job struct {
		t target
		q Query
	}
	type result struct {
		j   job
		raw json.RawMessage
		err error
	}
	var jobs []job
	for _, t := range targets {
		for _, q := range t.queries {
			jobs = append(jobs, job{t, q})
		}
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
			raw, err := f.query(ctx, j.t.base, j.t.namespace, j.q.PromQL, req.Token, timeout)
			results[i] = result{j, raw, err}
		}()
	}
	wg.Wait()

	merged := map[string][]json.RawMessage{}
	failed := map[string]string{}
	var firstErr error
	answered := 0
	for _, r := range results {
		if r.err != nil {
			label := r.j.q.ID
			if r.j.t.namespace != "" {
				label = r.j.t.namespace + "/" + r.j.q.ID
			}
			failed[label] = shortReason(r.err)
			if firstErr == nil || isRefusal(r.err) && !isRefusal(firstErr) {
				firstErr = r.err
			}
			continue
		}
		answered++
		var a answer
		if err := json.Unmarshal(r.raw, &a); err != nil {
			failed[r.j.q.ID] = "the answer was not understood"
			continue
		}
		var parts struct {
			Data struct {
				Result []json.RawMessage `json:"result"`
			} `json:"data"`
		}
		_ = json.Unmarshal(r.raw, &parts)
		merged[r.j.q.ID] = append(merged[r.j.q.ID], parts.Data.Result...)
	}
	if answered == 0 {
		return finish(NewUnreachable(unreachableReason(firstErr)))
	}
	raw := make(map[string]json.RawMessage, len(merged))
	for id, rs := range merged {
		if rs == nil {
			rs = []json.RawMessage{}
		}
		body, _ := json.Marshal(map[string]any{"status": "success", "data": map[string]any{"resultType": "vector", "result": rs}})
		raw[id] = body
	}
	alertsWhy := ""
	if req.ClusterMetrics {
		var body json.RawMessage
		if body, alertsWhy = f.readAlerts(ctx, req, timeout); body != nil {
			raw[AlertsID] = body
		}
	}
	s := FromRecorded(raw, now)
	s.alertsWhy = alertsWhy
	s.ClusterWide = req.ClusterMetrics
	s.LeftOut = leftOut
	if !f.o.KeepRaw {
		s.raw = nil
	}
	if len(failed) > 0 {
		s.Failed = failed
	}
	return s
}

func isRefusal(err error) bool {
	var r refusedError
	return errors.As(err, &r)
}

func shortReason(err error) string {
	var r refusedError
	switch {
	case errors.As(err, &r):
		return fmt.Sprintf("refused, HTTP %d", r.status)
	case errors.Is(err, context.DeadlineExceeded):
		return "timed out"
	}
	return "no answer"
}

func unreachableReason(err error) string {
	var r refusedError
	switch {
	case errors.As(err, &r):
		return fmt.Sprintf("Prometheus refused your token (HTTP %d), so it was not asked again. Your account may lack the right to read metrics here.", r.status)
	case errors.Is(err, context.DeadlineExceeded):
		return "Prometheus did not answer in time."
	case err != nil:
		return "Prometheus did not answer: " + cleanTransportError(err) + "."
	}
	return "Prometheus did not answer."
}

// cleanTransportError keeps the part of a network error a person can use and
// drops the request URL, which can carry a query.
func cleanTransportError(err error) string {
	var ue *url.Error
	if errors.As(err, &ue) {
		err = ue.Err
	}
	return strings.TrimSpace(err.Error())
}

// checkURL refuses to send a token anywhere but over https, except to the
// machine's own loopback address (a port-forward, a test). It returns a sentence
// saying why not, or "" when the address is fine.
func checkURL(base string) string { return checkURLOf("Prometheus", "--prometheus-url", base) }

// checkURLOf is checkURL for a service by another name.
func checkURLOf(what, flag, base string) string {
	u, err := url.Parse(base)
	if err != nil || u.Host == "" {
		return fmt.Sprintf("The %s address %q is not a web address. Check %s.", what, base, flag)
	}
	if u.Scheme == "https" {
		return ""
	}
	if u.Scheme == "http" {
		ip := net.ParseIP(u.Hostname())
		if u.Hostname() == "localhost" || ip != nil && ip.IsLoopback() {
			return ""
		}
	}
	return fmt.Sprintf("The %s address %q does not use https, and VirtLens will not send a token over plain http to another machine.", what, base)
}

func (f *Fetcher) query(ctx context.Context, base, namespace, promql, token string, timeout time.Duration) (json.RawMessage, error) {
	v := url.Values{"query": {promql}}
	if namespace != "" {
		v.Set("namespace", namespace)
	}
	body, err := f.get(ctx, base, "/api/v1/query", v, token, timeout)
	if err != nil {
		return nil, err
	}
	if _, err := parseAnswer(body); err != nil {
		return nil, err
	}
	return body, nil
}
