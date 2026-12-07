package httpapi_test

import (
	"fmt"
	"net"
	"net/http/httptest"
	"net/url"
	"testing"
	"testing/fstest"
	"time"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/httpapi"
)

// stall opens a connection that sends the headers of an upload and the start of its
// body, then sends nothing more. The server's handler is left reading the body.
func stall(t *testing.T, base, path, csrf, field string) net.Conn {
	t.Helper()
	u, _ := url.Parse(base)
	c, err := net.Dial("tcp", u.Host)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	_, err = fmt.Fprintf(c, "POST %s HTTP/1.1\r\nHost: %s\r\nX-CSRF-Token: %s\r\nContent-Type: multipart/form-data; boundary=xx\r\nContent-Length: 1000000\r\n\r\n--xx\r\nContent-Disposition: form-data; name=%q; filename=\"a.xlsx\"\r\n\r\nPK", path, u.Host, csrf, field)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestStalledUploadsCannotHoldTheReadingSlotsForLong(t *testing.T) {
	srv := httptest.NewServer(httpapi.New(httpapi.Config{
		Static: fstest.MapFS{"index.html": {Data: []byte("x")}}, Cluster: demo.Cluster(), Snapshot: demo.Snapshot(),
		UploadReadTimeout: 300 * time.Millisecond,
	}))
	t.Cleanup(srv.Close)
	token := diffToken(t, srv.URL)
	good := map[string]func() int{
		"diff": func() int {
			return postDiff(t, srv.URL, vmsWorkbook(t, 1), vmsWorkbook(t, 2), withCSRF(token)).StatusCode
		},
		"migration check": func() int { return upload(t, srv.URL, rvtoolsFile(t, "a"), withCSRF(token)).StatusCode },
	}
	for name, path := range map[string][2]string{"diff": {diffPath, "old"}, "migration check": {checkPath, "file"}} {
		t.Run(name, func(t *testing.T) {
			stall(t, srv.URL, path[0], token, path[1])
			stall(t, srv.URL, path[0], token, path[1])
			time.Sleep(100 * time.Millisecond)
			if got := good[name](); got != 429 {
				t.Fatalf("with both slots held by stalled uploads a third got %d, want 429 (the test does not hold the slots)", got)
			}
			time.Sleep(700 * time.Millisecond)
			if got := good[name](); got != 200 {
				t.Errorf("after the read deadline a normal upload got %d, want 200: the stalled uploads still hold the slots", got)
			}
		})
	}
}

func TestARequestOverTheWholeCapSaysWhichLimitAndWhichRequest(t *testing.T) {
	srv := newDemoServer(t)
	token := diffToken(t, srv.URL)
	body, ct := twoFilesAndExtra(t, vmsWorkbook(t, 1), vmsWorkbook(t, 2), make([]byte, 102<<20))
	r := send(t, "POST", srv.URL+diffPath, body, ct, withCSRF(token))
	text := string(r.Body)
	if r.StatusCode != 413 || !contains(text, "101 MiB") || !contains(text, "comparison") || contains(text, "export fewer sheets") {
		t.Errorf("%d %.300s", r.StatusCode, text)
	}
}
