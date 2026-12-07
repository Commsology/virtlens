package vmaccess_test

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The report never calls the API to test a right: this package cannot, because it imports nothing that can reach a
// cluster (no client library, no HTTP, no process, no VirtLens package that does).
func TestThePackageImportsNothingThatCanCallACluster(t *testing.T) {
	files, _ := filepath.Glob("*.go")
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		af, err := parser.ParseFile(token.NewFileSet(), f, src, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, imp := range af.Imports {
			p := strings.Trim(imp.Path.Value, `"`)
			for _, bad := range []string{"k8s.io/client-go", "net/http", "os/exec", "net", "github.com/neil1taylor/virtlens/internal/access", "github.com/neil1taylor/virtlens/internal/collector", "github.com/neil1taylor/virtlens/internal/httpapi"} {
				if p == bad || strings.HasPrefix(p, bad+"/") {
					t.Errorf("%s imports %s", f, p)
				}
			}
		}
	}
}
