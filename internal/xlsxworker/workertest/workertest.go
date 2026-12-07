// Package workertest builds the child program that the tests of the workbook worker run in
// place of the server: internal/xlsxworker/testchild, built without the race detector.
// A binary built with it reserves terabytes of address space and cannot run with its address
// space limited. It is for tests only.
package workertest

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
)

var (
	once sync.Once
	dir  string
	err  error
)

// The variants of the child, which Build returns by name: "" is the child as it is; "noguard" reads a
// workbook without the counting check in front of the spreadsheet library; "slow" waits half a
// second before it reads; "nooom" cannot write oom_score_adj.
const (
	Plain   = ""
	NoGuard = "noguard"
	Slow    = "slow"
	NoOOM   = "nooom"   // cannot write oom_score_adj
	NoLimit = "nolimit" // cannot limit its memory
)

// Build builds the child once and returns the path of the variant.
func Build(t testing.TB, variant string) string {
	t.Helper()
	once.Do(func() {
		_, here, _, _ := runtime.Caller(0)
		root := filepath.Join(filepath.Dir(here), "..", "..", "..")
		if dir, err = os.MkdirTemp("", "s188-child-"); err != nil {
			return
		}
		cmd := exec.Command("go", "build", "-o", filepath.Join(dir, "testchild"), "./internal/xlsxworker/testchild")
		cmd.Dir = root
		cmd.Env = append(os.Environ(), "GOFLAGS=")
		if out, e := cmd.CombinedOutput(); e != nil {
			err = errors.New(e.Error() + ": " + string(out))
			return
		}
		var data []byte
		if data, err = os.ReadFile(filepath.Join(dir, "testchild")); err == nil {
			for _, v := range []string{NoGuard, Slow, NoOOM, NoLimit} {
				if err = os.WriteFile(filepath.Join(dir, "testchild-"+v), data, 0o700); err != nil {
					return
				}
			}
		}
	})
	if err != nil {
		t.Fatalf("cannot build the test child: %v", err)
	}
	if variant == Plain {
		return filepath.Join(dir, "testchild")
	}
	return filepath.Join(dir, "testchild-"+variant)
}

// Clean removes what Build made; a TestMain calls it.
func Clean() {
	if dir != "" {
		_ = os.RemoveAll(dir)
	}
}

// RequireLimited skips a test that needs the child's memory to be limited on a system that cannot do
// it, and fails it on Linux, where the limit must work: a test that skipped there would let the
// child go unlimited without anyone seeing.
func RequireLimited(t testing.TB, limited bool) {
	t.Helper()
	if limited {
		return
	}
	if runtime.GOOS == "linux" {
		t.Fatal("the child's memory cannot be limited on Linux: xlsxworker.Limited is false")
	}
	t.Skip("only Linux limits the child's memory")
}
