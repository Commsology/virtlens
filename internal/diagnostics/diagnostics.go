// Package diagnostics builds the diagnostics bundle of one VM or one node: a
// tar.gz of the objects, conditions, events, migrations and findings the
// caller's own snapshot holds, and the end of the launcher or virt-handler log
// when the caller may read it. It never reads a Secret, ConfigMap data,
// cloud-init, sysprep, a pod's environment or a guest's user names, and every
// part it cannot give is listed in the bundle's manifest with the reason.
package diagnostics

import (
	"context"
	"errors"
	"io"
	"time"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// Kind is what a bundle is about.
type Kind string

// The two kinds of bundle.
const (
	VM   Kind = "vm"
	Node Kind = "node"
)

// Subject is the one VM or node a bundle is about. A node has no namespace.
type Subject struct {
	Kind            Kind
	Namespace, Name string
}

// LogSource opens the last lines of one container's log with the caller's own
// credentials. It is a GET and nothing else.
type LogSource func(ctx context.Context, namespace, pod, container string, lines int) (io.ReadCloser, error)

// Limits bound a bundle, so one built from hostile or huge input is safe to
// extract and cheap to serve.
type Limits struct {
	Entries    int   // files in the archive, the manifest included
	EntryBytes int64 // bytes of one file
	TotalBytes int64 // bytes of all files together, before compression
	LogLines   int   // lines kept of each log
}

// DefaultLimits are the limits the server uses.
func DefaultLimits() Limits {
	return Limits{Entries: 100, EntryBytes: 4 << 20, TotalBytes: 32 << 20, LogLines: 1000}
}

// Input is everything one bundle is built from.
type Input struct {
	Snapshot *snapshot.Snapshot
	Subject  Subject
	// Logs is nil when there is no cluster to read logs from (demo and recorded data).
	Logs    LogSource
	At      time.Time
	Version string
	Cluster string
	// Limits is DefaultLimits when zero.
	Limits Limits
}

// ErrNoSuchObject says the snapshot holds no such VM or node. A user who may
// not read it gets the same answer as one for an object that does not exist.
var ErrNoSuchObject = errors.New("no such object")

// States of one part of a bundle.
const (
	StateIncluded = "included"
	StatePartial  = "partial"
	StateNotKnown = "not_known"
)

// Part is one thing the bundle is meant to hold. A part that is not known has
// no file; its Reason says why.
type Part struct {
	Path   string `json:"path"`
	What   string `json:"what"`
	State  string `json:"state"`
	Bytes  int64  `json:"bytes,omitempty"`
	Reason string `json:"reason,omitempty"`
}

// Manifest is manifest.json, the last file of the bundle.
type Manifest struct {
	Format    int    `json:"format"`
	Tool      string `json:"tool"`
	Version   string `json:"version"`
	CreatedAt string `json:"createdAt"`
	Cluster   string `json:"cluster"`
	Subject   struct {
		Kind      Kind   `json:"kind"`
		Namespace string `json:"namespace,omitempty"`
		Name      string `json:"name"`
	} `json:"subject"`
	Scope struct {
		FullRead   bool     `json:"fullRead"`
		Namespaces []string `json:"namespaces,omitempty"`
	} `json:"scope"`
	Excluded []string `json:"excluded"`
	Limits   struct {
		Entries    int   `json:"entries"`
		EntryBytes int64 `json:"entryBytes"`
		TotalBytes int64 `json:"totalBytes"`
		LogLines   int   `json:"logLines"`
	} `json:"limits"`
	Parts []Part `json:"parts"`
}
