package guest

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"

	"k8s.io/client-go/rest"
)

func TestFileSystemsAreParsedAndAnUnreportedSizeIsNotZero(t *testing.T) {
	raw := `{"items":[
	 {"diskName":"vda1","mountPoint":"/","fileSystemType":"xfs","usedBytes":4000,"totalBytes":10000},
	 {"diskName":"vdb","mountPoint":"/data","fileSystemType":"ext4","usedBytes":0,"totalBytes":0}]}`
	got, err := parseFileSystems([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("want 2 file systems, got %d", len(got))
	}
	root := got[0]
	if root.Disk != "vda1" || root.MountPoint != "/" || root.Type != "xfs" || root.Total == nil || *root.Total != 10000 || root.Used == nil || *root.Used != 4000 {
		t.Errorf("root = %+v", root)
	}
	// KubeVirt writes 0 for a size the agent could not read; a file system of size 0 is not a real one.
	if got[1].Total != nil || got[1].Used != nil {
		t.Errorf("a file system reported with total 0 has sizes %v and %v, want both not known", got[1].Total, got[1].Used)
	}
}

func TestUsersAreParsedWithAndWithoutALoginTime(t *testing.T) {
	got, err := parseUsers([]byte(`{"items":[{"userName":"root","domain":"","loginTime":1763600000.5},{"userName":"svc","domain":"CORP"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Name != "root" || got[0].LoginTime == nil || *got[0].LoginTime != 1763600000.5 {
		t.Fatalf("users = %+v", got)
	}
	if got[1].Domain != "CORP" || got[1].LoginTime != nil {
		t.Errorf("second user = %+v, want domain CORP and no login time", got[1])
	}
}

func TestGuestOSInfoIsParsed(t *testing.T) {
	raw := `{"guestAgentVersion":"9.0","hostname":"web1","timezone":"UTC, 0","os":{"name":"Red Hat Enterprise Linux","prettyName":"Red Hat Enterprise Linux 9.6","version":"9.6","versionId":"9.6","kernelRelease":"5.14.0","kernelVersion":"#1 SMP","machine":"x86_64","id":"rhel"}}`
	got, err := parseInfo([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	want := Info{AgentVersion: "9.0", Hostname: "web1", Timezone: "UTC, 0", Name: "Red Hat Enterprise Linux", PrettyName: "Red Hat Enterprise Linux 9.6", Version: "9.6", VersionID: "9.6",
		KernelRelease: "5.14.0", KernelVersion: "#1 SMP", Machine: "x86_64", ID: "rhel"}
	if got != want {
		t.Errorf("info = %+v, want %+v", got, want)
	}
}

func TestAnAnswerThatIsNotJSONIsAnError(t *testing.T) {
	if _, err := parseFileSystems([]byte(`<html>`)); err == nil {
		t.Error("want an error")
	}
}

type recorder struct {
	mu    sync.Mutex
	calls []string
	auth  []string
}

func (r *recorder) handler(answers map[string]func(w http.ResponseWriter)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		r.mu.Lock()
		r.calls = append(r.calls, req.Method+" "+req.URL.Path)
		r.auth = append(r.auth, req.Header.Get("Authorization"))
		r.mu.Unlock()
		if f, ok := answers[req.URL.Path]; ok {
			f(w)
			return
		}
		http.NotFound(w, req)
	})
}

const base = "/apis/subresources.kubevirt.io/v1/namespaces/shop/virtualmachineinstances/web1/"

func ok(body string) func(http.ResponseWriter) {
	return func(w http.ResponseWriter) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}
}

func status(code int, reason, msg string) func(http.ResponseWriter) {
	return func(w http.ResponseWriter) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		_, _ = w.Write([]byte(`{"kind":"Status","apiVersion":"v1","status":"Failure","message":"` + msg + `","reason":"` + reason + `","code":` + itoa(code) + `}`))
	}
}

func itoa(n int) string { return strconv.Itoa(n) }

func readWith(t *testing.T, answers map[string]func(http.ResponseWriter), parts Part) (*VM, *recorder, error) {
	t.Helper()
	rec := &recorder{}
	srv := httptest.NewServer(rec.handler(answers))
	t.Cleanup(srv.Close)
	vm, err := Reader{}.Read(context.Background(), &rest.Config{Host: srv.URL, BearerToken: "tok-alice"}, "shop", "web1", parts)
	return vm, rec, err
}

func TestReadAsksOnlyForTheNamedPartsWithGETAndTheUsersOwnToken(t *testing.T) {
	vm, rec, err := readWith(t, map[string]func(http.ResponseWriter){
		base + "filesystemlist": ok(`{"items":[{"diskName":"vda1","mountPoint":"/","fileSystemType":"xfs","usedBytes":1,"totalBytes":2}]}`),
	}, FileSystems)
	if err != nil {
		t.Fatal(err)
	}
	if len(rec.calls) != 1 || rec.calls[0] != "GET "+base+"filesystemlist" {
		t.Errorf("calls = %v, want one GET of filesystemlist", rec.calls)
	}
	if rec.auth[0] != "Bearer tok-alice" {
		t.Errorf("authorization = %q", rec.auth[0])
	}
	if vm.FileSystems == nil || vm.FileSystems.State != OK || len(vm.FileSystems.Value) != 1 {
		t.Errorf("file systems = %+v", vm.FileSystems)
	}
	if vm.Users != nil || vm.Info != nil {
		t.Errorf("users and info were not asked for but are set: %+v %+v", vm.Users, vm.Info)
	}
}

func TestReadOfAllThreePartsFillsAllThree(t *testing.T) {
	vm, _, err := readWith(t, map[string]func(http.ResponseWriter){
		base + "filesystemlist": ok(`{"items":[]}`),
		base + "userlist":       ok(`{"items":[{"userName":"root"}]}`),
		base + "guestosinfo":    ok(`{"guestAgentVersion":"9.0","hostname":"web1","os":{"prettyName":"RHEL 9"}}`),
	}, FileSystems|Users|OSInfo)
	if err != nil {
		t.Fatal(err)
	}
	if vm.Users.State != OK || vm.Users.Value[0].Name != "root" || vm.Info.State != OK || vm.Info.Value.AgentVersion != "9.0" || vm.FileSystems.State != OK {
		t.Errorf("vm = %+v %+v %+v", vm.FileSystems, vm.Users, vm.Info)
	}
}

func TestAForbiddenSubresourceIsRefusedAndTheOthersStillRead(t *testing.T) {
	vm, _, err := readWith(t, map[string]func(http.ResponseWriter){
		base + "filesystemlist": status(403, "Forbidden", "forbidden"),
		base + "userlist":       ok(`{"items":[]}`),
	}, FileSystems|Users)
	if err != nil {
		t.Fatal(err)
	}
	if vm.FileSystems.State != Refused || vm.FileSystems.Reason == "" {
		t.Errorf("file systems = %+v, want refused with a reason", vm.FileSystems)
	}
	if vm.Users.State != OK {
		t.Errorf("users = %+v, want ok", vm.Users)
	}
}

func TestNoConnectedAgentIsNotConnectedNotAFailure(t *testing.T) {
	vm, _, err := readWith(t, map[string]func(http.ResponseWriter){
		base + "guestosinfo": status(409, "Conflict", "Operation cannot be fulfilled on virtualmachineinstance web1: VMI does not have guest agent connected"),
	}, OSInfo)
	if err != nil {
		t.Fatal(err)
	}
	if vm.Info.State != NotConnected {
		t.Errorf("state = %q, want not_connected", vm.Info.State)
	}
}

func TestAnyOtherFailureIsFailedWithItsReason(t *testing.T) {
	vm, _, err := readWith(t, map[string]func(http.ResponseWriter){
		base + "userlist": status(500, "InternalError", "agent timed out"),
	}, Users)
	if err != nil {
		t.Fatal(err)
	}
	if vm.Users.State != Failed || !strings.Contains(vm.Users.Reason, "agent timed out") {
		t.Errorf("users = %+v", vm.Users)
	}
}

func TestANameThatIsNotAKubernetesNameNeverReachesTheServer(t *testing.T) {
	for _, c := range [][2]string{{"shop/../kube-system", "web1"}, {"shop", "web1/../../x"}, {"shop", "web1?x=1"}, {"", "web1"}, {"shop", ""}, {"Shop", "web1"}} {
		rec := &recorder{}
		srv := httptest.NewServer(rec.handler(nil))
		_, err := Reader{}.Read(context.Background(), &rest.Config{Host: srv.URL}, c[0], c[1], FileSystems)
		srv.Close()
		if err == nil {
			t.Errorf("%q/%q: want an error", c[0], c[1])
		}
		if len(rec.calls) != 0 {
			t.Errorf("%q/%q: the server was called: %v", c[0], c[1], rec.calls)
		}
	}
}

func TestSetOfFindsAVMAndIsSafeOnNil(t *testing.T) {
	var nilSet *Set
	if nilSet.Of("a", "b") != nil {
		t.Error("a nil set holds nothing")
	}
	vm := &VM{}
	s := &Set{VMs: map[string]*VM{"shop/web1": vm}}
	if s.Of("shop", "web1") != vm || s.Of("shop", "web2") != nil {
		t.Error("Of must find only the named VM")
	}
}

func TestARecordedBundleGivesEachVMItsPartsAndLeavesUnrecordedPartsUnread(t *testing.T) {
	set := FromRecorded(map[string]json.RawMessage{
		"shop/web1/filesystemlist": json.RawMessage(`{"items":[{"diskName":"vda1","mountPoint":"/","fileSystemType":"xfs","usedBytes":1,"totalBytes":2}]}`),
		"shop/web1/guestosinfo":    json.RawMessage(`{"guestAgentVersion":"9.0","hostname":"web1"}`),
		"shop/web2/userlist":       json.RawMessage(`not json`),
	})
	web1 := set.Of("shop", "web1")
	if web1 == nil || web1.FileSystems == nil || web1.FileSystems.State != OK || len(web1.FileSystems.Value) != 1 {
		t.Fatalf("web1 = %+v", web1)
	}
	if web1.Info == nil || web1.Info.Value.AgentVersion != "9.0" {
		t.Errorf("web1 info = %+v", web1.Info)
	}
	if web1.Users != nil {
		t.Errorf("web1 has no recorded userlist but Users = %+v", web1.Users)
	}
	web2 := set.Of("shop", "web2")
	if web2 == nil || web2.Users == nil || web2.Users.State != Failed || web2.Users.Reason == "" {
		t.Errorf("web2 users = %+v, want failed with a reason", web2)
	}
	if set.Loading {
		t.Error("a recorded set is not loading")
	}
}

func TestAnEmptyRecordedBundleIsAnEmptySet(t *testing.T) {
	if s := FromRecorded(nil); s == nil || len(s.VMs) != 0 {
		t.Errorf("set = %+v", s)
	}
}

func TestOnlyKubeVirtsConflictAboutNoAgentIsNotConnected(t *testing.T) {
	// KubeVirt's source (pkg/virt-api/rest/subresource.go, v1.6.0) answers 409 Conflict with this message.
	// A timeout talking to an agent that is connected, or another conflict, is a failure.
	for name, answer := range map[string]func(http.ResponseWriter){
		"an agent command that timed out":   status(500, "InternalError", "guest agent command timed out"),
		"a timeout with a conflict status":  status(409, "Conflict", "guest agent did not answer in time"),
		"the right words with a 500 status": status(500, "InternalError", "VMI does not have guest agent connected"),
		"another conflict":                  status(409, "Conflict", "VMI is not running"),
	} {
		vm, _, err := readWith(t, map[string]func(http.ResponseWriter){base + "userlist": answer}, Users)
		if err != nil {
			t.Fatal(err)
		}
		if vm.Users.State != Failed || vm.Users.Reason == "" {
			t.Errorf("%s: users = %+v, want failed with a reason", name, vm.Users)
		}
	}
}
