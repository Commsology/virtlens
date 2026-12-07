package exporttarget_test

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"

	"github.com/neil1taylor/virtlens/internal/exporttarget"
)

func seed(t *testing.T, dir string, names ...string) {
	t.Helper()
	for _, n := range names {
		if err := os.WriteFile(filepath.Join(dir, n), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestKeepDeletesTheOldestOfEachClusterAndLayoutAndNothingElse(t *testing.T) {
	dir := t.TempDir()
	foreign := []string{"notes.xlsx", "virtlens-lab.xlsx", "virtlens-lab-20261120-1405.xlsx.bak", "Virtlens-lab-20200101-0000.xlsx", "readme.txt"}
	seed(t, dir, foreign...)
	seed(t, dir,
		"virtlens-lab-20261101-0100.xlsx", "virtlens-lab-20261102-0100.xlsx", "virtlens-lab-20261103-0100.xlsx",
		"virtlens-lab-20261101-0100-rvtools.xlsx", "virtlens-lab-20261102-0100-rvtools.xlsx",
		"virtlens-other-20200101-0100.xlsx")
	d, _ := exporttarget.NewDir(dir)
	deleted, err := exporttarget.Publish(context.Background(), d, "virtlens-lab-20261104-0100.xlsx", []byte("new"), 2)
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(deleted)
	want := []string{"virtlens-lab-20261101-0100.xlsx", "virtlens-lab-20261102-0100.xlsx"}
	if !reflect.DeepEqual(deleted, want) {
		t.Fatalf("deleted %v, want %v", deleted, want)
	}
	got := entries(t, dir)
	wantLeft := append([]string{
		"virtlens-lab-20261103-0100.xlsx", "virtlens-lab-20261104-0100.xlsx",
		"virtlens-lab-20261101-0100-rvtools.xlsx", "virtlens-lab-20261102-0100-rvtools.xlsx",
		"virtlens-other-20200101-0100.xlsx"}, foreign...)
	sort.Strings(wantLeft)
	sort.Strings(got)
	if !reflect.DeepEqual(got, wantLeft) {
		t.Fatalf("left %v\nwant %v", got, wantLeft)
	}
}

func TestTheFileJustWrittenIsNeverDeletedWhateverTheClockSaid(t *testing.T) {
	dir := t.TempDir()
	// The new file is older by name than both others (a clock that ran behind),
	// and one old file is dated in the future. The new one stays.
	seed(t, dir, "virtlens-lab-20261105-0100.xlsx", "virtlens-lab-20991231-0100.xlsx")
	d, _ := exporttarget.NewDir(dir)
	deleted, err := exporttarget.Publish(context.Background(), d, "virtlens-lab-20261101-0100.xlsx", []byte("new"), 2)
	if err != nil || !reflect.DeepEqual(deleted, []string{"virtlens-lab-20261105-0100.xlsx"}) {
		t.Fatalf("%v %v", deleted, err)
	}
	if got := entries(t, dir); len(got) != 2 {
		t.Fatalf("%v", got)
	}
	deleted, err = exporttarget.Publish(context.Background(), d, "virtlens-lab-20261102-0100.xlsx", []byte("new"), 1)
	if err != nil || len(deleted) != 2 {
		t.Fatalf("keep 1 must leave only the new file: %v %v", deleted, err)
	}
	if got := entries(t, dir); !reflect.DeepEqual(got, []string{"virtlens-lab-20261102-0100.xlsx"}) {
		t.Fatalf("%v", got)
	}
}

func TestNothingIsDeletedWhenTheNewFileCouldNotBeStored(t *testing.T) {
	dir := t.TempDir()
	seed(t, dir, "virtlens-lab-20261101-0100.xlsx", "virtlens-lab-20261102-0100.xlsx")
	d, _ := exporttarget.NewDir(dir)
	if _, err := exporttarget.Publish(context.Background(), d, "../bad.xlsx", []byte("new"), 1); err == nil {
		t.Fatal("expected a failure")
	}
	if got := entries(t, dir); len(got) != 2 {
		t.Fatalf("old files were deleted after a failed write: %v", got)
	}
}

func TestPublishRefusesAKeepBelowOneAndANameThatIsNotAnExportName(t *testing.T) {
	d, _ := exporttarget.NewDir(t.TempDir())
	if _, err := exporttarget.Publish(context.Background(), d, "virtlens-lab-20261101-0100.xlsx", nil, 0); err == nil {
		t.Fatal("keep 0 accepted")
	}
	if _, err := exporttarget.Publish(context.Background(), d, "report.xlsx", nil, 3); err == nil {
		t.Fatal("a name retention would never recognise was accepted: the file could never be cleaned up")
	}
}
