package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"testing"
	"testing/fstest"
	"time"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/httpapi"
)

func TestServerTimeoutsFollowTheTimeoutsTheServerAlreadyHas(t *testing.T) {
	o := serveOptions{apiTimeout: time.Minute, metricsTimeout: 30 * time.Second, usageTimeout: 2 * time.Minute, clusterTimeout: 10 * time.Second}
	got := timeoutsFor(o)
	if got.ReadHeader <= 0 || got.Read < got.ReadHeader || got.Idle <= 0 {
		t.Errorf("read side not bounded: %+v", got)
	}
	if got.Write <= o.usageTimeout {
		t.Errorf("write time %v does not outlast the slowest read, %v", got.Write, o.usageTimeout)
	}
	o.apiTimeout = 10 * time.Minute
	if got := timeoutsFor(o); got.Write <= o.apiTimeout {
		t.Errorf("write time %v does not follow --api-timeout %v", got.Write, o.apiTimeout)
	}
}

func startShort(t *testing.T, h http.Handler) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := newServer(ln.Addr().String(), h, serverTimeouts{ReadHeader: 200 * time.Millisecond, Read: 400 * time.Millisecond, Write: 400 * time.Millisecond, Idle: time.Second})
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })
	return ln.Addr().String()
}

// closedWithin reports whether the server ends the connection c within d, whatever it sends first.
func closedWithin(c net.Conn, d time.Duration) bool {
	_ = c.SetReadDeadline(time.Now().Add(d))
	_, err := io.Copy(io.Discard, c)
	ne, isNet := err.(net.Error)
	return !isNet || !ne.Timeout()
}

func TestSlowClientsAreDropped(t *testing.T) {
	addr := startShort(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		if r.URL.Path == "/slow" {
			time.Sleep(900 * time.Millisecond)
		}
		_, _ = fmt.Fprint(w, "ok")
	}))
	dial := func() net.Conn {
		c, err := net.Dial("tcp", addr)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = c.Close() })
		return c
	}
	t.Run("a connection that sends nothing", func(t *testing.T) {
		if !closedWithin(dial(), 2*time.Second) {
			t.Error("still open")
		}
	})
	t.Run("headers that never finish", func(t *testing.T) {
		c := dial()
		_, _ = fmt.Fprint(c, "GET / HTTP/1.1\r\nHost: 127.0.0.1\r\nX-A: b\r\n")
		if !closedWithin(c, 2*time.Second) {
			t.Error("still open")
		}
	})
	t.Run("a body that stops arriving", func(t *testing.T) {
		c := dial()
		_, _ = fmt.Fprint(c, "POST /body HTTP/1.1\r\nHost: 127.0.0.1\r\nContent-Length: 100\r\n\r\nx")
		if !closedWithin(c, 2*time.Second) {
			t.Error("still open")
		}
	})
	t.Run("an idle connection after a request", func(t *testing.T) {
		c := dial()
		_, _ = fmt.Fprint(c, "GET / HTTP/1.1\r\nHost: 127.0.0.1\r\n\r\n")
		br := bufio.NewReader(c)
		if _, err := br.ReadString('k'); err != nil { // the body "ok"
			t.Fatal(err)
		}
		// The idle time (1 s) is longer than the request read time (400 ms): a server without an idle time
		// would fall back to the read time and close the connection at 400 ms.
		_ = c.SetReadDeadline(time.Now().Add(700 * time.Millisecond))
		if _, err := br.ReadByte(); err == nil {
			t.Fatal("unexpected data")
		} else if ne, ok := err.(net.Error); !ok || !ne.Timeout() {
			t.Fatalf("the connection closed before the idle time: %v", err)
		}
		_ = c.SetReadDeadline(time.Now().Add(2 * time.Second))
		if _, err := br.ReadByte(); err == nil {
			t.Fatal("unexpected data")
		} else if ne, ok := err.(net.Error); ok && ne.Timeout() {
			t.Error("still open after the idle time")
		}
	})
	t.Run("a response that is slower than the write time", func(t *testing.T) {
		c := dial()
		_, _ = fmt.Fprint(c, "GET /slow HTTP/1.1\r\nHost: 127.0.0.1\r\n\r\n")
		_ = c.SetReadDeadline(time.Now().Add(2 * time.Second))
		got, _ := io.ReadAll(c)
		if len(got) != 0 {
			t.Errorf("the client received %q from a response slower than the write time; it should receive nothing", got)
		}
	})
}

func TestNewServerSetsEveryLimit(t *testing.T) {
	want := serverTimeouts{ReadHeader: 1 * time.Second, Read: 2 * time.Second, Write: 3 * time.Second, Idle: 4 * time.Second}
	srv := newServer("127.0.0.1:0", http.NotFoundHandler(), want)
	if srv.ReadHeaderTimeout != want.ReadHeader || srv.ReadTimeout != want.Read || srv.WriteTimeout != want.Write || srv.IdleTimeout != want.Idle {
		t.Errorf("limits not carried to the server: %+v", srv)
	}
}

// An upload sets its own body time, so the server's short read time must not cut a body that arrives slowly.
func TestAnUploadMayTakeLongerToArriveThanTheServersReadTime(t *testing.T) {
	h := httpapi.New(httpapi.Config{Static: fstest.MapFS{"index.html": {Data: []byte("x")}}, Cluster: demo.Cluster(), Snapshot: demo.Snapshot(), UploadReadTimeout: 5 * time.Second})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := newServer(ln.Addr().String(), h, serverTimeouts{ReadHeader: time.Second, Read: 300 * time.Millisecond, Write: 5 * time.Second, Idle: time.Second})
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })
	base := "http://" + ln.Addr().String()
	res, err := http.Get(base + "/api/v1/migration-check")
	if err != nil {
		t.Fatal(err)
	}
	var tok struct {
		CSRFToken string `json:"csrfToken"`
	}
	_ = json.NewDecoder(res.Body).Decode(&tok)
	_ = res.Body.Close()
	c, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	part := "--xx\r\nContent-Disposition: form-data; name=\"file\"; filename=\"a.xlsx\"\r\n\r\nPK"
	tail := "\r\n--xx--\r\n"
	_, _ = fmt.Fprintf(c, "POST /api/v1/migration-check HTTP/1.1\r\nHost: 127.0.0.1\r\nX-CSRF-Token: %s\r\nContent-Type: multipart/form-data; boundary=xx\r\nContent-Length: %d\r\n\r\n%s", tok.CSRFToken, len(part)+len(tail), part)
	time.Sleep(700 * time.Millisecond)
	_, _ = fmt.Fprint(c, tail)
	_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
	if _, err := http.ReadResponse(bufio.NewReader(c), nil); err != nil {
		t.Fatalf("the connection was cut before the upload finished: %v", err)
	}
}
