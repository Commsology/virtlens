package demo_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/fixtures"
)

const edgeDir = "../../fixtures/edge"

// The committed edge bundles are what the hand-written cases make.
// UPDATE_GOLDEN=1 go test ./internal/demo rewrites them.
func TestTheCommittedEdgeBundlesAreWhatTheCasesMake(t *testing.T) {
	want := demo.EdgeBundles()
	for _, name := range []string{"instancetype-only", "stopped-spec-running", "cpu-hotplug", "secondary-network-only", "windows"} {
		if want[name] == nil {
			t.Fatalf("no edge case %q", name)
		}
	}
	for name, b := range want {
		path := filepath.Join(edgeDir, name+".tar.gz")
		if os.Getenv("UPDATE_GOLDEN") != "" {
			if err := os.MkdirAll(edgeDir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := fixtures.WriteFile(path, b); err != nil {
				t.Fatal(err)
			}
		}
		got, err := fixtures.ReadFile(path)
		if err != nil {
			t.Fatalf("%s: %v (run UPDATE_GOLDEN=1 go test ./internal/demo to create it)", name, err)
		}
		if !reflect.DeepEqual(got, b) {
			t.Errorf("%s differs from its case; run UPDATE_GOLDEN=1 go test ./internal/demo and review the diff", path)
		}
	}
	entries, _ := os.ReadDir(edgeDir)
	for _, e := range entries {
		// Directories of JSON files hold the cases other tickets wrote by hand.
		if name, ok := strings.CutSuffix(e.Name(), ".tar.gz"); ok && !e.IsDir() {
			if _, found := want[name]; !found {
				t.Errorf("%s has no case", e.Name())
			}
		}
	}
}
