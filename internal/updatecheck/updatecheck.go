// Package updatecheck tells the person whether the project has published a newer release (spec D8). It is
// off unless the administrator turns it on. When on, it makes one GET request a day to the project's public
// releases list on GitHub. The request carries a fixed User-Agent and no version, cluster name, user name
// or any other identifier; the answer is read for its tag only.
package updatecheck

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"sync"
	"time"
)

// DefaultURL is the public, unauthenticated list entry for the newest published release (a draft or
// a pre-release is never "latest").
const DefaultURL = "https://api.github.com/repos/neil1taylor/virtlens/releases/latest"

const releasePage = "https://github.com/neil1taylor/virtlens/releases/tag/"

const (
	// Interval is how long a good answer is kept before the next request.
	Interval = 24 * time.Hour
	// RetryAfterFailure is how long to wait after a request that failed.
	RetryAfterFailure = time.Hour
	timeout           = 10 * time.Second
	maxBody           = 1 << 20
	userAgent         = "virtlens-update-check"
)

// State is what the check can say.
type State string

const (
	// Off means the administrator did not turn the check on.
	Off State = "off"
	// Current means no newer release exists.
	Current State = "current"
	// Available means a newer release exists.
	Available State = "available"
	// NotKnown means the check is on but has no answer, and Reason says why. It is never shown as current.
	NotKnown State = "not_known"
)

// Status is the check's answer, for the status the person reads.
type Status struct {
	Enabled   bool
	State     State
	Current   string
	Latest    string
	URL       string
	CheckedAt *time.Time
	Reason    string
}

// Options configure a Checker. Current is this build's version.
type Options struct {
	Current string
	// URL is the release list entry to read. Empty means DefaultURL.
	URL    string
	Client *http.Client
	Now    func() time.Time
	Logger *slog.Logger
}

// Checker holds the last answer. A nil *Checker is the check turned off.
type Checker struct {
	opt Options

	mu      sync.Mutex
	last    time.Time
	retryIn time.Duration
	status  Status
}

// New returns a Checker that is on.
func New(o Options) *Checker {
	if o.URL == "" {
		o.URL = DefaultURL
	}
	if o.Client == nil {
		o.Client = &http.Client{Timeout: timeout}
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	c := &Checker{opt: o}
	c.status = Status{Enabled: true, State: NotKnown, Current: o.Current, Reason: "The check has not yet asked the project for its latest release."}
	return c
}

// Status is the last answer. It makes no request.
func (c *Checker) Status() Status {
	if c == nil {
		return Status{State: Off}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.status
}

// Check asks for the latest release unless it asked within the last day (within the last hour after a failure).
// It returns the failure, if any, so that the caller can log it; Status already says it.
func (c *Checker) Check(ctx context.Context) error {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	if !c.last.IsZero() && c.opt.Now().Sub(c.last) < c.retryIn {
		c.mu.Unlock()
		return nil
	}
	c.mu.Unlock()

	tag, err := c.fetch(ctx)
	now := c.opt.Now()
	c.mu.Lock()
	defer c.mu.Unlock()
	c.last = now
	st := Status{Enabled: true, Current: c.opt.Current, CheckedAt: &now}
	if err == nil {
		st, err = decide(st, tag)
	}
	if err != nil {
		st.State, st.Latest, st.URL, st.Reason = NotKnown, "", "", err.Error()
		c.retryIn = RetryAfterFailure
	} else {
		c.retryIn = Interval
	}
	c.status = st
	return err
}

// Run checks at once and then every hour (Check itself keeps to one request a day) until ctx ends.
func (c *Checker) Run(ctx context.Context, every time.Duration) {
	if c == nil {
		return
	}
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		if err := c.Check(ctx); err != nil && c.opt.Logger != nil {
			c.opt.Logger.Warn("the update check could not read the latest release", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (c *Checker) fetch(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.opt.URL, nil)
	if err != nil {
		return "", errors.New("the update check address is not valid")
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", userAgent)
	resp, err := c.opt.Client.Do(req)
	if err != nil {
		return "", errors.New("the project's releases page could not be reached")
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return "", errors.New("the project has published no release yet")
	case resp.StatusCode != http.StatusOK:
		return "", fmt.Errorf("the project's releases page answered %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil || len(body) > maxBody {
		return "", errors.New("the answer of the releases page could not be read")
	}
	var rel struct {
		Tag string `json:"tag_name"`
	}
	if err := json.Unmarshal(body, &rel); err != nil {
		return "", errors.New("the answer of the releases page could not be read")
	}
	return rel.Tag, nil
}

func decide(st Status, tag string) (Status, error) {
	latest, ok := parse(tag)
	if !ok {
		return st, errors.New("the latest release has no version VirtLens can read")
	}
	cur, ok := parse(st.Current)
	if !ok {
		return st, errors.New("this build has no release version, so it cannot be compared with the latest release")
	}
	st.Latest = tag
	if latest.newerThan(cur) {
		st.State, st.URL = Available, releasePage+tag
	} else {
		st.State = Current
	}
	return st, nil
}

type version [3]int

func (a version) newerThan(b version) bool {
	for i := range a {
		if a[i] != b[i] {
			return a[i] > b[i]
		}
	}
	return false
}

// A build made after a tag reads like v1.3.0-12-gabc1234-dirty; it is compared as v1.3.0.
var versionRE = regexp.MustCompile(`^v?(\d{1,6})\.(\d{1,6})\.(\d{1,6})(-[0-9A-Za-z.-]{1,64})?$`)

func parse(s string) (version, bool) {
	m := versionRE.FindStringSubmatch(s)
	if m == nil {
		return version{}, false
	}
	var v version
	for i := range v {
		v[i], _ = strconv.Atoi(m[i+1])
	}
	return v, true
}
