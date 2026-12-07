package diagnostics_test

import (
	"context"
	"io"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/diagnostics"
)

const (
	annotationSecret = "ANNOTATION-PASSWORD-9a2f"
	urlPassword      = "URLPASSWORD-77c1"
	eventPassword    = "EVENTURLPASS-31de"
	warning          = "Logs and events can hold sensitive data. Read the bundle before you send it on."
)

// hostileWorld is the standard world with a password in every kind of annotation and
// in the address of a disk image, a Bearer line in an event and in a log.
func hostileWorld() world {
	w := standard()
	ann := `"annotations":{"example.com/password":"` + annotationSecret + `"},`
	w.of[kVMs][0] = strings.Replace(w.of[kVMs][0], `"metadata":{`, `"metadata":{`+ann+`"labels":{"app":"web"},`, 1)
	w.of[kVMs][0] = strings.Replace(w.of[kVMs][0], `"template":{"spec"`, `"template":{"metadata":{`+ann+`"labels":{"tier":"front"}},"spec"`, 1)
	w.of[kVMs][0] = strings.Replace(w.of[kVMs][0], `{"metadata":{"name":"web-root"}}`, `{"metadata":{`+ann+`"name":"web-root"},"spec":{"source":{"http":{"url":"https://admin:`+urlPassword+`@images.example.com/disk.qcow2"}}}}`, 1)
	w.of[kVMIs][0] = strings.Replace(w.of[kVMIs][0], `"metadata":{`, `"metadata":{`+ann, 1)
	w.of[kPVCs][0] = `{"metadata":{` + ann + `"name":"web-root","namespace":"team-a","labels":{"disk":"root"}},"status":{"phase":"Bound"}}`
	w.of[kDVs][0] = `{"metadata":{` + ann + `"name":"web-root","namespace":"team-a"},"spec":{"source":{"http":{"url":"https://admin:` + urlPassword + `@images.example.com/disk.qcow2"}}}}`
	w.of[kNodes][0] = `{"metadata":{` + ann + `"name":"node-1","labels":{"zone":"z1"}},"status":{"conditions":[{"type":"Ready","status":"True"}]}}`
	w.of[kPods][0] = strings.Replace(w.of[kPods][0], `"metadata":{`, `"metadata":{`+ann, 1)
	w.of[kEvents] = append(w.of[kEvents],
		eventJSON("e8", "team-a", "VirtualMachine", "web", "Warning", "FailedCreate", "pull https://bob:"+eventPassword+"@registry.example.com/img failed; Authorization: Bearer EVENT-BEARER-LINE", ""))
	return w
}

func TestNoAnnotationOrURLPasswordIsInAnyBundleAndLabelsAreKept(t *testing.T) {
	lg := &logs{lines: 2}
	s := hostileWorld().snapshot(t)
	for _, in := range []diagnostics.Input{vmInput(s, "team-a", "web", lg.source()), nodeInput(s, "node-1", lg.source())} {
		b := mustBuild(t, in)
		all := b.all()
		for _, never := range []string{annotationSecret, "example.com/password", urlPassword, eventPassword} {
			if strings.Contains(all, never) {
				t.Errorf("%s bundle holds %q", in.Subject.Kind, never)
			}
		}
		for _, n := range b.names() {
			if strings.HasPrefix(n, "objects/") && strings.Contains(b.text(n), "annotations") { // the README and manifest name them as left out
				t.Errorf("%s has an annotations field", n)
			}
		}
	}
	b := mustBuild(t, vmInput(s, "team-a", "web", nil))
	for rel, label := range map[string]string{
		"objects/virtualmachine.json": `"app": "web"`, "objects/persistentvolumeclaims.json": `"disk": "root"`,
	} {
		if !strings.Contains(b.text(rel), label) {
			t.Errorf("%s lost the label %s", rel, label)
		}
	}
	if !strings.Contains(b.text("objects/datavolumes.json"), "https://images.example.com/disk.qcow2") {
		t.Errorf("the disk image address lost more than its user name and password:\n%s", b.text("objects/datavolumes.json"))
	}
	n := mustBuild(t, nodeInput(s, "node-1", nil))
	if !strings.Contains(n.text("objects/node.json"), `"zone": "z1"`) {
		t.Errorf("the node lost its label")
	}
}

func TestTheManifestAndREADMENameAnnotationsAsLeftOutAndWarnAboutLogsAndEvents(t *testing.T) {
	for _, in := range []diagnostics.Input{vmInput(standard().snapshot(t), "team-a", "web", nil), nodeInput(standard().snapshot(t), "node-1", nil)} {
		b := mustBuild(t, in)
		var named bool
		for _, e := range b.manifest().Excluded {
			named = named || (strings.Contains(e, "annotations") && strings.Contains(e, "labels are kept"))
		}
		if !named {
			t.Errorf("manifest excluded: %v", b.manifest().Excluded)
		}
		if r := b.text("README.txt"); !strings.Contains(r, "annotations") || !strings.Contains(r, warning) || !strings.Contains(r, "user name and password") {
			t.Errorf("README.txt\n%s", r)
		}
	}
}

func TestEventMessagesAndLogsStayAsReadSoTheREADMEWarnsInsteadOfRedacting(t *testing.T) {
	src := func(context.Context, string, string, string, int) (io.ReadCloser, error) {
		return io.NopCloser(strings.NewReader("curl -H 'Authorization: Bearer LOG-BEARER-LINE' x\n")), nil
	}
	b := mustBuild(t, vmInput(hostileWorld().snapshot(t), "team-a", "web", src))
	if !strings.Contains(b.text("events.json"), "Authorization: Bearer EVENT-BEARER-LINE") || !strings.Contains(b.text("logs/virt-launcher-web-abcde.log"), "Bearer LOG-BEARER-LINE") {
		t.Errorf("a line was changed that cannot be reliably redacted, so it has to be left as read")
	}
	if !strings.Contains(b.text("README.txt"), warning) {
		t.Errorf("no warning")
	}
}

func TestANodeBundleSaysItListsEveryPodAndInstanceNameTheCallerMayRead(t *testing.T) {
	b := mustBuild(t, nodeInput(standard().snapshot(t), "node-1", nil))
	if !strings.Contains(b.text("README.txt"), "names every pod and instance on the node that you may read, including those of other teams") {
		t.Errorf("README.txt\n%s", b.text("README.txt"))
	}
	v := mustBuild(t, vmInput(standard().snapshot(t), "team-a", "web", nil))
	if strings.Contains(v.text("README.txt"), "including those of other teams") {
		t.Errorf("a VM bundle does not name other teams' pods")
	}
}

func TestAFileOverTheFileLimitIsNotKnownWithTheLimitAsTheReason(t *testing.T) {
	lim := diagnostics.DefaultLimits()
	lim.EntryBytes = 512
	in := vmInput(standard().snapshot(t), "team-a", "web", nil)
	in.Limits = lim
	b := mustBuild(t, in)
	p, ok := b.part(b.manifest(), "objects/virtualmachine.json")
	if !ok || p.State != diagnostics.StateNotKnown || !strings.Contains(p.Reason, "limit of 512 bytes for one file") || b.has("objects/virtualmachine.json") {
		t.Errorf("%+v", p)
	}
	for n, body := range b.files {
		if n != "README.txt" && n != "manifest.json" && int64(len(body)) > lim.EntryBytes { // those two always fit
			t.Errorf("%s is %d bytes, over the limit", n, len(body))
		}
	}
}
