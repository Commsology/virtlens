package httpapi

import (
	"errors"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/neil1taylor/virtlens/internal/guest"
	"github.com/neil1taylor/virtlens/internal/snapcache"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

// guestSource reads the guest agent of one VM for a request: with the caller's
// own credentials on a cluster, from the recorded answers in demo mode.
type guestSource func(r *http.Request, snap *snapshot.Snapshot, ns, name string) (*guest.VM, error)

// Part states of the guest answer.
const (
	guestOK      = "ok"
	guestNotRead = "not_read"
)

type guestPartJSON struct {
	// State is ok, not_read, not_connected, refused or failed.
	State  string `json:"state"`
	Reason string `json:"reason,omitempty"`
}

type guestOSJSON struct {
	Name          string `json:"name,omitempty"`
	PrettyName    string `json:"prettyName,omitempty"`
	Version       string `json:"version,omitempty"`
	VersionID     string `json:"versionId,omitempty"`
	KernelRelease string `json:"kernelRelease,omitempty"`
	KernelVersion string `json:"kernelVersion,omitempty"`
	Machine       string `json:"machine,omitempty"`
	ID            string `json:"id,omitempty"`
}

type guestInfoJSON struct {
	guestPartJSON
	AgentVersion string      `json:"agentVersion,omitempty"`
	Hostname     string      `json:"hostname,omitempty"`
	Timezone     string      `json:"timezone,omitempty"`
	OS           guestOSJSON `json:"os"`
}

type guestUserJSON struct {
	Name   string `json:"name"`
	Domain string `json:"domain,omitempty"`
	// LoginTime is RFC 3339 in UTC; null when the agent gave none.
	LoginTime *string `json:"loginTime"`
}

type guestUsersJSON struct {
	guestPartJSON
	Items []guestUserJSON `json:"items"`
}

type guestFSItemJSON struct {
	MountPoint    *string  `json:"mountPoint"`
	FsType        *string  `json:"fsType"`
	DiskName      *string  `json:"diskName"`
	CapacityBytes *int64   `json:"capacityBytes"`
	UsedBytes     *int64   `json:"usedBytes"`
	FreeBytes     *int64   `json:"freeBytes"`
	FreePercent   *float64 `json:"freePercent"`
	// SizeNote says why the capacity is not known; null when it is.
	SizeNote *string `json:"sizeNote"`
}

type guestFSJSON struct {
	guestPartJSON
	// Source is "guest agent" or "metrics" when there are file systems to show, else null.
	Source *string           `json:"source"`
	Items  []guestFSItemJSON `json:"items"`
}

type vmGuestJSON struct {
	// State is ok, not_running or not_connected. The second and third mean the
	// guest agent was not asked, and Reason says why.
	State       string         `json:"state"`
	Reason      string         `json:"reason,omitempty"`
	Info        guestInfoJSON  `json:"info"`
	Users       guestUsersJSON `json:"users"`
	FileSystems guestFSJSON    `json:"fileSystems"`
}

func notRead(reason string) guestPartJSON { return guestPartJSON{State: guestNotRead, Reason: reason} }

// vmGuest serves what one VM's guest agent reports: file systems, users and OS
// information. The guest agent is asked with the caller's own token and only for
// a VM the caller can read (any other is a plain 404, so the cluster is never
// asked about it), a VM that is running with a connected agent. A part that was
// refused or failed says so with its reason; none is shown as empty.
func vmGuest(src source, failed func(http.ResponseWriter, *http.Request, error), get guestSource) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		snap, err := src(r)
		if err != nil {
			failed(w, r, err)
			return
		}
		ns, name := r.PathValue("ns"), r.PathValue("name")
		if snap.VM(ns, name) == nil {
			writeError(w, http.StatusNotFound, "No such VM.")
			return
		}
		out := vmGuestJSON{State: guestOK,
			Users:       guestUsersJSON{Items: []guestUserJSON{}},
			FileSystems: guestFSJSON{Items: []guestFSItemJSON{}}}
		if state, reason := tables.GuestUnreadable(snap, ns, name); state != "" {
			out.State, out.Reason = state, reason
			out.Info.guestPartJSON, out.Users.guestPartJSON, out.FileSystems.guestPartJSON = notRead(reason), notRead(reason), notRead(reason)
			writeJSON(w, out)
			return
		}
		vm, err := get(r, snap, ns, name)
		switch {
		case errors.Is(err, snapcache.ErrSessionEnded):
			failed(w, r, err)
			return
		case err != nil || vm == nil:
			writeError(w, http.StatusBadGateway, "VirtLens could not ask the guest agent just now. Try again in a moment.")
			return
		}
		fillInfo(&out.Info, vm.Info)
		fillUsers(&out.Users, vm.Users)
		fillFileSystems(&out.FileSystems, snap, ns, name, vm)
		writeJSON(w, out)
	}
}

func fillInfo(out *guestInfoJSON, in *guest.Read[guest.Info]) {
	if in == nil {
		out.guestPartJSON = notRead("The guest information was not read.")
		return
	}
	out.State, out.Reason = string(in.State), in.Reason
	if in.State != guest.OK {
		return
	}
	v := in.Value
	out.AgentVersion, out.Hostname, out.Timezone = v.AgentVersion, v.Hostname, v.Timezone
	out.OS = guestOSJSON{Name: v.Name, PrettyName: v.PrettyName, Version: v.Version, VersionID: v.VersionID,
		KernelRelease: v.KernelRelease, KernelVersion: v.KernelVersion, Machine: v.Machine, ID: v.ID}
}

func fillUsers(out *guestUsersJSON, in *guest.Read[[]guest.User]) {
	if in == nil {
		out.guestPartJSON = notRead("The logged-in users were not read.")
		return
	}
	out.State, out.Reason = string(in.State), in.Reason
	if in.State != guest.OK {
		return
	}
	for _, u := range in.Value {
		item := guestUserJSON{Name: u.Name, Domain: u.Domain}
		if u.LoginTime != nil {
			t := time.Unix(int64(*u.LoginTime), 0).UTC().Format(time.RFC3339)
			item.LoginTime = &t
		}
		out.Items = append(out.Items, item)
	}
	sort.SliceStable(out.Items, func(i, j int) bool { return out.Items[i].Name < out.Items[j].Name })
}

// fillFileSystems takes the rows the Guest file systems table would show for
// this VM, so the page and the table can never disagree: the agent's list, else
// the metrics, with the note that says which and why.
func fillFileSystems(out *guestFSJSON, snap *snapshot.Snapshot, ns, name string, vm *guest.VM) {
	out.State = guestNotRead
	if vm.FileSystems != nil {
		out.State = string(vm.FileSystems.State)
	}
	view := snap.WithGuest(&guest.Set{VMs: map[string]*guest.VM{ns + "/" + name: vm}})
	for _, row := range tables.VMPartitions(view, ns, name) {
		note, _ := row.Cells["note"].(string)
		if note = strings.TrimSpace(strings.TrimSuffix(note, tables.NoSizeNote)); note != "" && out.Reason == "" {
			out.Reason = note
		}
		if row.Cells["mountPoint"] == nil && row.Cells["source"] == nil {
			continue
		}
		if src, _ := row.Cells["source"].(string); src != "" && out.Source == nil {
			s := map[string]string{"Guest agent": "guest agent", "Metrics": "metrics"}[src]
			out.Source = &s
		}
		var sizeNote *string
		if row.Cells["capacity"] == nil {
			n := tables.NoSizeNote
			sizeNote = &n
		}
		out.Items = append(out.Items, guestFSItemJSON{
			MountPoint: strPtr(row.Cells["mountPoint"]), FsType: strPtr(row.Cells["fsType"]), DiskName: strPtr(row.Cells["diskName"]),
			CapacityBytes: intPtr(row.Cells["capacity"]), UsedBytes: intPtr(row.Cells["used"]), FreeBytes: intPtr(row.Cells["free"]),
			FreePercent: percentPtr(row.Cells["freePct"]), SizeNote: sizeNote,
		})
	}
}

func strPtr(c any) *string {
	if s, ok := c.(string); ok {
		return &s
	}
	return nil
}

func intPtr(c any) *int64 {
	if n, ok := c.(int64); ok {
		return &n
	}
	return nil
}

func percentPtr(c any) *float64 {
	if n, ok := c.(int64); ok {
		p := float64(n) / 100
		return &p
	}
	return nil
}
