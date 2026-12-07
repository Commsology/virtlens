package exporttarget_test

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/neil1taylor/virtlens/internal/exporttarget"
)

func entries(t *testing.T, dir string) []string {
	t.Helper()
	es, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range es {
		names = append(names, e.Name())
	}
	return names
}

func TestADirectoryTargetNeedsTheDirectoryToExist(t *testing.T) {
	if _, err := exporttarget.NewDir(filepath.Join(t.TempDir(), "missing")); err == nil || !strings.Contains(err.Error(), "missing") {
		t.Fatalf("a missing volume mount was accepted: %v", err)
	}
	f := filepath.Join(t.TempDir(), "file")
	_ = os.WriteFile(f, nil, 0o600)
	if _, err := exporttarget.NewDir(f); err == nil {
		t.Fatal("a file was accepted as a directory")
	}
}

func TestPutWritesTheWholeFileAndLeavesNoTemporaryName(t *testing.T) {
	dir := t.TempDir()
	d, err := exporttarget.NewDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Put(context.Background(), "virtlens-lab-20261120-1405.xlsx", strings.NewReader("workbook")); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "virtlens-lab-20261120-1405.xlsx"))
	if err != nil || string(b) != "workbook" {
		t.Fatalf("%q %v", b, err)
	}
	if got := entries(t, dir); len(got) != 1 {
		t.Fatalf("extra files left behind: %v", got)
	}
}

func TestAFailedPutLeavesNoPartialFileAndKeepsTheOldOne(t *testing.T) {
	dir := t.TempDir()
	name := "virtlens-lab-20261120-1405.xlsx"
	_ = os.WriteFile(filepath.Join(dir, name), []byte("old"), 0o600)
	d, _ := exporttarget.NewDir(dir)
	broken := io.MultiReader(strings.NewReader("half a work"), iotest.ErrReader(errors.New("disk gone")))
	if err := d.Put(context.Background(), name, broken); err == nil {
		t.Fatal("a broken read was reported as success")
	}
	b, _ := os.ReadFile(filepath.Join(dir, name))
	if string(b) != "old" {
		t.Fatalf("the old file was damaged: %q", b)
	}
	if got := entries(t, dir); !reflect.DeepEqual(got, []string{name}) {
		t.Fatalf("a partial file was left: %v", got)
	}
}

func TestPutRefusesANameThatLeavesTheDirectory(t *testing.T) {
	dir := t.TempDir()
	d, _ := exporttarget.NewDir(dir)
	for _, name := range []string{"../x.xlsx", "a/b.xlsx", "", ".", ".."} {
		if err := d.Put(context.Background(), name, strings.NewReader("x")); err == nil {
			t.Errorf("%q was accepted", name)
		}
	}
	if got := entries(t, dir); len(got) != 0 {
		t.Fatalf("%v", got)
	}
}

func TestListNamesFilesOnlyAndDeleteRemovesOne(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "a.xlsx"), nil, 0o600)
	_ = os.Mkdir(filepath.Join(dir, "virtlens-lab-20261120-1405.xlsx"), 0o700)
	d, _ := exporttarget.NewDir(dir)
	got, err := d.List(context.Background())
	if err != nil || !reflect.DeepEqual(got, []string{"a.xlsx"}) {
		t.Fatalf("%v %v", got, err)
	}
	if err := d.Delete(context.Background(), "a.xlsx"); err != nil {
		t.Fatal(err)
	}
	if got := entries(t, dir); !reflect.DeepEqual(got, []string{"virtlens-lab-20261120-1405.xlsx"}) {
		t.Fatalf("%v", got)
	}
}

func TestStartingRemovesStaleTemporaryFilesOnly(t *testing.T) {
	dir := t.TempDir()
	old := time.Now().Add(-2 * time.Hour)
	for name, mtime := range map[string]time.Time{
		".virtlens-export-111.tmp": old, ".virtlens-export-222.tmp": time.Now(),
		".virtlens-export-333.txt": old, "notes.tmp": old, "virtlens-lab-20261120-1405.xlsx": old,
	} {
		p := filepath.Join(dir, name)
		_ = os.WriteFile(p, []byte("x"), 0o600)
		_ = os.Chtimes(p, mtime, mtime)
	}
	if _, err := exporttarget.NewDir(dir); err != nil {
		t.Fatal(err)
	}
	want := []string{".virtlens-export-222.tmp", ".virtlens-export-333.txt", "notes.tmp", "virtlens-lab-20261120-1405.xlsx"}
	if got := entries(t, dir); !reflect.DeepEqual(got, want) {
		t.Fatalf("%v", got)
	}
}
