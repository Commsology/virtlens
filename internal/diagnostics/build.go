package diagnostics

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/health"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

// excluded is said in the manifest and the README.
var excluded = []string{
	"Secrets",
	"ConfigMap and Secret data",
	"cloud-init and sysprep content (the volume is listed; what it holds is not)",
	"the environment of any container",
	"access credentials and the names of the Secrets that hold cloud-init",
	"annotations on every object (labels are kept)",
	"the user name and password in a web address",
	"the user names a guest agent reports",
	"your token or any other credential",
}

// noCluster is why a server on demo or recorded data has no logs.
const noCluster = "this server has no cluster to read logs from (it was started on demo or recorded data)"

// maxLogs is the most logs one bundle reads: a VM has one launcher pod, two
// while it migrates, and a node one virt-handler.
const maxLogs = 4

// Exists says whether the snapshot holds the subject.
func Exists(s *snapshot.Snapshot, sub Subject) bool {
	switch sub.Kind {
	case VM:
		return s.VM(sub.Namespace, sub.Name) != nil
	case Node:
		return nodeOf(s, sub.Name) != nil
	}
	return false
}

func nodeOf(s *snapshot.Snapshot, name string) snapshot.Object {
	for _, n := range s.Nodes() {
		if n.Str("metadata", "name") == name {
			return n
		}
	}
	return nil
}

// FileName is the name the download is saved under: virtlens-diagnostics, the
// kind, the object, the cluster and the minute (UTC). Every part is cleaned and
// short, so the name is safe on any file system.
func FileName(s Subject, cluster string, at time.Time) string {
	parts := []string{"virtlens-diagnostics", string(s.Kind)}
	for _, p := range []string{s.Namespace, s.Name, cluster} {
		if p != "" {
			parts = append(parts, clean(p, 18))
		}
	}
	parts = append(parts, at.UTC().Format("20060102-1504"))
	return strings.Join(parts, "-") + ".tar.gz"
}

// Build writes the bundle to w as a gzipped tar, one file at a time. It returns
// ErrNoSuchObject, with nothing written, when the snapshot does not hold the
// subject. Any other error is a failure to write, or the context ending; the
// archive is then cut short and has no manifest.
func Build(ctx context.Context, w io.Writer, in Input) error {
	if !Exists(in.Snapshot, in.Subject) {
		return ErrNoSuchObject
	}
	if in.Limits == (Limits{}) {
		in.Limits = DefaultLimits()
	}
	a := newArchive(w, strings.TrimSuffix(FileName(in.Subject, in.Cluster, in.At), ".tar.gz"), in.At, in.Limits)
	b := &builder{a: a, in: in, snap: in.Snapshot}
	var err error
	switch in.Subject.Kind {
	case VM:
		err = b.vm(ctx)
	case Node:
		err = b.node(ctx)
	}
	if err == nil {
		err = b.finish(ctx)
	}
	if err != nil {
		return err
	}
	return a.close()
}

type builder struct {
	a    *archive
	in   Input
	snap *snapshot.Snapshot
}

// readable says whether the snapshot could read the kind in the namespace (empty
// for a kind with no namespace), and if not, why in a sentence.
func (b *builder) readable(resource, ns string) (bool, string) {
	s := b.snap
	switch {
	case s.IsMissing(resource):
		return false, "this cluster does not serve " + resource
	case s.IsUnread(resource):
		return false, "the recording this was made from never read " + resource
	}
	for _, r := range s.Scope.Refusals {
		if r.Resource == resource && (r.Namespace == "" || r.Namespace == ns) {
			where := ""
			if r.Namespace != "" {
				where = " in namespace " + r.Namespace
			}
			if r.Capped > 0 {
				return false, r.Why + ", so none are shown; " + r.Role
			}
			why := "your rights do not allow listing " + resource + where
			if r.Role != "" {
				why += "; " + r.Role
			}
			return false, why
		}
	}
	return true, ""
}

func objects(objs []snapshot.Object) []any {
	out := make([]any, len(objs))
	for i, o := range objs {
		out[i] = tidy(map[string]any(fixtures.WithoutContent(o)))
	}
	return out
}

// list writes the objects of a kind, or lists the part as not known.
func (b *builder) list(ctx context.Context, rel, what, resource, ns string, objs []snapshot.Object) error {
	if ok, why := b.readable(resource, ns); !ok {
		b.a.notKnown(b.a.fixed(rel), what, why)
		return nil
	}
	return b.a.list(ctx, b.a.fixed(rel), what, objects(objs), "")
}

// one writes one object, or lists the part as not known: for the reason its
// kind could not be read, else absent.
func (b *builder) one(ctx context.Context, rel, what, resource, ns string, o snapshot.Object, absent string) error {
	if ok, why := b.readable(resource, ns); !ok {
		b.a.notKnown(b.a.fixed(rel), what, why)
		return nil
	}
	if o == nil {
		b.a.notKnown(b.a.fixed(rel), what, absent)
		return nil
	}
	return b.a.object(ctx, b.a.fixed(rel), what, tidy(map[string]any(fixtures.WithoutContent(o))))
}

type findingOut struct {
	ID         string `json:"id"`
	Check      string `json:"check"`
	Severity   string `json:"severity"`
	Kind       string `json:"kind"`
	Namespace  string `json:"namespace,omitempty"`
	Object     string `json:"object,omitempty"`
	ObjectKind string `json:"objectKind"`
	// Related lists only the subject of the bundle; OtherRelated counts the rest,
	// which are not named, because the bundle is about one object.
	Related      []string `json:"related"`
	OtherRelated int      `json:"otherRelated"`
	Message      string   `json:"message"`
	Impact       string   `json:"impact"`
	Fix          string   `json:"fix"`
}

func findingsOf(fs []health.Finding, subject health.ObjectRef) []findingOut {
	out := []findingOut{}
	for _, f := range fs {
		o := findingOut{ID: f.ID(), Check: f.CheckID, Severity: string(f.Severity), Kind: f.Kind, Namespace: f.Object.Namespace, Object: f.Object.Name,
			ObjectKind: f.Object.Kind, Related: []string{}, Message: f.Message, Impact: f.Impact, Fix: f.Fix}
		var others []health.ObjectRef
		for _, r := range f.Related {
			if r == subject {
				o.Related = append(o.Related, strings.TrimPrefix(r.Namespace+"/"+r.Name, "/"))
			} else {
				o.OtherRelated++
				others = append(others, r)
			}
		}
		o.Message, o.Impact, o.Fix = withoutUserinfo(hide(o.Message, others, subject)), withoutUserinfo(hide(o.Impact, others, subject)), withoutUserinfo(hide(o.Fix, others, subject))
		out = append(out, o)
	}
	return out
}

// hide takes the names of the other objects a finding is about out of its text:
// the bundle is about one object, and a finding about a set of VMs names them all.
func hide(text string, others []health.ObjectRef, subject health.ObjectRef) string {
	const gone = "[another object]"
	for _, r := range others {
		if r.Namespace != "" {
			text = strings.ReplaceAll(text, r.Namespace+"/"+r.Name, gone)
		}
	}
	for _, r := range others {
		if r.Name != "" && r.Name != subject.Name {
			text = replaceWord(text, r.Name, gone)
		}
	}
	return text
}

// replaceWord replaces name where it stands as a whole name: not inside a longer
// name, though a full stop after it that ends a sentence still counts.
func replaceWord(text, name, with string) string {
	var out strings.Builder
	for {
		i := strings.Index(text, name)
		if i < 0 {
			break
		}
		end := i + len(name)
		before := i == 0 || !isNameChar(text[i-1], true)
		after := end == len(text) || !isNameChar(text[end], false) && (text[end] != '.' || end+1 >= len(text) || !isNameChar(text[end+1], false))
		if before && after {
			out.WriteString(text[:i] + with)
		} else {
			out.WriteString(text[:end])
		}
		text = text[end:]
	}
	return out.String() + text
}

func isNameChar(c byte, dotCounts bool) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_' || c == '.' && dotCounts
}

// eventRows are the rows of the events table the keep function accepts, as the
// table gives them.
func (b *builder) eventRows(keep func(map[string]tables.Cell) bool) []any {
	t, ok := tables.Get("events")
	if !ok {
		return []any{}
	}
	out := []any{}
	for _, r := range t.Rows(b.snap) {
		if keep(r.Cells) {
			out = append(out, tidy(map[string]any(r.Cells)))
		}
	}
	return out
}

func str(c tables.Cell) string { s, _ := c.(string); return s }

// log reads the end of one container's log and writes it, or lists the part as
// not known with the reason.
func (b *builder) log(ctx context.Context, rel, ns, pod, container string) error {
	if b.in.Logs == nil {
		b.a.notKnown(rel, "log of "+pod, noCluster)
		return nil
	}
	if why := b.a.full(); why != "" {
		b.a.notKnown(rel, "log of "+pod, why)
		return nil
	}
	what := "last " + fmt.Sprint(b.a.lim.LogLines) + " lines of the log of " + pod
	rc, err := b.in.Logs(ctx, ns, pod, container, b.a.lim.LogLines)
	if err != nil {
		if cerr := ctx.Err(); cerr != nil {
			return cerr
		}
		b.a.notKnown(rel, what, logRefusal(err, ns))
		return nil
	}
	defer func() { _ = rc.Close() }()
	t, err := readTail(rc, b.a.lim.LogLines, b.a.room())
	if cerr := ctx.Err(); cerr != nil {
		return cerr
	}
	var notes []string
	if t.byteCut {
		notes = append(notes, fmt.Sprintf("the log was cut to the limit of %d bytes for one file; its end is kept", b.a.room()))
	}
	if t.lineCut {
		notes = append(notes, fmt.Sprintf("a line longer than %d bytes was cut", maxLine))
	}
	if err != nil {
		notes = append(notes, "reading stopped early: "+plain(err))
	}
	if err != nil && len(t.body) == 0 {
		b.a.notKnown(rel, what, strings.Join(notes, "; "))
		return nil
	}
	state := StateIncluded
	if len(notes) > 0 {
		state = StatePartial
	}
	return b.a.put(ctx, rel, what, t.body, state, strings.Join(notes, "; "))
}
