package diagnostics_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"path"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/diagnostics"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

// at is the moment every world is taken.
var at = time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)

// Kind ids written out, so a test does not depend on the constants it tests.
const (
	kVMs    = "virtualmachines.kubevirt.io"
	kVMIs   = "virtualmachineinstances.kubevirt.io"
	kNodes  = "nodes"
	kPods   = "pods"
	kPVCs   = "persistentvolumeclaims"
	kDVs    = "datavolumes.cdi.kubevirt.io"
	kVMIMs  = "virtualmachineinstancemigrations.kubevirt.io"
	kEvents = "events"
)

// world is a snapshot written as JSON strings by kind id.
type world struct {
	of      map[string][]string
	refused []snapshot.Refusal
	missing []string
	unread  []string
}

func (w world) snapshot(t *testing.T) *snapshot.Snapshot {
	t.Helper()
	s := &snapshot.Snapshot{
		Scope: snapshot.Scope{FullRead: len(w.refused) == 0, Refusals: w.refused}, Missing: w.missing, Unread: w.unread,
		TakenAt: at, Objects: map[string][]snapshot.Object{},
	}
	for id, items := range w.of {
		for _, raw := range items {
			var o snapshot.Object
			if err := json.Unmarshal([]byte(raw), &o); err != nil {
				t.Fatalf("%s: %v: %s", id, err, raw)
			}
			s.Objects[id] = append(s.Objects[id], o)
		}
	}
	return s
}

const (
	secretUserData = "SECRET-USERDATA-6f1c"
	secretNetData  = "SECRET-NETDATA-92ab"
	secretEnv      = "SECRET-ENV-VALUE-77d0"
	guestUserName  = "guest-login-name-c4d8"
)

// vmJSON is a VM that carries everything a bundle must not.
// esc is s as it goes inside a JSON string.
func esc(s string) string { b, _ := json.Marshal(s); return string(b[1 : len(b)-1]) }

func vmJSON(ns, name string) string {
	ns, name = esc(ns), esc(name)
	return `{"metadata":{"name":"` + name + `","namespace":"` + ns + `","managedFields":[{"manager":"kubectl"}]},
	"spec":{"runStrategy":"Always",
	  "dataVolumeTemplates":[{"metadata":{"name":"` + name + `-root"}}],
	  "template":{"spec":{
	    "accessCredentials":[{"sshPublicKey":{"source":{"secret":{"secretName":"keys"}}}}],
	    "volumes":[
	      {"name":"disk0","dataVolume":{"name":"` + name + `-root"}},
	      {"name":"ci","cloudInitNoCloud":{"userData":"#cloud-config\npassword: ` + secretUserData + `","networkData":"` + secretNetData + `","userDataSecretRef":{"name":"ci-secret"}}},
	      {"name":"sp","sysprep":{"configMap":{"name":"unattend"}}},
	      {"name":"cm","configMap":{"name":"app-config"}}]}}},
	"status":{"printableStatus":"Running","conditions":[{"type":"Ready","status":"True"}]}}`
}

func vmiJSON(ns, name, node string) string {
	ns, name, node = esc(ns), esc(name), esc(node)
	return `{"metadata":{"name":"` + name + `","namespace":"` + ns + `"},
	"spec":{"volumes":[{"name":"ci","cloudInitConfigDrive":{"userData":"` + secretUserData + `"}}]},
	"status":{"phase":"Running","nodeName":"` + node + `","conditions":[{"type":"Ready","status":"True"},{"type":"AgentConnected","status":"True"}]}}`
}

func podJSON(ns, name, node, label string) string {
	ns, name, node = esc(ns), esc(name), esc(node)
	return `{"metadata":{"name":"` + name + `","namespace":"` + ns + `","labels":{"kubevirt.io":"` + label + `"}},
	"spec":{"nodeName":"` + node + `","containers":[{"name":"compute","env":[{"name":"TOKEN","value":"` + secretEnv + `"}]}]},
	"status":{"phase":"Running","conditions":[{"type":"Ready","status":"True"}]}}`
}

func eventJSON(name, ns, kind, obj, typ, reason, msg, host string) string {
	return `{"metadata":{"name":"` + name + `","namespace":"` + ns + `"},"involvedObject":{"kind":"` + kind + `","name":"` + obj + `"},
	"type":"` + typ + `","reason":"` + reason + `","message":"` + msg + `","lastTimestamp":"2026-11-19T11:59:00Z","source":{"component":"c","host":"` + host + `"}}`
}

// standard is a full-read world with one running VM, team-a/web, a second VM
// whose name starts the same, and everything around them.
func standard() world {
	return world{of: map[string][]string{
		kVMs:  {vmJSON("team-a", "web"), vmJSON("team-a", "web-2"), vmJSON("team-b", "other")},
		kVMIs: {vmiJSON("team-a", "web", "node-1"), vmiJSON("team-a", "web-2", "node-2"), vmiJSON("team-b", "other", "node-1")},
		kNodes: {`{"metadata":{"name":"node-1","annotations":{"a":"b"}},"status":{"conditions":[{"type":"Ready","status":"True"}],"images":[{"names":["big/image:1"]}]}}`,
			`{"metadata":{"name":"node-2"},"status":{"conditions":[{"type":"Ready","status":"True"}]}}`},
		kPods: {
			podJSON("team-a", "virt-launcher-web-abcde", "node-1", "virt-launcher"),
			podJSON("team-a", "virt-launcher-web-2-xyz12", "node-2", "virt-launcher"),
			podJSON("openshift-cnv", "virt-handler-aaaaa", "node-1", "virt-handler"),
			podJSON("openshift-cnv", "virt-handler-bbbbb", "node-2", "virt-handler"),
			podJSON("team-b", "virt-launcher-other-qqqqq", "node-1", "virt-launcher"),
			podJSON("team-b", "virt-launcher-web-zzzzz", "node-1", "virt-launcher"),
		},
		kPVCs: {`{"metadata":{"name":"web-root","namespace":"team-a"},"status":{"phase":"Bound"}}`, `{"metadata":{"name":"unrelated","namespace":"team-a"}}`,
			`{"metadata":{"name":"web-root","namespace":"team-b"}}`},
		kDVs: {`{"metadata":{"name":"web-root","namespace":"team-a"},"status":{"phase":"Succeeded"}}`, `{"metadata":{"name":"web-root","namespace":"team-b"}}`},
		kVMIMs: {
			`{"metadata":{"name":"mig-web","namespace":"team-a"},"spec":{"vmiName":"web"},"status":{"phase":"Succeeded","migrationState":{"sourceNode":"node-2","targetNode":"node-1"}}}`,
			`{"metadata":{"name":"mig-web-b","namespace":"team-b"},"spec":{"vmiName":"web"},"status":{"phase":"Failed"}}`,
			`{"metadata":{"name":"mig-other","namespace":"team-b"},"spec":{"vmiName":"other"},"status":{"phase":"Succeeded","migrationState":{"sourceNode":"node-1","targetNode":"node-2"}}}`,
		},
		kEvents: {
			eventJSON("e1", "team-a", "VirtualMachine", "web", "Warning", "FailedCreate", "web went wrong", ""),
			eventJSON("e2", "team-b", "VirtualMachine", "other", "Warning", "FailedCreate", "other went wrong", ""),
			eventJSON("e3", "team-a", "Pod", "virt-launcher-web-abcde", "Normal", "Started", "launcher started", "node-1"),
			eventJSON("e4", "team-a", "PersistentVolumeClaim", "web-root", "Normal", "Provisioned", "claim provisioned", ""),
			eventJSON("e5", "team-a", "PersistentVolumeClaim", "unrelated", "Normal", "Provisioned", "unrelated claim", ""),
			eventJSON("e7", "team-b", "PersistentVolumeClaim", "web-root", "Normal", "Provisioned", "other team's claim", ""),
		},
	}}
}

// bundle is an extracted archive. Reading it fails the test on any entry a
// careful extractor would refuse.
type bundle struct {
	t     *testing.T
	top   string
	files map[string][]byte // by name below the top directory
	order []string
	raw   int // bytes of the archive
}

var safeChars = regexp.MustCompile(`^[A-Za-z0-9._/-]+$`)

func checkName(t *testing.T, name string) {
	t.Helper()
	switch {
	case name == "", strings.HasPrefix(name, "/"), strings.Contains(name, `\`), strings.Contains(name, "\x00"):
		t.Errorf("unsafe entry name %q", name)
	case path.Clean(name) != name, !safeChars.MatchString(name):
		t.Errorf("entry name %q is not clean", name)
	}
	for _, part := range strings.Split(name, "/") {
		if part == ".." || part == "." || part == "" || strings.HasPrefix(part, ".") {
			t.Errorf("entry name %q has the element %q", name, part)
		}
		if len(part) > 100 {
			t.Errorf("entry name %q has a long element", name)
		}
	}
}

func extract(t *testing.T, data []byte) *bundle {
	t.Helper()
	zr, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("not a gzip file: %v", err)
	}
	tr := tar.NewReader(zr)
	b := &bundle{t: t, files: map[string][]byte{}, raw: len(data)}
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("tar: %v", err)
		}
		if h.Typeflag != tar.TypeReg {
			t.Errorf("entry %q is not a regular file (%c)", h.Name, h.Typeflag)
		}
		checkName(t, h.Name)
		top, rel, ok := strings.Cut(h.Name, "/")
		if !ok {
			t.Fatalf("entry %q is not under a directory", h.Name)
		}
		if b.top == "" {
			b.top = top
		}
		if top != b.top {
			t.Errorf("entry %q is outside the directory %q", h.Name, b.top)
		}
		if _, dup := b.files[rel]; dup {
			t.Errorf("entry %q twice", h.Name)
		}
		body, err := io.ReadAll(tr)
		if err != nil {
			t.Fatalf("read %q: %v", h.Name, err)
		}
		b.files[rel] = body
		b.order = append(b.order, rel)
	}
	return b
}

func (b *bundle) has(rel string) bool { _, ok := b.files[rel]; return ok }

func (b *bundle) text(rel string) string {
	b.t.Helper()
	body, ok := b.files[rel]
	if !ok {
		b.t.Fatalf("the bundle has no %s; it has %v", rel, b.names())
	}
	return string(body)
}

func (b *bundle) names() []string {
	var out []string
	for n := range b.files {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

func (b *bundle) json(rel string, into any) {
	b.t.Helper()
	if err := json.Unmarshal([]byte(b.text(rel)), into); err != nil {
		b.t.Fatalf("%s is not JSON: %v", rel, err)
	}
}

func (b *bundle) manifest() diagnostics.Manifest {
	b.t.Helper()
	var m diagnostics.Manifest
	b.json("manifest.json", &m)
	return m
}

func (b *bundle) part(m diagnostics.Manifest, rel string) (diagnostics.Part, bool) {
	for _, p := range m.Parts {
		if p.Path == rel {
			return p, true
		}
	}
	return diagnostics.Part{}, false
}

// all is every file's text joined, to look for what must not be there.
func (b *bundle) all() string {
	var sb strings.Builder
	for _, n := range b.order {
		sb.WriteString(n + "\n")
		sb.Write(b.files[n])
		sb.WriteString("\n")
	}
	return sb.String()
}

// build runs Build into memory.
func build(t *testing.T, in diagnostics.Input) (*bundle, error) {
	t.Helper()
	var buf bytes.Buffer
	if in.At.IsZero() {
		in.At = at
	}
	if err := diagnostics.Build(context.Background(), &buf, in); err != nil {
		return nil, err
	}
	return extract(t, buf.Bytes()), nil
}

func mustBuild(t *testing.T, in diagnostics.Input) *bundle {
	t.Helper()
	b, err := build(t, in)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	return b
}

func vmInput(s *snapshot.Snapshot, ns, name string, logs diagnostics.LogSource) diagnostics.Input {
	return diagnostics.Input{Snapshot: s, Subject: diagnostics.Subject{Kind: diagnostics.VM, Namespace: ns, Name: name}, Logs: logs, Version: "9.9.9", Cluster: "lab"}
}

func nodeInput(s *snapshot.Snapshot, name string, logs diagnostics.LogSource) diagnostics.Input {
	return diagnostics.Input{Snapshot: s, Subject: diagnostics.Subject{Kind: diagnostics.Node, Name: name}, Logs: logs, Version: "9.9.9", Cluster: "lab"}
}

// logCall is one request for a log.
type logCall struct {
	NS, Pod, Container string
	Lines              int
}

// logs serves the same lines for every pod and records what was asked.
type logs struct {
	calls []logCall
	lines int
	err   error
}

func (l *logs) source() diagnostics.LogSource {
	return func(_ context.Context, ns, pod, container string, lines int) (io.ReadCloser, error) {
		l.calls = append(l.calls, logCall{ns, pod, container, lines})
		if l.err != nil {
			return nil, l.err
		}
		var sb strings.Builder
		for i := 1; i <= l.lines; i++ {
			sb.WriteString("line " + itoa(i) + " of " + pod + "\n")
		}
		return io.NopCloser(strings.NewReader(sb.String())), nil
	}
}

func itoa(i int) string { b, _ := json.Marshal(i); return string(b) }

var errBoom = errors.New("boom")

// forbiddenError is the error client-go gives for a refused log read.
func forbiddenError(pod string) error {
	return apierrors.NewForbidden(schema.GroupResource{Resource: "pods/log"}, pod, errors.New("not allowed"))
}

// logsOf are the log files of the bundle.
func (b *bundle) logsOf() []string {
	var out []string
	for _, n := range b.names() {
		if strings.HasPrefix(n, "logs/") {
			out = append(out, n)
		}
	}
	return out
}
