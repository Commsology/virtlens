package updatecheck

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

func release(t *testing.T, body string, code int) (*httptest.Server, *atomic.Int32, *http.Header) {
	t.Helper()
	var hits atomic.Int32
	var seen http.Header
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		seen = r.Header.Clone()
		w.WriteHeader(code)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv, &hits, &seen
}

func newChecker(url, current string, c *clock) *Checker {
	return New(Options{Current: current, URL: url, Now: c.now})
}

func TestOffByDefault(t *testing.T) {
	var c *Checker
	st := c.Status()
	if st.Enabled || st.State != Off {
		t.Fatalf("a nil checker must say off, got %+v", st)
	}
	if err := c.Check(context.Background()); err != nil {
		t.Fatalf("checking with the check off must do nothing: %v", err)
	}
}

func TestNewerReleaseIsReported(t *testing.T) {
	srv, hits, seen := release(t, `{"tag_name":"v1.4.0","html_url":"https://evil.example/x"}`, 200)
	clk := &clock{time.Date(2026, 11, 22, 9, 0, 0, 0, time.UTC)}
	c := newChecker(srv.URL, "v1.3.2", clk)
	if st := c.Status(); !st.Enabled || st.State != NotKnown || !strings.Contains(st.Reason, "not yet") {
		t.Fatalf("before the first check: %+v", st)
	}
	if err := c.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	st := c.Status()
	if st.State != Available || st.Latest != "v1.4.0" || st.Current != "v1.3.2" {
		t.Fatalf("got %+v", st)
	}
	if st.URL != "https://github.com/neil1taylor/virtlens/releases/tag/v1.4.0" {
		t.Fatalf("the link must be built from the tag, never taken from the answer: %q", st.URL)
	}
	if st.CheckedAt == nil || !st.CheckedAt.Equal(clk.t) {
		t.Fatalf("checkedAt: %v", st.CheckedAt)
	}
	if hits.Load() != 1 {
		t.Fatalf("hits %d", hits.Load())
	}
	for k := range *seen {
		switch http.CanonicalHeaderKey(k) {
		case "Accept", "User-Agent", "Accept-Encoding":
		default:
			t.Fatalf("header %s sent; only a fixed Accept and User-Agent may go", k)
		}
	}
	if ua := seen.Get("User-Agent"); strings.Contains(ua, "1.3") || ua == "" {
		t.Fatalf("the user agent must be fixed and carry no version: %q", ua)
	}
}

func TestSameOrOlderReleaseIsCurrent(t *testing.T) {
	for _, current := range []string{"v1.4.0", "1.4.0", "v1.5.0", "v1.4.0-12-gabc1234-dirty"} {
		srv, _, _ := release(t, `{"tag_name":"v1.4.0"}`, 200)
		c := newChecker(srv.URL, current, &clock{time.Now()})
		if err := c.Check(context.Background()); err != nil {
			t.Fatal(err)
		}
		if st := c.Status(); st.State != Current {
			t.Fatalf("%s: %+v", current, st)
		}
	}
}

func TestOnceADay(t *testing.T) {
	srv, hits, _ := release(t, `{"tag_name":"v1.4.0"}`, 200)
	clk := &clock{time.Date(2026, 11, 22, 9, 0, 0, 0, time.UTC)}
	c := newChecker(srv.URL, "v1.3.0", clk)
	for range 3 {
		if err := c.Check(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if hits.Load() != 1 {
		t.Fatalf("three checks within a day made %d requests", hits.Load())
	}
	clk.t = clk.t.Add(23 * time.Hour)
	_ = c.Check(context.Background())
	if hits.Load() != 1 {
		t.Fatalf("23 hours later made %d requests", hits.Load())
	}
	clk.t = clk.t.Add(2 * time.Hour)
	_ = c.Check(context.Background())
	if hits.Load() != 2 {
		t.Fatalf("25 hours later made %d requests", hits.Load())
	}
}

func TestNetworkFailureIsNotKnownNeverCurrent(t *testing.T) {
	srv, _, _ := release(t, `{"tag_name":"v1.4.0"}`, 200)
	url := srv.URL
	srv.Close()
	c := newChecker(url, "v1.3.0", &clock{time.Now()})
	if err := c.Check(context.Background()); err == nil {
		t.Fatal("a failed request must be returned so it can be logged")
	}
	st := c.Status()
	if st.State != NotKnown || st.Reason == "" || st.Latest != "" {
		t.Fatalf("got %+v", st)
	}
}

func TestFailureKeepsLastGoodAnswerButSaysItFailed(t *testing.T) {
	var fail atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if fail.Load() {
			http.Error(w, "no", http.StatusBadGateway)
			return
		}
		_, _ = w.Write([]byte(`{"tag_name":"v1.4.0"}`))
	}))
	defer srv.Close()
	clk := &clock{time.Date(2026, 11, 22, 9, 0, 0, 0, time.UTC)}
	c := newChecker(srv.URL, "v1.3.0", clk)
	_ = c.Check(context.Background())
	fail.Store(true)
	clk.t = clk.t.Add(25 * time.Hour)
	_ = c.Check(context.Background())
	if st := c.Status(); st.State != NotKnown || !strings.Contains(st.Reason, "502") {
		t.Fatalf("got %+v", st)
	}
}

func TestBadAnswersAreNotKnown(t *testing.T) {
	cases := map[string]struct {
		body string
		code int
		want string
	}{
		"no release yet": {`{"message":"Not Found"}`, 404, "no release"},
		"server error":   {`oops`, 500, "500"},
		"not json":       {`<html>`, 200, "read"},
		"odd tag":        {`{"tag_name":"../../x"}`, 200, "version"},
		"empty":          {`{}`, 200, "version"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			srv, _, _ := release(t, tc.body, tc.code)
			c := newChecker(srv.URL, "v1.3.0", &clock{time.Now()})
			_ = c.Check(context.Background())
			st := c.Status()
			if st.State != NotKnown || !strings.Contains(st.Reason, tc.want) {
				t.Fatalf("got %+v, want reason containing %q", st, tc.want)
			}
		})
	}
}

func TestBuildWithNoVersionCannotBeCompared(t *testing.T) {
	srv, _, _ := release(t, `{"tag_name":"v1.4.0"}`, 200)
	c := newChecker(srv.URL, "dev", &clock{time.Now()})
	_ = c.Check(context.Background())
	st := c.Status()
	if st.State != NotKnown || !strings.Contains(st.Reason, "release version") {
		t.Fatalf("got %+v", st)
	}
}

func TestHugeAnswerIsRefused(t *testing.T) {
	srv, _, _ := release(t, `{"tag_name":"v9.0.0","pad":"`+strings.Repeat("x", 2<<20)+`"}`, 200)
	c := newChecker(srv.URL, "v1.3.0", &clock{time.Now()})
	_ = c.Check(context.Background())
	if st := c.Status(); st.State != NotKnown {
		t.Fatalf("got %+v", st)
	}
}

func TestRunChecksAtOnceAndStops(t *testing.T) {
	srv, hits, _ := release(t, `{"tag_name":"v1.4.0"}`, 200)
	c := newChecker(srv.URL, "v1.3.0", &clock{time.Now()})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { c.Run(ctx, time.Hour); close(done) }()
	deadline := time.After(5 * time.Second)
	for hits.Load() == 0 {
		select {
		case <-deadline:
			t.Fatal("Run made no first check")
		case <-time.After(5 * time.Millisecond):
		}
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not stop")
	}
}
