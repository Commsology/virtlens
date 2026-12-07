package diagnostics_test

import (
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/diagnostics"
	"github.com/neil1taylor/virtlens/internal/guest"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

func TestAVMBundleHoldsItsObjectsConditionsEventsMigrationsAndFindings(t *testing.T) {
	b := mustBuild(t, vmInput(standard().snapshot(t), "team-a", "web", nil))
	for _, rel := range []string{"README.txt", "manifest.json", "objects/virtualmachine.json", "objects/virtualmachineinstance.json",
		"objects/launcher-pods.json", "objects/persistentvolumeclaims.json", "objects/datavolumes.json", "objects/migrations.json",
		"objects/node.json", "conditions.json", "events.json", "findings.json"} {
		if !b.has(rel) {
			t.Errorf("no %s; the bundle has %v", rel, b.names())
		}
	}
	var vm map[string]any
	b.json("objects/virtualmachine.json", &vm)
	if got := vm["metadata"].(map[string]any)["name"]; got != "web" {
		t.Errorf("the VM file holds %v", got)
	}
	// Only what belongs to this VM: not the VM whose name starts the same, not another team's.
	all := b.all()
	for _, other := range []string{"web-2", "team-b", "mig-other", "virt-launcher-other", "unrelated", "other went wrong", "other team"} {
		if strings.Contains(all, other) {
			t.Errorf("the bundle about team-a/web mentions %q", other)
		}
	}
	var pods []map[string]any
	b.json("objects/launcher-pods.json", &pods)
	if len(pods) != 1 || pods[0]["metadata"].(map[string]any)["name"] != "virt-launcher-web-abcde" {
		t.Errorf("launcher pods %v", pods)
	}
	var events []map[string]any
	b.json("events.json", &events)
	var reasons []string
	for _, e := range events {
		reasons = append(reasons, e["reason"].(string))
	}
	if len(events) != 3 {
		t.Errorf("events %v, want the VM's, its launcher pod's and its claim's", reasons)
	}
	var conds struct {
		VirtualMachine []map[string]any `json:"virtualMachine"`
		Instance       []map[string]any `json:"instance"`
	}
	b.json("conditions.json", &conds)
	if len(conds.VirtualMachine) != 1 || len(conds.Instance) != 2 {
		t.Errorf("conditions %+v", conds)
	}
	var f struct {
		Findings     []any    `json:"findings"`
		NodeFindings []any    `json:"nodeFindings"`
		Notices      []string `json:"notices"`
	}
	b.json("findings.json", &f)
	if f.Findings == nil || f.NodeFindings == nil || f.Notices == nil {
		t.Errorf("findings.json must hold three lists, even empty ones: %s", b.text("findings.json"))
	}
	m := b.manifest()
	if m.Tool != "virtlens" || m.Version != "9.9.9" || m.Cluster != "lab" || m.Subject.Kind != diagnostics.VM || m.Subject.Namespace != "team-a" || m.Subject.Name != "web" || m.CreatedAt != "2026-11-19T12:00:00Z" {
		t.Errorf("manifest %+v", m)
	}
	if !m.Scope.FullRead {
		t.Errorf("a full-read user's bundle says %+v", m.Scope)
	}
}

func TestTheNodeAFindingsAreAboutAreInAVMsBundle(t *testing.T) {
	w := standard()
	w.of[kNodes] = []string{`{"metadata":{"name":"node-1"},"spec":{"unschedulable":false},"status":{"conditions":[{"type":"Ready","status":"False","reason":"KubeletNotReady"}]}}`, `{"metadata":{"name":"node-2"}}`}
	b := mustBuild(t, vmInput(w.snapshot(t), "team-a", "web", nil))
	var f struct {
		NodeFindings []map[string]any `json:"nodeFindings"`
	}
	b.json("findings.json", &f)
	if len(f.NodeFindings) == 0 {
		t.Fatalf("a VM on a node that is not ready has no node finding: %s", b.text("findings.json"))
	}
}

func TestNoSecretConfigMapDataCloudInitSysprepEnvironmentOrGuestUserInAnyBundle(t *testing.T) {
	w := standard()
	// A guest agent's answer for this VM, as the session's snapshot may carry it.
	s := w.snapshot(t).WithGuest(&guest.Set{VMs: map[string]*guest.VM{"team-a/web": {
		Users: &guest.Read[[]guest.User]{State: guest.OK, Value: []guest.User{{Name: guestUserName}}},
	}}})
	for _, in := range []diagnostics.Input{vmInput(s, "team-a", "web", nil), nodeInput(s, "node-1", nil)} {
		b := mustBuild(t, in)
		all := b.all()
		for _, marker := range []string{secretUserData, secretNetData, secretEnv, guestUserName, "ci-secret", "managedFields", "TOKEN"} {
			if strings.Contains(all, marker) {
				t.Errorf("%s bundle holds %q", in.Subject.Kind, marker)
			}
		}
	}
	// The volume is still seen to exist: the key stays and the content goes.
	b := mustBuild(t, vmInput(s, "team-a", "web", nil))
	for _, key := range []string{"cloudInitNoCloud", "sysprep"} {
		if !strings.Contains(b.text("objects/virtualmachine.json"), key) {
			t.Errorf("the VM file lost the key %s", key)
		}
	}
	for _, n := range b.names() {
		if strings.Contains(n, "secret") {
			t.Errorf("a file is named %s", n)
		}
	}
}

func TestAPartThatIsNotKnownHasNoFileAndIsListedWithItsReasonInTheManifest(t *testing.T) {
	w := standard()
	w.of[kPVCs] = nil
	w.refused = []snapshot.Refusal{{Resource: kPVCs, Namespace: "team-a", Verb: "list", Role: "a Role that allows list on persistentvolumeclaims"}}
	w.missing = []string{kDVs}
	w.unread = []string{kVMIMs}
	w.of[kVMIMs] = nil
	w.of[kNodes] = nil
	w.refused = append(w.refused, snapshot.Refusal{Resource: kNodes, Verb: "list", Role: "a ClusterRole that allows list on nodes"})
	b := mustBuild(t, vmInput(w.snapshot(t), "team-a", "web", nil))
	m := b.manifest()
	for rel, want := range map[string]string{
		"objects/persistentvolumeclaims.json": "a Role that allows list on persistentvolumeclaims",
		"objects/datavolumes.json":            "does not serve",
		"objects/migrations.json":             "never read",
		"objects/node.json":                   "a ClusterRole that allows list on nodes",
	} {
		p, ok := b.part(m, rel)
		if !ok || p.State != diagnostics.StateNotKnown || !strings.Contains(p.Reason, want) {
			t.Errorf("%s: %+v (listed %v), want not known because %q", rel, p, ok, want)
		}
		if b.has(rel) {
			t.Errorf("%s has a file although it is not known", rel)
		}
		if !strings.Contains(b.text("README.txt"), p.Reason) {
			t.Errorf("README.txt does not say why %s is missing", rel)
		}
	}
	if m.Scope.FullRead {
		t.Errorf("a limited user's bundle says full read")
	}
}

func TestAStoppedVMHasNoInstanceOrLauncherAndSaysSo(t *testing.T) {
	w := standard()
	w.of[kVMIs] = []string{vmiJSON("team-b", "other", "node-1")}
	w.of[kPods] = []string{podJSON("team-b", "virt-launcher-other-qqqqq", "node-1", "virt-launcher")}
	lg := &logs{lines: 3}
	b := mustBuild(t, vmInput(w.snapshot(t), "team-a", "web", lg.source()))
	m := b.manifest()
	for _, rel := range []string{"objects/virtualmachineinstance.json", "objects/node.json"} {
		p, ok := b.part(m, rel)
		if !ok || p.State != diagnostics.StateNotKnown || p.Reason == "" {
			t.Errorf("%s: %+v", rel, p)
		}
	}
	if p, _ := b.part(m, "objects/launcher-pods.json"); p.State != diagnostics.StateIncluded || strings.TrimSpace(b.text("objects/launcher-pods.json")) != "[]" {
		t.Errorf("pods were read and none is the VM's launcher, which is a list of none, not a gap: %+v", p)
	}
	if len(lg.calls) != 0 {
		t.Errorf("logs were asked for with no launcher pod: %v", lg.calls)
	}
	var logPart bool
	for _, p := range m.Parts {
		if strings.HasPrefix(p.Path, "logs") && p.State == diagnostics.StateNotKnown && strings.Contains(p.Reason, "launcher") {
			logPart = true
		}
	}
	if !logPart {
		t.Errorf("the manifest does not say why there is no launcher log: %+v", m.Parts)
	}
}

func TestTheLastThousandLinesOfEachLauncherLogAreKept(t *testing.T) {
	lg := &logs{lines: 1500}
	b := mustBuild(t, vmInput(standard().snapshot(t), "team-a", "web", lg.source()))
	if len(lg.calls) != 1 || lg.calls[0] != (logCall{"team-a", "virt-launcher-web-abcde", "compute", 1000}) {
		t.Fatalf("logs asked for: %+v", lg.calls)
	}
	log := b.text("logs/virt-launcher-web-abcde.log")
	lines := strings.Split(strings.TrimSuffix(log, "\n"), "\n")
	if len(lines) != 1000 || lines[0] != "line 501 of virt-launcher-web-abcde" || lines[999] != "line 1500 of virt-launcher-web-abcde" {
		t.Errorf("%d lines, first %q, last %q", len(lines), lines[0], lines[len(lines)-1])
	}
	p, _ := b.part(b.manifest(), "logs/virt-launcher-web-abcde.log")
	if p.State != diagnostics.StateIncluded {
		t.Errorf("part %+v", p)
	}
}

func TestAUserWhoMayNotReadLogsGetsTheBundleWithoutThemAndANoteSayingSo(t *testing.T) {
	forbidden := forbiddenError("virt-launcher-web-abcde")
	lg := &logs{err: forbidden}
	b := mustBuild(t, vmInput(standard().snapshot(t), "team-a", "web", lg.source()))
	for _, n := range b.names() {
		if strings.HasPrefix(n, "logs/") {
			t.Errorf("a log file %s although reading logs was refused", n)
		}
	}
	m := b.manifest()
	p, ok := b.part(m, "logs/virt-launcher-web-abcde.log")
	if !ok || p.State != diagnostics.StateNotKnown || !strings.Contains(p.Reason, "pods/log") || !strings.Contains(p.Reason, "rights") {
		t.Errorf("log part %+v (listed %v)", p, ok)
	}
	if !b.has("objects/virtualmachine.json") || !b.has("findings.json") {
		t.Errorf("the rest of the bundle is missing: %v", b.names())
	}
	if !strings.Contains(b.text("README.txt"), "pods/log") {
		t.Errorf("README.txt has no note about the logs:\n%s", b.text("README.txt"))
	}
}

func TestAnotherFailureReadingALogIsNotKnownWithItsReason(t *testing.T) {
	lg := &logs{err: errBoom}
	b := mustBuild(t, vmInput(standard().snapshot(t), "team-a", "web", lg.source()))
	p, ok := b.part(b.manifest(), "logs/virt-launcher-web-abcde.log")
	if !ok || p.State != diagnostics.StateNotKnown || !strings.Contains(p.Reason, "boom") {
		t.Errorf("%+v", p)
	}
}

func TestWithNoLogSourceTheLogsAreNotKnownBecauseThereIsNoCluster(t *testing.T) {
	b := mustBuild(t, vmInput(standard().snapshot(t), "team-a", "web", nil))
	var said bool
	for _, p := range b.manifest().Parts {
		if strings.HasPrefix(p.Path, "logs/") {
			said = p.State == diagnostics.StateNotKnown && strings.Contains(p.Reason, "no cluster")
		}
	}
	if !said || len(b.logsOf()) != 0 {
		t.Errorf("the manifest does not say there is no cluster to read logs from: %+v", b.manifest().Parts)
	}
}

func TestANodeBundleHoldsItsNodeVirtHandlerPodsInstancesMigrationsEventsAndLog(t *testing.T) {
	w := standard()
	w.of[kEvents] = append(w.of[kEvents], eventJSON("e6", "team-a", "VirtualMachineInstance", "web", "Normal", "Migrated", "moved", "node-2"))
	lg := &logs{lines: 5}
	b := mustBuild(t, nodeInput(w.snapshot(t), "node-1", lg.source()))
	for _, rel := range []string{"README.txt", "manifest.json", "objects/node.json", "objects/virt-handler-pods.json", "objects/pods.json",
		"objects/virtualmachineinstances.json", "objects/migrations.json", "conditions.json", "events.json", "findings.json", "logs/virt-handler-aaaaa.log"} {
		if !b.has(rel) {
			t.Errorf("no %s; the bundle has %v", rel, b.names())
		}
	}
	if len(lg.calls) != 1 || lg.calls[0] != (logCall{"openshift-cnv", "virt-handler-aaaaa", "virt-handler", 1000}) {
		t.Errorf("logs asked for: %+v", lg.calls)
	}
	all := b.all()
	for _, other := range []string{"virt-handler-bbbbb", "web-2"} {
		if strings.Contains(all, other) {
			t.Errorf("the bundle about node-1 mentions %q", other)
		}
	}
	if strings.Contains(b.text("objects/node.json"), "big/image") {
		t.Errorf("the node's image list is in the bundle")
	}
	var vmis []map[string]any
	b.json("objects/virtualmachineinstances.json", &vmis)
	if len(vmis) != 2 {
		t.Errorf("instances on node-1: %d, want web and other", len(vmis))
	}
	var migs []map[string]any
	b.json("objects/migrations.json", &migs)
	if len(migs) != 2 {
		t.Errorf("migrations naming node-1: %d, want 2", len(migs))
	}
	p, ok := b.part(b.manifest(), "events.json")
	if !ok || p.State != diagnostics.StatePartial || !strings.Contains(p.Reason, "node") {
		t.Errorf("a node's events cover only what the events table holds, and the manifest must say so: %+v", p)
	}
}

func TestNoSuchObjectIsAnErrorBeforeAnythingIsWritten(t *testing.T) {
	s := standard().snapshot(t)
	for _, in := range []diagnostics.Input{vmInput(s, "team-a", "nothing", nil), vmInput(s, "nothing", "web", nil), nodeInput(s, "nothing", nil)} {
		var buf strings.Builder
		in.At = at
		err := diagnostics.Build(t.Context(), &buf, in)
		if err != diagnostics.ErrNoSuchObject || buf.Len() != 0 {
			t.Errorf("%+v: %v, %d bytes", in.Subject, err, buf.Len())
		}
		if diagnostics.Exists(s, in.Subject) {
			t.Errorf("Exists says %+v exists", in.Subject)
		}
	}
	if !diagnostics.Exists(s, diagnostics.Subject{Kind: diagnostics.VM, Namespace: "team-a", Name: "web"}) || !diagnostics.Exists(s, diagnostics.Subject{Kind: diagnostics.Node, Name: "node-1"}) {
		t.Errorf("Exists denies a real object")
	}
}

func TestFileNameNamesTheKindTheObjectTheClusterAndTheMinute(t *testing.T) {
	got := diagnostics.FileName(diagnostics.Subject{Kind: diagnostics.VM, Namespace: "team-a", Name: "web"}, "Lab Cluster/1", at)
	if got != "virtlens-diagnostics-vm-team-a-web-Lab-Cluster-1-20261119-1200.tar.gz" {
		t.Errorf("%q", got)
	}
	got = diagnostics.FileName(diagnostics.Subject{Kind: diagnostics.Node, Name: "../../etc"}, "", at)
	if strings.ContainsAny(got, `/\"`) || strings.Contains(got, "..") || !strings.HasSuffix(got, ".tar.gz") {
		t.Errorf("an unsafe file name %q", got)
	}
}

func TestAPartLeftOutBecauseTheKindWasOverTheCapSaysSoAndNotThatRightsAreMissing(t *testing.T) {
	w := standard()
	w.of[kNodes] = nil
	w.refused = []snapshot.Refusal{{Resource: kNodes, Verb: "list", Capped: 50000, Why: "not complete: more than 50000 objects", Role: "raise --max-objects-per-kind"}}
	b := mustBuild(t, vmInput(w.snapshot(t), "team-a", "web", nil))
	p, ok := b.part(b.manifest(), "objects/node.json")
	if !ok || p.State != diagnostics.StateNotKnown || !strings.Contains(p.Reason, "not complete: more than 50000 objects") || strings.Contains(p.Reason, "rights") {
		t.Errorf("%+v (listed %v)", p, ok)
	}
}
