package auditlog

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// What a result can be.
const (
	// Read: the audit log was read; Entries may be empty.
	Read = "read"
	// NotKnown: it was not, and Reason says why.
	NotKnown = "not_known"
)

// Backoff is how long a failed query is not made again.
const Backoff = 5 * time.Minute

// queryPath is the audit tenant of the gateway. Reported, not tested: the path was seen in documentation only for
// the application tenant (/api/logs/v1/application/...); the audit form is the same pattern, unconfirmed on a cluster.
const queryPath = "/api/logs/v1/audit/loki/api/v1/query_range"

// Options say where the gateway is and how to reach it.
type Options struct {
	// URL is the LokiStack gateway, for example https://logging-loki-gateway-http.openshift-logging.svc:8080. Empty: none is known.
	URL     string
	RootCAs *x509.CertPool
	// Timeout bounds one query [10 s].
	Timeout time.Duration
	// Now is the clock [time.Now].
	Now func() time.Time
}

// Request is one read for one user.
type Request struct {
	// Token is the user's own bearer token; empty when they signed in with a certificate.
	Token string
	Scope Scope
}

// Result is what a read found.
type Result struct {
	State  string
	Reason string
	// Detail is the raw wording behind Reason (a status number, the error text, the time of the next try),
	// for the person who asks for details. Empty when Reason says it all.
	Detail string
	// Entries are the requests about the VM, in the order the gateway gave them (newest first).
	Entries []Entry
	// Truncated says the gateway returned as many lines as were asked for, so older ones may be missing.
	Truncated bool
}

// Reader reads the audit log. It remembers that the gateway failed, for everyone.
type Reader struct {
	o      Options
	client *http.Client

	mu         sync.Mutex
	downUntil  time.Time
	downWhy    string
	downDetail string
}

// NewReader returns a Reader. It follows no redirect: a token is sent to the one address given.
func NewReader(o Options) *Reader {
	if o.Timeout == 0 {
		o.Timeout = 10 * time.Second
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	tr := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: o.RootCAs, MinVersion: tls.VersionTLS12}, Proxy: nil}
	return &Reader{o: o, client: &http.Client{Transport: tr, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

func notKnown(why string) *Result { return &Result{State: NotKnown, Reason: why} }

type refused struct{ code int }

func (e refused) Error() string { return fmt.Sprintf("HTTP %d", e.code) }

// clientError is any other 4xx: the gateway refused this one query (a rate limit, a range it will not
// serve). It is about this read, so nothing is backed off for the others.
type clientError struct{ code int }

func (e clientError) Error() string { return fmt.Sprintf("HTTP %d", e.code) }

// noAnswer is a query that got no answer from the gateway at all.
type noAnswer struct{ cause error }

func (e noAnswer) Error() string { return "no answer: " + urlFree(e.cause) }
func (e noAnswer) Unwrap() error { return e.cause }

// plainNone is said when the gateway cannot be found or reached: nothing proves a log exists, and
// nothing proves nobody acted.
const plainNone = "No audit log VirtLens can see was found; this cluster may have no LokiStack; this does not mean nobody acted."

func missing(err error) bool {
	var dns *net.DNSError
	return errors.As(err, &dns) || errors.Is(err, syscall.ECONNREFUSED)
}

// Read asks the gateway for the requests made about the VM in the last 30 days.
func (r *Reader) Read(ctx context.Context, req Request) *Result {
	switch {
	case req.Token == "":
		return notKnown("You are signed in with a certificate, and the LokiStack gateway accepts only a bearer token, so the audit log cannot be read for you. Sign in with a token.")
	case r.o.URL == "":
		return notKnown(plainNone + " VirtLens has no address for the LokiStack gateway; give one with --loki-url.")
	}
	if why := checkURL(r.o.URL); why != "" {
		return notKnown(why)
	}
	q, err := req.Scope.LogQL()
	if err != nil {
		return notKnown("This VM's name cannot be used in a query.")
	}
	now := r.o.Now()
	if why, detail := r.down(now); why != "" {
		return &Result{State: NotKnown, Reason: why, Detail: detail}
	}
	lines, err := r.query(ctx, req.Token, q, now, Limit)
	if err == nil && len(lines) == 0 {
		var probe []line
		if probe, err = r.query(ctx, req.Token, ProbeLogQL, now, 1); err == nil && len(probe) == 0 {
			return notKnown(fmt.Sprintf("The LokiStack's audit tenant holds no audit log lines from the last %d days, so no audit log is forwarded to it, or none has arrived yet.", WindowDays))
		}
	}
	var ref refused
	switch {
	case err == nil:
	case asRefused(err, &ref):
		return &Result{State: NotKnown, Reason: "Your rights do not allow reading the audit log. A role that lets you view audit logs, such as cluster-logging-audit-view, would.",
			Detail: fmt.Sprintf("The LokiStack gateway answered %s.", ref)}
	case errors.As(err, new(clientError)):
		return &Result{State: NotKnown, Reason: "The LokiStack gateway refused the audit query. That is about this read, so the next one is asked again.",
			Detail: fmt.Sprintf("The LokiStack gateway answered %s.", err)}
	default:
		why, detail := r.fail(now, err)
		return &Result{State: NotKnown, Reason: why, Detail: detail}
	}
	res := &Result{State: Read, Truncated: len(lines) >= Limit}
	for _, l := range lines {
		if e, ok := ParseLine(l.text, l.at); ok && req.Scope.Wants(e) {
			res.Entries = append(res.Entries, e)
		}
	}
	return res
}

func asRefused(err error, into *refused) bool {
	e, ok := err.(refused)
	*into = e
	return ok
}

// down is the reason and detail the gateway's last failure was given, while it is not asked again.
func (r *Reader) down(now time.Time) (why, detail string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if now.Before(r.downUntil) {
		return r.downWhy, r.downDetail
	}
	return "", ""
}

// fail remembers that the gateway did not answer. The reason is one plain sentence; the detail holds the
// raw error and when VirtLens will ask again.
func (r *Reader) fail(now time.Time, err error) (why, detail string) {
	until := now.Add(Backoff)
	why = "The LokiStack gateway did not answer."
	detail = fmt.Sprintf("The gateway did not answer the audit query (%s) at %s, so VirtLens will not ask again before %s.",
		err, now.UTC().Format("15:04 UTC"), until.UTC().Format("15:04 UTC"))
	if missing(err) {
		detail = plainNone + " " + detail
	}
	r.mu.Lock()
	r.downUntil, r.downWhy, r.downDetail = until, why, detail
	r.mu.Unlock()
	return why, detail
}

type line struct {
	at   time.Time
	text string
}

// query is one GET of query_range, newest first.
func (r *Reader) query(ctx context.Context, token, logql string, now time.Time, limit int) ([]line, error) {
	ctx, cancel := context.WithTimeout(ctx, r.o.Timeout)
	defer cancel()
	v := url.Values{"query": {logql}, "limit": {strconv.Itoa(limit)}, "direction": {"backward"},
		"start": {strconv.FormatInt(now.Add(-WindowDays*24*time.Hour).UnixNano(), 10)}, "end": {strconv.FormatInt(now.UnixNano(), 10)}}
	hr, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(r.o.URL, "/")+queryPath+"?"+v.Encode(), nil)
	if err != nil {
		return nil, err
	}
	hr.Header.Set("Authorization", "Bearer "+token)
	hr.Header.Set("Accept", "application/json")
	res, err := r.client.Do(hr)
	if err != nil {
		return nil, noAnswer{err}
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden {
		_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 1<<16))
		return nil, refused{res.StatusCode}
	}
	if res.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 1<<16))
		if res.StatusCode >= 400 && res.StatusCode < 500 {
			return nil, clientError{res.StatusCode}
		}
		return nil, fmt.Errorf("HTTP %d", res.StatusCode)
	}
	var body struct {
		Status string `json:"status"`
		Data   struct {
			Result []struct {
				Values [][2]string `json:"values"`
			} `json:"result"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 32<<20)).Decode(&body); err != nil || body.Status != "success" {
		return nil, fmt.Errorf("an answer VirtLens cannot read")
	}
	var out []line
	for _, s := range body.Data.Result {
		for _, p := range s.Values {
			ns, _ := strconv.ParseInt(p[0], 10, 64)
			out = append(out, line{at: time.Unix(0, ns), text: p[1]})
		}
	}
	return out, nil
}

// urlFree is an error without the address, which may name internal hosts the page need not show.
func urlFree(err error) string {
	if ue, ok := err.(*url.Error); ok {
		err = ue.Err
	}
	if ne, ok := err.(net.Error); ok && ne.Timeout() {
		return "timed out"
	}
	return err.Error()
}

func checkURL(base string) string {
	u, err := url.Parse(base)
	if err != nil || u.Host == "" || u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Sprintf("The LokiStack address %q is not a web address. Check --loki-url.", base)
	}
	if u.Scheme == "https" {
		return ""
	}
	if ip := net.ParseIP(u.Hostname()); u.Hostname() == "localhost" || ip != nil && ip.IsLoopback() {
		return ""
	}
	return fmt.Sprintf("The LokiStack address %q does not use https, and VirtLens will not send a token over plain http to another machine.", base)
}
