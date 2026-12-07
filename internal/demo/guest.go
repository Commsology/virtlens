package demo

import (
	"encoding/json"
	"hash/fnv"
	"strings"

	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

const (
	mib = int64(1) << 20
	gib = int64(1) << 30
)

// guestAnswers writes what the guest agent of every running instance with a
// connected agent says: its file systems, its users and its OS. A VM whose agent
// is not connected has no answer, as on a cluster. Sizes come from a hash of the
// VM's name, so the same demo has the same figures and no random number is used.
func guestAnswers(lists []fixtures.List) map[string]json.RawMessage {
	out := map[string]json.RawMessage{}
	for _, l := range lists {
		if l.Resource != "virtualmachineinstances" {
			continue
		}
		for _, vmi := range l.Items {
			if !agentConnected(vmi) {
				continue
			}
			ns, name := vmi.Str("metadata", "namespace"), vmi.Str("metadata", "name")
			pretty := vmi.Str("status", "guestOSInfo", "prettyName")
			id := ns + "/" + name + "/"
			out[id+"filesystemlist"] = encode(fileSystemsOf(ns, name, pretty))
			out[id+"userlist"] = encode(usersOf(name, pretty))
			out[id+"guestosinfo"] = encode(osInfoOf(name, pretty))
		}
	}
	return out
}

func agentConnected(vmi snapshot.Object) bool {
	for _, c := range vmi.List("status", "conditions") {
		if c.Str("type") == "AgentConnected" && c.Str("status") == "True" {
			return true
		}
	}
	return false
}

func encode(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err) // the generator builds only JSON-encodable values
	}
	return b
}

// pct is a number from 20 to 79, the same for the same name and salt.
func pct(name, salt string) int64 {
	h := fnv.New32a()
	_, _ = h.Write([]byte(name + "/" + salt))
	return 20 + int64(h.Sum32()%60)
}

func isWindows(pretty string) bool { return strings.HasPrefix(pretty, "Windows") }

type fsAnswer struct {
	DiskName       string `json:"diskName"`
	MountPoint     string `json:"mountPoint"`
	FileSystemType string `json:"fileSystemType"`
	UsedBytes      int64  `json:"usedBytes"`
	TotalBytes     int64  `json:"totalBytes"`
}

func fileSystemsOf(ns, name, pretty string) map[string]any {
	fs := func(disk, mount, typ string, total int64) fsAnswer {
		return fsAnswer{DiskName: disk, MountPoint: mount, FileSystemType: typ, TotalBytes: total, UsedBytes: total / 100 * pct(name, mount)}
	}
	var items []fsAnswer
	switch {
	case isWindows(pretty):
		items = append(items, fs("C:", `C:\`, "NTFS", 100*gib))
	default:
		root := "xfs"
		if strings.HasPrefix(pretty, "Ubuntu") || strings.HasPrefix(pretty, "Debian") || strings.HasPrefix(pretty, "Alpine") {
			root = "ext4"
		}
		items = append(items, fs("vda4", "/", root, 40*gib), fs("vda3", "/boot", root, 1024*mib))
		if ns == "data" || strings.HasPrefix(name, "db-") {
			items = append(items, fs("vdb", "/var/lib/data", "xfs", 500*gib))
		}
	}
	return map[string]any{"items": items}
}

func usersOf(name, pretty string) map[string]any {
	user, domain := "admin", ""
	if isWindows(pretty) {
		user, domain = "Administrator", strings.ToUpper(name)
	}
	login := float64(base.Unix()) - float64(3600*pct(name, "login"))
	return map[string]any{"items": []map[string]any{{"userName": user, "domain": domain, "loginTime": login}}}
}

func osInfoOf(name, pretty string) map[string]any {
	kernel, agent := "5.14.0-570.12.1.el9_6.x86_64", "9.0.0"
	switch {
	case isWindows(pretty):
		kernel, agent = "10.0.20348", "108.0.2"
	case strings.Contains(pretty, "8.10"):
		kernel = "4.18.0-553.el8_10.x86_64"
	case strings.HasPrefix(pretty, "Ubuntu"):
		kernel = "6.8.0-60-generic"
	case strings.HasPrefix(pretty, "Fedora"):
		kernel = "6.14.0-63.fc42.x86_64"
	case strings.HasPrefix(pretty, "Debian"):
		kernel = "6.1.0-37-amd64"
	case strings.HasPrefix(pretty, "Alpine"):
		kernel = "6.12.31-0-virt"
	}
	return map[string]any{
		"guestAgentVersion": agent, "hostname": name, "timezone": "UTC, 0",
		"os": map[string]any{"prettyName": pretty, "kernelRelease": kernel, "machine": "x86_64"},
	}
}
