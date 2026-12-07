package httpapi_test

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/neil1taylor/virtlens/internal/collector"
	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/guest"
	"github.com/neil1taylor/virtlens/internal/httpapi"
	"github.com/neil1taylor/virtlens/internal/session"
	"github.com/neil1taylor/virtlens/internal/snapcache"
	"github.com/neil1taylor/virtlens/internal/tables"
	"github.com/neil1taylor/virtlens/internal/testcluster"
)

type guestPart struct {
	State  string `json:"state"`
	Reason string `json:"reason"`
}

type guestResponse struct {
	State  string `json:"state"`
	Reason string `json:"reason"`
	Info   struct {
		guestPart
		AgentVersion string `json:"agentVersion"`
		Hostname     string `json:"hostname"`
		OS           struct {
			PrettyName    string `json:"prettyName"`
			KernelRelease string `json:"kernelRelease"`
		} `json:"os"`
	} `json:"info"`
	Users struct {
		guestPart
		Items []struct {
			Name      string  `json:"name"`
			Domain    string  `json:"domain"`
			LoginTime *string `json:"loginTime"`
		} `json:"items"`
	} `json:"users"`
	FileSystems struct {
		guestPart
		Source *string `json:"source"`
		Items  []struct {
			MountPoint    string   `json:"mountPoint"`
			FsType        *string  `json:"fsType"`
			DiskName      *string  `json:"diskName"`
			CapacityBytes *int64   `json:"capacityBytes"`
			UsedBytes     *int64   `json:"usedBytes"`
			FreeBytes     *int64   `json:"freeBytes"`
			FreePercent   *float64 `json:"freePercent"`
			SizeNote      *string  `json:"sizeNote"`
		} `json:"items"`
	} `json:"fileSystems"`
}

func decodeGuest(t *testing.T, body []byte) guestResponse {
	t.Helper()
	var g guestResponse
	if err := json.Unmarshal(body, &g); err != nil {
		t.Fatalf("%v: %.300s", err, body)
	}
	return g
}

// ---- demo mode: the guest answers are the bundle's ----

func TestTheGuestOfAVMInDemoModeIsTheBundlesAnswers(t *testing.T) {
	srv := newDemoServer(t)
	res := get(t, srv.URL+"/api/v1/vms/prod/web-01/guest", nil)
	if res.StatusCode != 200 {
		t.Fatalf("status %d", res.StatusCode)
	}
	body, _ := io.ReadAll(res.Body)
	g := decodeGuest(t, body)
	if g.State != "ok" || g.Info.State != "ok" || g.Users.State != "ok" || g.FileSystems.State != "ok" {
		t.Fatalf("states %q %q %q %q", g.State, g.Info.State, g.Users.State, g.FileSystems.State)
	}
	if g.Info.Hostname != "web-01" || g.Info.AgentVersion == "" || g.Info.OS.PrettyName != "Red Hat Enterprise Linux 9.6" || g.Info.OS.KernelRelease == "" {
		t.Errorf("info %+v", g.Info)
	}
	if len(g.Users.Items) != 1 || g.Users.Items[0].Name == "" || g.Users.Items[0].LoginTime == nil {
		t.Errorf("users %+v", g.Users)
	}
	if g.FileSystems.Source == nil || *g.FileSystems.Source != "guest agent" || len(g.FileSystems.Items) < 2 {
		t.Fatalf("file systems %+v", g.FileSystems)
	}
	root := g.FileSystems.Items[0]
	if root.MountPoint != "/" || root.CapacityBytes == nil || root.UsedBytes == nil || root.FreeBytes == nil || root.FreePercent == nil {
		t.Errorf("root %+v", root)
	}
}

func TestAStoppedVMAndAVMWithNoConnectedAgentSayWhyAndAreNotAsked(t *testing.T) {
	srv := newDemoServer(t)
	for path, state := range map[string]string{"/api/v1/vms/prod/report-01/guest": "not_running", "/api/v1/vms/prod/legacy-app/guest": "not_connected"} {
		res := get(t, srv.URL+path, nil)
		body, _ := io.ReadAll(res.Body)
		if res.StatusCode != 200 {
			t.Fatalf("%s: %d", path, res.StatusCode)
		}
		g := decodeGuest(t, body)
		if g.State != state || g.Reason == "" {
			t.Errorf("%s: state %q reason %q, want %s with a reason", path, g.State, g.Reason, state)
		}
		if g.FileSystems.State != "not_read" || g.Users.State != "not_read" || g.Info.State != "not_read" {
			t.Errorf("%s: parts %q %q %q, want not_read", path, g.FileSystems.State, g.Users.State, g.Info.State)
		}
		if g.FileSystems.Items == nil || g.Users.Items == nil {
			t.Errorf("%s: lists must be [] not null", path)
		}
	}
}

func TestAGuestOfAVMThatIsNotThereOrNamedBadlyIs404(t *testing.T) {
	srv := newDemoServer(t)
	for _, p := range []string{"/api/v1/vms/prod/nope/guest", "/api/v1/vms/nope/web-01/guest", "/api/v1/vms/prod/..%2fweb-01/guest"} {
		if res := get(t, srv.URL+p, nil); res.StatusCode != 404 {
			t.Errorf("%s: %d", p, res.StatusCode)
		}
	}
}

func TestThePartitionsTableAndItsCSVAreServedFromTheDemo(t *testing.T) {
	srv := newDemoServer(t)
	res := get(t, srv.URL+"/api/v1/tables/partitions?pageSize=500", nil)
	if res.StatusCode != 200 {
		t.Fatalf("status %d", res.StatusCode)
	}
	var tr tableResponse
	if err := json.NewDecoder(res.Body).Decode(&tr); err != nil {
		t.Fatal(err)
	}
	if tr.Total < 20 {
		t.Errorf("only %d rows", tr.Total)
	}
	csv := get(t, srv.URL+"/api/v1/tables/partitions.csv", nil)
	b, _ := io.ReadAll(csv.Body)
	if csv.StatusCode != 200 || !strings.Contains(string(b), "Guest agent") || !strings.Contains(string(b), "web-01") {
		t.Errorf("csv %d: %.200s", csv.StatusCode, b)
	}
}

// ---- live mode: a real collector and cache, and a fake cluster that serves the guest subresources ----

func newGuestInvEnv(t *testing.T) *invEnv {
	t.Helper()
	e := &invEnv{clock: &testClock{now: time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC)}, logs: &bytes.Buffer{}}
	e.cluster = testcluster.New(t)
	e.cluster.AddUser("tok-admin", testcluster.User{Name: "kube:admin", Groups: []string{"system:cluster-admins"}, All: true})
	e.cluster.AddUser("tok-alice", testcluster.User{Name: "alice", Namespaces: []string{"team-a"}, ListNamespaces: true})
	e.cluster.AddUser("tok-nofs", testcluster.User{Name: "nina", Namespaces: []string{"team-a"}, ListNamespaces: true, Forbidden: []string{"virtualmachineinstances/filesystemlist"}})
	e.cluster.AddVM("team-a", "a-vm", "node-a")
	e.cluster.AddVM("team-b", "b-vm", "node-b")
	e.cluster.AddVM("team-a", "stopped-vm", "")
	fs := `{"items":[{"diskName":"vda1","mountPoint":"/","fileSystemType":"xfs","usedBytes":4000,"totalBytes":10000},{"diskName":"vol1","mountPoint":"System Reserved","fileSystemType":"NTFS","usedBytes":0,"totalBytes":0}]}`
	for _, v := range [][2]string{{"team-a", "a-vm"}, {"team-b", "b-vm"}} {
		e.cluster.AddGuest(v[0], v[1], fs, `{"items":[{"userName":"root","domain":"","loginTime":1763600000}]}`,
			`{"guestAgentVersion":"9.0","hostname":"`+v[1]+`","os":{"prettyName":"RHEL 9","kernelRelease":"5.14"}}`)
	}
	e.store = session.NewStore(e.clock.Now)
	log := slog.New(slog.NewTextHandler(e.logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	reader := collector.New(collector.Options{Now: e.clock.Now})
	e.cache = snapcache.New(snapcache.Options{Reader: reader, Check: reader.CanReadEverything, Interval: time.Hour, Timeout: 10 * time.Second, Logger: log, Now: e.clock.Now, Guest: guest.Reader{}})
	t.Cleanup(e.cache.Close)
	e.handler, e.routes = httpapi.NewWithRoutes(httpapi.Config{
		Static: fstest.MapFS{"index.html": {Data: []byte("<!doctype html>")}}, Cluster: demo.Cluster(), Cache: e.cache,
		Auth: &httpapi.Auth{Sessions: e.store, Now: e.clock.Now, Logger: log},
	})
	e.srv = httptest.NewServer(e.handler)
	t.Cleanup(e.srv.Close)
	return e
}

func (e *invEnv) guestCalls(token string) []string {
	var out []string
	for _, c := range e.cluster.Calls() {
		if strings.Contains(c.Path, "subresources.kubevirt.io") && c.Token == token {
			out = append(out, c.Method+" "+c.Path)
		}
	}
	return out
}

func TestAUserReadsTheirVMsGuestWithTheirOwnTokenAndOnlyWithGET(t *testing.T) {
	e := newGuestInvEnv(t)
	alice, _ := e.signIn(t, "tok-alice")
	r := e.get(t, "/api/v1/vms/team-a/a-vm/guest", alice)
	if r.StatusCode != 200 {
		t.Fatalf("%d %s", r.StatusCode, r.Body)
	}
	g := decodeGuest(t, r.Body)
	if g.State != "ok" || g.Info.Hostname != "a-vm" || len(g.Users.Items) != 1 || len(g.FileSystems.Items) != 2 {
		t.Errorf("%+v", g)
	}
	if it := g.FileSystems.Items[0]; it.FreeBytes == nil || *it.FreeBytes != 6000 || it.FreePercent == nil || *it.FreePercent != 60 {
		t.Errorf("free space %+v", it)
	} else if it.SizeNote != nil {
		t.Errorf("a file system with a size has no size note: %q", *it.SizeNote)
	}
	if it := g.FileSystems.Items[1]; it.CapacityBytes != nil || it.UsedBytes != nil || it.SizeNote == nil || *it.SizeNote != tables.NoSizeNote {
		t.Errorf("a size of 0 from the agent is not known, with the reason: %+v", it)
	}
	calls := e.guestCalls("tok-alice")
	if len(calls) != 3 {
		t.Errorf("calls %v, want the three subresources", calls)
	}
	for _, c := range calls {
		if !strings.HasPrefix(c, "GET ") {
			t.Errorf("non-GET call %s", c)
		}
	}
	if v := e.cluster.Violations(); len(v) != 0 {
		t.Errorf("writes attempted: %v", v)
	}
}

func TestAUserCannotReadAnotherNamespacesGuestAndTheClusterIsNeverAsked(t *testing.T) {
	e := newGuestInvEnv(t)
	alice, _ := e.signIn(t, "tok-alice")
	r := e.get(t, "/api/v1/vms/team-b/b-vm/guest", alice)
	if r.StatusCode != 404 {
		t.Fatalf("%d %s", r.StatusCode, r.Body)
	}
	if strings.Contains(string(r.Body), "b-vm") {
		t.Errorf("the answer names the VM: %s", r.Body)
	}
	if calls := e.guestCalls("tok-alice"); len(calls) != 0 {
		t.Errorf("the cluster was asked for another namespace's guest: %v", calls)
	}
}

func TestARefusedFileSystemListIsSaidSoWhileTheOtherPartsStillRead(t *testing.T) {
	e := newGuestInvEnv(t)
	nina, _ := e.signIn(t, "tok-nofs")
	r := e.get(t, "/api/v1/vms/team-a/a-vm/guest", nina)
	if r.StatusCode != 200 {
		t.Fatalf("%d %s", r.StatusCode, r.Body)
	}
	g := decodeGuest(t, r.Body)
	if g.FileSystems.State != "refused" || !strings.Contains(g.FileSystems.Reason, "rights do not allow") {
		t.Errorf("file systems %+v", g.FileSystems)
	}
	if len(g.FileSystems.Items) != 0 {
		t.Errorf("with no metrics there are no file systems to show: %+v", g.FileSystems.Items)
	}
	if g.Info.State != "ok" || g.Users.State != "ok" {
		t.Errorf("the others: %q %q", g.Info.State, g.Users.State)
	}
}

func TestAVMThatIsNotRunningIsNotAskedAboutItsGuest(t *testing.T) {
	e := newGuestInvEnv(t)
	alice, _ := e.signIn(t, "tok-alice")
	r := e.get(t, "/api/v1/vms/team-a/stopped-vm/guest", alice)
	g := decodeGuest(t, r.Body)
	if r.StatusCode != 200 || g.State != "not_running" {
		t.Fatalf("%d %s", r.StatusCode, r.Body)
	}
	if calls := e.guestCalls("tok-alice"); len(calls) != 0 {
		t.Errorf("asked: %v", calls)
	}
}

func TestThePartitionsTableFillsInOnceTheGuestsAreReadWithTheCallersOwnRights(t *testing.T) {
	e := newGuestInvEnv(t)
	alice, _ := e.signIn(t, "tok-alice")
	var rows []map[string]any
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		r := e.get(t, "/api/v1/tables/partitions", alice)
		if r.StatusCode != 200 {
			t.Fatalf("%d %s", r.StatusCode, r.Body)
		}
		var out struct {
			Rows []struct {
				Cells map[string]any `json:"cells"`
			} `json:"rows"`
		}
		if err := json.Unmarshal(r.Body, &out); err != nil {
			t.Fatal(err)
		}
		rows = rows[:0]
		for _, row := range out.Rows {
			rows = append(rows, row.Cells)
		}
		if len(rows) > 0 && rows[0]["source"] == "Guest agent" || len(rows) > 1 && rows[1]["source"] == "Guest agent" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	var agent, note int
	for _, c := range rows {
		if c["vm"] == "b-vm" {
			t.Errorf("alice sees another team's VM: %v", c)
		}
		if c["source"] == "Guest agent" && c["vm"] == "a-vm" && c["mountPoint"] == "/" {
			agent++
		}
		if c["vm"] == "stopped-vm" && c["note"] != nil {
			note++
		}
	}
	if agent != 1 || note != 1 {
		t.Errorf("rows %v: want a-vm's / from the agent and a note for stopped-vm", rows)
	}
	for _, c := range e.guestCalls("tok-admin") {
		t.Errorf("another user's token was used: %s", c)
	}
	for _, c := range e.guestCalls("tok-alice") {
		if strings.Contains(c, "b-vm") || strings.Contains(c, "userlist") || strings.Contains(c, "guestosinfo") {
			t.Errorf("the table reads only the file systems of her own VMs, got %s", c)
		}
	}
}
