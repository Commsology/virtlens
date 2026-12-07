// Package guest reads what the guest agent of a running VM reports (its file
// systems, logged-in users and operating system) through the KubeVirt
// subresources of the VM's instance, with one user's own credentials, and holds
// the answers next to an inventory snapshot. Every call is a GET.
package guest

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/util/validation"
	"k8s.io/client-go/discovery"
	"k8s.io/client-go/rest"
)

// State says how a read of one subresource ended.
type State string

// States of a read.
const (
	// OK: the agent answered.
	OK State = "ok"
	// NotConnected: the cluster says the VM has no connected guest agent.
	NotConnected State = "not_connected"
	// Refused: the cluster refused this user the subresource.
	Refused State = "refused"
	// Failed: any other failure, with the reason.
	Failed State = "failed"
)

// FileSystem is one file system the guest agent lists. A size the agent did not
// report is nil, never 0.
type FileSystem struct {
	Disk       string
	MountPoint string
	Type       string
	Total      *int64
	Used       *int64
}

// User is one user logged in to the guest.
type User struct {
	Name   string
	Domain string
	// LoginTime is seconds since the Unix epoch; nil when the agent gave none.
	LoginTime *float64
}

// Info is what the agent says about the guest as a whole.
type Info struct {
	AgentVersion  string
	Hostname      string
	Timezone      string
	Name          string
	PrettyName    string
	Version       string
	VersionID     string
	KernelRelease string
	KernelVersion string
	Machine       string
	ID            string
}

// Read is the outcome of reading one subresource.
type Read[T any] struct {
	State  State
	Reason string
	Value  T
}

// VM is everything read about one VM's guest. A part not read is nil.
type VM struct {
	FileSystems *Read[[]FileSystem]
	Users       *Read[[]User]
	Info        *Read[Info]
}

// Set is the guest data of one user's view: by "<namespace>/<name>".
type Set struct {
	// Loading says the read has not finished: the set knows nothing yet.
	Loading bool
	// Reason says why the set is empty when it is not Loading and holds no VM.
	Reason string
	VMs    map[string]*VM
}

// Of returns the guest data of a VM, nil when it was not read.
func (s *Set) Of(namespace, name string) *VM {
	if s == nil {
		return nil
	}
	return s.VMs[namespace+"/"+name]
}

// Part names one of the three subresources.
type Part int

// The subresources.
const (
	FileSystems Part = 1 << iota
	Users
	OSInfo
)

// Reader reads guest data. It holds no credentials.
type Reader struct{}

const subresourcePath = "/apis/subresources.kubevirt.io/v1/namespaces/%s/virtualmachineinstances/%s/%s"

// Read reads the parts of one VM's guest with cfg's credentials. The namespace
// and name are validated as Kubernetes names before they reach a path. A
// subresource that cannot be read is a state on its part, not an error; the
// error is for a call that could not be made at all.
func (Reader) Read(ctx context.Context, cfg *rest.Config, namespace, name string, parts Part) (*VM, error) {
	if errs := validation.IsDNS1123Label(namespace); len(errs) > 0 {
		return nil, fmt.Errorf("%q is not a namespace name", namespace)
	}
	if errs := validation.IsDNS1123Subdomain(name); len(errs) > 0 {
		return nil, fmt.Errorf("%q is not a VM name", name)
	}
	disc, err := discovery.NewDiscoveryClientForConfig(cfg)
	if err != nil {
		return nil, err
	}
	get := func(sub string) ([]byte, error) {
		return disc.RESTClient().Get().AbsPath(fmt.Sprintf(subresourcePath, namespace, name, sub)).Do(ctx).Raw()
	}
	vm := &VM{}
	if parts&FileSystems != 0 {
		vm.FileSystems = readPart(get, "filesystemlist", parseFileSystems)
	}
	if parts&Users != 0 {
		vm.Users = readPart(get, "userlist", parseUsers)
	}
	if parts&OSInfo != 0 {
		vm.Info = readPart(get, "guestosinfo", parseInfo)
	}
	return vm, nil
}

func readPart[T any](get func(string) ([]byte, error), sub string, parse func([]byte) (T, error)) *Read[T] {
	raw, err := get(sub)
	if err != nil {
		state, why := classify(sub, raw, err)
		return &Read[T]{State: state, Reason: why}
	}
	return parsedPart(sub, raw, parse)
}

// noAgentMessage is KubeVirt's text for an instance with no connected agent
// (pkg/virt-api/rest/subresource.go, vmiGuestAgentErr, v1.6.0).
const noAgentMessage = "VMI does not have guest agent connected"

// classify turns a failed call into a state. KubeVirt answers an instance with no
// connected agent with 409 Conflict and noAgentMessage (cited from its source,
// not seen on the lab, whose bundle holds no subresource answer). Both must
// match: a timeout of a command to an agent that is connected is a failure.
func classify(sub string, body []byte, err error) (State, string) {
	// With no decoder the client keeps the cluster's Status in the body, not in err.
	why := err.Error()
	var st struct {
		Message string `json:"message"`
	}
	if json.Unmarshal(body, &st) == nil && st.Message != "" {
		why = st.Message
	}
	switch {
	case apierrors.IsForbidden(err) || apierrors.IsUnauthorized(err):
		return Refused, "your rights do not allow reading virtualmachineinstances/" + sub + " (subresources.kubevirt.io, verb get)"
	case apierrors.IsConflict(err) && strings.Contains(why, noAgentMessage):
		return NotConnected, why
	}
	return Failed, why
}

type fsJSON struct {
	DiskName       string `json:"diskName"`
	MountPoint     string `json:"mountPoint"`
	FileSystemType string `json:"fileSystemType"`
	UsedBytes      int64  `json:"usedBytes"`
	TotalBytes     int64  `json:"totalBytes"`
}

func parseFileSystems(raw []byte) ([]FileSystem, error) {
	var in struct {
		Items []fsJSON `json:"items"`
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		return nil, err
	}
	out := make([]FileSystem, 0, len(in.Items))
	for _, f := range in.Items {
		fs := FileSystem{Disk: f.DiskName, MountPoint: f.MountPoint, Type: f.FileSystemType}
		// The agent's answer is unsigned and 0 when it could not read a size.
		if f.TotalBytes > 0 {
			total, used := f.TotalBytes, f.UsedBytes
			fs.Total, fs.Used = &total, &used
		}
		out = append(out, fs)
	}
	return out, nil
}

func parseUsers(raw []byte) ([]User, error) {
	var in struct {
		Items []struct {
			UserName  string   `json:"userName"`
			Domain    string   `json:"domain"`
			LoginTime *float64 `json:"loginTime"`
		} `json:"items"`
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		return nil, err
	}
	out := make([]User, 0, len(in.Items))
	for _, u := range in.Items {
		out = append(out, User{Name: u.UserName, Domain: u.Domain, LoginTime: u.LoginTime})
	}
	return out, nil
}

func parseInfo(raw []byte) (Info, error) {
	var in struct {
		GuestAgentVersion string `json:"guestAgentVersion"`
		Hostname          string `json:"hostname"`
		Timezone          string `json:"timezone"`
		OS                struct {
			Name          string `json:"name"`
			PrettyName    string `json:"prettyName"`
			Version       string `json:"version"`
			VersionID     string `json:"versionId"`
			KernelRelease string `json:"kernelRelease"`
			KernelVersion string `json:"kernelVersion"`
			Machine       string `json:"machine"`
			ID            string `json:"id"`
		} `json:"os"`
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		return Info{}, err
	}
	o := in.OS
	return Info{AgentVersion: in.GuestAgentVersion, Hostname: in.Hostname, Timezone: in.Timezone, Name: o.Name, PrettyName: o.PrettyName,
		Version: o.Version, VersionID: o.VersionID, KernelRelease: o.KernelRelease, KernelVersion: o.KernelVersion, Machine: o.Machine, ID: o.ID}, nil
}

// FromRecorded builds a set from the subresource answers of a fixture bundle,
// keyed "<namespace>/<vm>/<subresource>" (filesystemlist, userlist, guestosinfo).
// A VM with an answer for a part has that part read OK; one whose answer cannot
// be read has it Failed. A part with no answer is not read (nil).
func FromRecorded(raw map[string]json.RawMessage) *Set {
	set := &Set{VMs: map[string]*VM{}}
	for key, body := range raw {
		i := strings.LastIndex(key, "/")
		if i < 0 {
			continue
		}
		id, sub := key[:i], key[i+1:]
		vm := set.VMs[id]
		if vm == nil {
			vm = &VM{}
			set.VMs[id] = vm
		}
		switch sub {
		case "filesystemlist":
			vm.FileSystems = parsedPart(sub, body, parseFileSystems)
		case "userlist":
			vm.Users = parsedPart(sub, body, parseUsers)
		case "guestosinfo":
			vm.Info = parsedPart(sub, body, parseInfo)
		}
	}
	return set
}

func parsedPart[T any](sub string, body []byte, parse func([]byte) (T, error)) *Read[T] {
	v, err := parse(body)
	if err != nil {
		return &Read[T]{State: Failed, Reason: sub + " gave an answer VirtLens could not read: " + err.Error()}
	}
	return &Read[T]{State: OK, Value: v}
}
