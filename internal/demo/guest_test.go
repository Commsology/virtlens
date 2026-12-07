package demo_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

func agentVMIs(t *testing.T, s *snapshot.Snapshot) map[string]snapshot.Object {
	t.Helper()
	out := map[string]snapshot.Object{}
	for _, v := range s.VMIs() {
		for _, c := range v.List("status", "conditions") {
			if c.Str("type") == "AgentConnected" && c.Str("status") == "True" {
				out[v.Str("metadata", "namespace")+"/"+v.Str("metadata", "name")] = v
			}
		}
	}
	if len(out) == 0 {
		t.Fatal("the demo has no VM with a connected agent")
	}
	return out
}

func TestEveryDemoVMWithAConnectedAgentHasGuestAnswersAndNoOtherVMDoes(t *testing.T) {
	b := demo.Bundle(demo.DefaultSeed)
	connected := agentVMIs(t, b.Snapshot())
	for id := range connected {
		for _, sub := range []string{"filesystemlist", "userlist", "guestosinfo"} {
			if _, ok := b.Subresources[id+"/"+sub]; !ok {
				t.Errorf("%s has no %s answer", id, sub)
			}
		}
	}
	for key := range b.Subresources {
		id := key[:strings.LastIndex(key, "/")]
		if _, ok := connected[id]; !ok {
			t.Errorf("%s has a guest answer but no connected agent", key)
		}
	}
}

func TestDemoGuestAnswersAreConsistentWithTheInstance(t *testing.T) {
	b := demo.Bundle(demo.DefaultSeed)
	snap := b.Snapshot()
	for id, vmi := range agentVMIs(t, snap) {
		var info struct {
			Hostname string `json:"hostname"`
			OS       struct {
				PrettyName string `json:"prettyName"`
			} `json:"os"`
		}
		if err := json.Unmarshal(b.Subresources[id+"/guestosinfo"], &info); err != nil {
			t.Fatal(err)
		}
		if want := vmi.Str("status", "guestOSInfo", "prettyName"); want != "" && info.OS.PrettyName != want {
			t.Errorf("%s: guestosinfo says %q, the instance says %q", id, info.OS.PrettyName, want)
		}
		if info.Hostname == "" {
			t.Errorf("%s: no hostname", id)
		}
	}
}

func TestDemoFileSystemsAreRealisticAndWindowsUsesDriveLetters(t *testing.T) {
	snap := demo.Snapshot()
	win := snap.Guest.Of("dev", "test-win-01")
	if win == nil || win.FileSystems == nil || len(win.FileSystems.Value) == 0 {
		t.Fatalf("test-win-01 has no file systems: %+v", win)
	}
	if f := win.FileSystems.Value[0]; f.MountPoint != `C:\` || f.Type != "NTFS" {
		t.Errorf("the Windows VM's first file system is %+v", f)
	}
	linux := snap.Guest.Of("prod", "web-01")
	if linux == nil || linux.FileSystems == nil || len(linux.FileSystems.Value) < 2 {
		t.Fatalf("web-01 = %+v", linux)
	}
	used := map[int64]bool{}
	for _, f := range linux.FileSystems.Value {
		if f.Total == nil || f.Used == nil || *f.Used > *f.Total || *f.Total <= 0 {
			t.Errorf("file system %+v has impossible sizes", f)
		} else {
			used[*f.Used] = true
		}
	}
	if len(used) < 2 {
		t.Error("every file system has the same used size")
	}
	if u := linux.Users; u == nil || len(u.Value) == 0 {
		t.Errorf("web-01 has no logged-in users: %+v", u)
	}
}
