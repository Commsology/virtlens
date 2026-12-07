package diagnostics_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/diagnostics"
	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

func lab(t *testing.T) *snapshot.Snapshot {
	t.Helper()
	b, err := fixtures.ReadFile(filepath.Join("..", "..", "fixtures", "lab-2026-11-21.tar.gz"))
	if err != nil {
		t.Fatal(err)
	}
	return b.Snapshot()
}

// agrees checks what every bundle must satisfy: each included part has a file,
// each file is a part, and a part that is not known says why.
func agrees(t *testing.T, who string, b *bundle) {
	t.Helper()
	m := b.manifest()
	listed := map[string]bool{}
	for _, p := range m.Parts {
		listed[p.Path] = true
		switch p.State {
		case diagnostics.StateNotKnown:
			if p.Reason == "" || b.has(p.Path) {
				t.Errorf("%s: %s is not known but has reason %q, file %v", who, p.Path, p.Reason, b.has(p.Path))
			}
		case diagnostics.StateIncluded, diagnostics.StatePartial:
			if !b.has(p.Path) {
				t.Errorf("%s: %s is %s but has no file", who, p.Path, p.State)
			}
		default:
			t.Errorf("%s: %s has the state %q", who, p.Path, p.State)
		}
	}
	for _, n := range b.names() {
		if n != "manifest.json" && n != "README.txt" && !listed[n] {
			t.Errorf("%s: %s is in the bundle but not in the manifest", who, n)
		}
	}
	if strings.Contains(b.all(), `"userData`) {
		t.Errorf("%s: cloud-init content", who)
	}
}

func TestEveryVMAndNodeOfTheLabBundleMakesAnHonestBundle(t *testing.T) {
	s := lab(t)
	for _, v := range s.VMs() {
		ns, name := v.Str("metadata", "namespace"), v.Str("metadata", "name")
		agrees(t, ns+"/"+name, mustBuild(t, vmInput(s, ns, name, nil)))
	}
	for _, n := range s.Nodes() {
		name := n.Str("metadata", "name")
		agrees(t, name, mustBuild(t, nodeInput(s, name, nil)))
	}
}

// The lab (21 November 2026) holds no event and no migration object: the lists were read and are empty, so
// the bundle's two parts say so and are not gaps.
func TestTheLabsVMBundleHoldsEmptyEventsAndMigrationsAsListsOfNoneNotGaps(t *testing.T) {
	s := lab(t)
	b := mustBuild(t, vmInput(s, "ns-24", "vm-001", nil))
	var events []map[string]any
	b.json("events.json", &events)
	if len(events) != 0 {
		t.Errorf("%d events, the lab bundle holds none", len(events))
	}
	if p, ok := b.part(b.manifest(), "objects/migrations.json"); !ok || p.State != diagnostics.StateIncluded {
		t.Errorf("the lab holds no migration object, which is a list of none, not a gap: %+v", p)
	}
}

func TestSomeLabVMOrNodeHasFindingsInItsBundle(t *testing.T) {
	s := lab(t)
	found := 0
	for _, v := range s.VMs() {
		b := mustBuild(t, vmInput(s, v.Str("metadata", "namespace"), v.Str("metadata", "name"), nil))
		var f struct {
			Findings     []any `json:"findings"`
			NodeFindings []any `json:"nodeFindings"`
		}
		b.json("findings.json", &f)
		found += len(f.Findings) + len(f.NodeFindings)
	}
	for _, n := range s.Nodes() {
		b := mustBuild(t, nodeInput(s, n.Str("metadata", "name"), nil))
		var f struct {
			Findings []any `json:"findings"`
		}
		b.json("findings.json", &f)
		found += len(f.Findings)
	}
	if found == 0 {
		t.Errorf("nothing in the lab has a finding in its bundle")
	}
}
