// Package fixtures reads, writes, captures and sanitises fixture bundles: the
// sanitised copy of a cluster's objects and metric responses that tests and
// demo mode load in place of a live cluster. The format is in
// docs/data-model.md, "Fixture bundle format".
package fixtures

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/neil1taylor/virtlens/internal/guest"
	"github.com/neil1taylor/virtlens/internal/metrics"
	"github.com/neil1taylor/virtlens/internal/objectgraph"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// BundleVersion is the version of the file layout.
const BundleVersion = 1

// SanitisationVersion is the version of the sanitiser's rules. A bundle made
// by an older version of the rules must be captured again.
const SanitisationVersion = 26

// maxBundleBytes bounds what Read will unpack, so a hostile file cannot fill
// memory. A real bundle of a large cluster is tens of megabytes.
const maxBundleBytes = 1 << 30

// Meta is meta.json.
type Meta struct {
	BundleVersion       int       `json:"bundleVersion"`
	SanitisationVersion int       `json:"sanitisationVersion"` // 0: not sanitised
	ClusterName         string    `json:"clusterName"`
	ClusterVersion      string    `json:"clusterVersion"`
	CapturedAt          time.Time `json:"capturedAt"`
	VirtLensVersion     string    `json:"virtlensVersion"`
	FullRead            bool      `json:"fullRead"`
	Namespaces          []string  `json:"namespaces,omitempty"`
	Missing             []string  `json:"missing,omitempty"`
	// Read lists the kinds the capture listed, including those with no objects, which a bundle holds no
	// file for. A bundle made before this field has none.
	Read     []string           `json:"read,omitempty"`
	Refusals []snapshot.Refusal `json:"refusals,omitempty"`
}

// List is the objects of one kind. Group is empty for the core group. Name is set for a kind that is one named
// object (the monitoring ConfigMap), which has its own list beside the list of the same resource.
type List struct {
	Group, Version, Resource, Name string
	Items                          []snapshot.Object
}

// ID is the kind id used in snapshots: "<plural>.<group>", or the plural alone
// for the core group.
func (l List) ID() string {
	return snapshot.Kind{Group: l.Group, Resource: l.Resource, Name: l.Name}.ID()
}

func (l List) file() string {
	group := l.Group
	if group == "" {
		group = "core"
	}
	resource := l.Resource
	if l.Name != "" {
		resource += "__" + l.Name
	}
	return group + "_" + l.Version + "_" + resource + ".json"
}

// Bundle is a fixture bundle in memory.
type Bundle struct {
	Meta  Meta
	Lists []List // in kind id order
	// Subresources holds raw subresource answers by "<ns>/<vm>/<name>".
	Subresources map[string]json.RawMessage
	// Prometheus holds raw Prometheus API responses by query id, one merged
	// answer per query (see internal/metrics).
	Prometheus map[string]json.RawMessage
}

// Snapshot loads the bundle into a snapshot. Objects are shared with the
// bundle: do not modify them.
func (b *Bundle) Snapshot() *snapshot.Snapshot {
	s := &snapshot.Snapshot{
		TakenAt: b.Meta.CapturedAt,
		Scope:   snapshot.Scope{FullRead: b.Meta.FullRead, Namespaces: b.Meta.Namespaces, Refusals: b.Meta.Refusals},
		Missing: b.Meta.Missing,
		Objects: map[string][]snapshot.Object{},
	}
	for _, l := range b.Lists {
		s.Objects[l.ID()] = l.Items
	}
	s.Unread = b.unread()
	if len(b.Prometheus) > 0 {
		now, usage := map[string]json.RawMessage{}, map[string]json.RawMessage{}
		for id, raw := range b.Prometheus {
			if isUsageID(id) {
				usage[id] = raw
			} else {
				now[id] = raw
			}
		}
		if len(now) > 0 {
			s.Metrics = metrics.FromRecorded(now, b.Meta.CapturedAt)
		}
		if len(usage) > 0 {
			s.Usage = metrics.FromRecorded(usage, b.Meta.CapturedAt)
			s.Usage.WindowDays = usageWindowDays
			if b.Meta.VirtLensVersion == DemoVersion {
				s.Usage.Reason = SampleUsageNote
			}
		}
	}
	if len(b.Subresources) > 0 {
		s.Guest = guest.FromRecorded(b.Subresources)
		s.ObjectGraphs = objectgraph.FromRecorded(b.Subresources)
	}
	return s
}

// DemoVersion is the VirtLens version the demo generator writes in a bundle's metadata. Usage in such a bundle is
// made up, and the snapshot says so.
const DemoVersion = "demo"

// SampleUsageNote is what the snapshot of a demo bundle says of its usage over several days.
const SampleUsageNote = "Sample usage made up by the demo; none of it was read from a cluster."

// usageWindowDays is the window the usage answers a bundle holds (the u1 to u5 queries) look back over.
const usageWindowDays = 7

// isUsageID says a query id is one of the usage queries (u1-cpu-p95 and the others), which are read over several days
// and belong to the snapshot's usage sample, not to its metrics sample.
func isUsageID(id string) bool {
	return len(id) > 2 && id[0] == 'u' && id[1] >= '0' && id[1] <= '9' && id[2] == '-'
}

// unread says which kinds the capture never listed, which a bundle cannot show by the files it holds
// (a list with no objects has no file). A bundle with a read list says so exactly. One made before the
// list existed is read for the Velero kinds and the network policy kinds alone: they came after it, so where OADP
// is installed and no Velero list was kept, the backups were not captured, and a policy kind with no list was not
// captured either; they are not none.
func (b *Bundle) unread() []string {
	if b.Meta.Read != nil {
		read := map[string]bool{}
		for _, id := range b.Meta.Read {
			read[id] = true
		}
		missing := map[string]bool{}
		for _, id := range b.Meta.Missing {
			missing[id] = true
		}
		var out []string
		for _, k := range snapshot.Kinds() {
			if id := k.ID(); !read[id] && !missing[id] {
				out = append(out, id)
			}
		}
		return out
	}
	have := map[string]bool{}
	for _, l := range b.Lists {
		have[l.ID()] = true
	}
	var out []string
	if have[snapshot.ResDPA] && !have[snapshot.ResVeleroBackups] {
		out = append(out, snapshot.ResVeleroBackups, snapshot.ResVeleroSchedules)
	}
	// The network policy kinds came later still: a kind the cluster serves and the bundle holds no list
	// of was not captured. (The cluster not serving one is in Meta.Missing, and says so.)
	missing := map[string]bool{}
	for _, id := range b.Meta.Missing {
		missing[id] = true
	}
	for _, id := range []string{snapshot.ResNetworkPolicies, snapshot.ResMultiNetworkPolicies, snapshot.ResNetworkConfig, snapshot.ResMonitoringConfig} {
		if !have[id] && !missing[id] {
			out = append(out, id)
		}
	}
	return out
}

// FromSnapshot builds an unsanitised bundle from a snapshot. Every kind in the
// snapshot must be registered, because the file name needs its version.
func FromSnapshot(s *snapshot.Snapshot, m Meta) (*Bundle, error) {
	m.BundleVersion = BundleVersion
	m.SanitisationVersion = 0
	m.CapturedAt = s.TakenAt
	m.FullRead = s.Scope.FullRead
	m.Namespaces = s.Scope.Namespaces
	m.Missing = s.Missing
	m.Refusals = s.Scope.Refusals
	b := &Bundle{Meta: m}
	byID := map[string]snapshot.Kind{}
	b.Meta.Read = []string{}
	for _, k := range snapshot.Kinds() {
		byID[k.ID()] = k
		if !s.IsMissing(k.ID()) && !s.IsUnread(k.ID()) {
			b.Meta.Read = append(b.Meta.Read, k.ID())
		}
	}
	sort.Strings(b.Meta.Read)
	for id, items := range s.Objects {
		k, ok := byID[id]
		if !ok {
			return nil, fmt.Errorf("the snapshot holds %s, which is not a registered kind", id)
		}
		b.Lists = append(b.Lists, List{Group: k.Group, Version: k.Version, Resource: k.Resource, Name: k.Name, Items: items})
	}
	sortLists(b.Lists)
	return b, nil
}

func sortLists(ls []List) {
	sort.Slice(ls, func(i, j int) bool { return ls[i].ID() < ls[j].ID() })
}

type listFile struct {
	APIVersion string            `json:"apiVersion"`
	Kind       string            `json:"kind"`
	Items      []snapshot.Object `json:"items"`
}

type entry struct {
	name string
	body []byte
}

// Write writes the bundle as a .tar.gz. The same bundle gives the same bytes:
// entries are sorted and carry no time, owner or mode that varies.
func Write(w io.Writer, b *Bundle) error {
	entries, err := bundleEntries(b)
	if err != nil {
		return err
	}
	zw, err := gzip.NewWriterLevel(w, gzip.BestCompression)
	if err != nil {
		return err
	}
	tw := tar.NewWriter(zw)
	for _, e := range entries {
		hdr := &tar.Header{Name: e.name, Mode: 0o644, Size: int64(len(e.body)), ModTime: time.Unix(0, 0), Typeflag: tar.TypeReg}
		if err := tw.WriteHeader(hdr); err != nil {
			return err
		}
		if _, err := tw.Write(e.body); err != nil {
			return err
		}
	}
	if err := tw.Close(); err != nil {
		return err
	}
	return zw.Close()
}

// bundleEntries are the files Write puts in the archive, by name.
func bundleEntries(b *Bundle) ([]entry, error) {
	meta := b.Meta
	meta.BundleVersion = BundleVersion
	mb, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return nil, err
	}
	entries := []entry{{"meta.json", mb}}
	for _, l := range b.Lists {
		items := l.Items
		if items == nil {
			items = []snapshot.Object{}
		}
		body, err := json.MarshalIndent(listFile{"v1", "List", items}, "", " ")
		if err != nil {
			return nil, err
		}
		entries = append(entries, entry{l.file(), body})
	}
	for id, raw := range b.Prometheus {
		entries = append(entries, entry{"prometheus/" + id + ".json", raw})
	}
	for key, raw := range b.Subresources {
		entries = append(entries, entry{"subresources/" + key + ".json", raw})
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].name < entries[j].name })
	return entries, nil
}

var (
	listName = regexp.MustCompile(`^([a-z0-9][a-z0-9.-]*)_([a-z0-9]+)_([a-z0-9][a-z0-9-]*)(?:__([a-z0-9][a-z0-9.-]*))?\.json$`)
	promName = regexp.MustCompile(`^prometheus/([A-Za-z0-9._-]+)\.json$`)
	subName  = regexp.MustCompile(`^subresources/([A-Za-z0-9.-]+/[A-Za-z0-9.-]+/[A-Za-z0-9._-]+)\.json$`)
)

func plainName(s string) bool { return strings.Trim(s, ".") != "" }

// Read reads a .tar.gz bundle. It refuses a file that holds anything the format
// does not name, so a bundle cannot write or read outside itself.
func Read(r io.Reader) (*Bundle, error) {
	zr, err := gzip.NewReader(r)
	if err != nil {
		return nil, fmt.Errorf("not a fixture bundle: %w", err)
	}
	tr := tar.NewReader(io.LimitReader(zr, maxBundleBytes))
	b := &Bundle{}
	var haveMeta bool
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("not a fixture bundle: %w", err)
		}
		if h.Typeflag == tar.TypeDir {
			continue
		}
		if h.Typeflag != tar.TypeReg {
			return nil, fmt.Errorf("bundle entry %q is not a plain file", h.Name)
		}
		body, err := io.ReadAll(tr)
		if err != nil {
			return nil, fmt.Errorf("reading %s: %w", h.Name, err)
		}
		switch name := h.Name; {
		case name == "meta.json":
			if err := json.Unmarshal(body, &b.Meta); err != nil {
				return nil, fmt.Errorf("meta.json: %w", err)
			}
			haveMeta = true
		case listName.MatchString(name):
			m := listName.FindStringSubmatch(name)
			group := m[1]
			if group == "core" {
				group = ""
			}
			var lf listFile
			if err := json.Unmarshal(body, &lf); err != nil {
				return nil, fmt.Errorf("%s: %w", name, err)
			}
			if len(lf.Items) == 0 {
				lf.Items = nil
			}
			b.Lists = append(b.Lists, List{Group: group, Version: m[2], Resource: m[3], Name: m[4], Items: lf.Items})
		case promName.MatchString(name) && plainName(promName.FindStringSubmatch(name)[1]):
			if b.Prometheus == nil {
				b.Prometheus = map[string]json.RawMessage{}
			}
			b.Prometheus[promName.FindStringSubmatch(name)[1]] = body
		case subName.MatchString(name) && !strings.Contains(name, "/.."):
			if b.Subresources == nil {
				b.Subresources = map[string]json.RawMessage{}
			}
			b.Subresources[subName.FindStringSubmatch(name)[1]] = body
		default:
			return nil, fmt.Errorf("bundle entry %q is not part of the format", name)
		}
	}
	if !haveMeta {
		return nil, errors.New("not a fixture bundle: no meta.json")
	}
	if b.Meta.BundleVersion != BundleVersion {
		return nil, fmt.Errorf("bundle format version %d is not the one this VirtLens reads (%d)", b.Meta.BundleVersion, BundleVersion)
	}
	sortLists(b.Lists)
	return b, nil
}

// ReadFile reads the bundle at path.
func ReadFile(path string) (*Bundle, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return Read(f)
}

// WriteFile writes the bundle to path. It writes a temporary file beside it
// first and renames it, so a failure never leaves half a bundle at path.
func WriteFile(path string, b *Bundle) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".bundle-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	var buf bytes.Buffer
	if err := Write(&buf, b); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(buf.Bytes()); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
