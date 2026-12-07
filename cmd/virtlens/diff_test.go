package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/export"
)

func demoWorkbook(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := export.Workbook(&b, demo.Snapshot(), export.Info{Version: "t", ClusterFallback: "demo"}); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// editedDemoWorkbook is the demo workbook with the status of the VM on row 2
// changed and the VM on row 3 removed.
func editedDemoWorkbook(t *testing.T, data []byte) (edited []byte, changedVM, removedVM string) {
	t.Helper()
	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	changedVM, _ = f.GetCellValue("Virtual machines", "A2")
	removedVM, _ = f.GetCellValue("Virtual machines", "A3")
	if err := f.SetCellStr("Virtual machines", "C2", "Changed-by-test"); err != nil {
		t.Fatal(err)
	}
	if err := f.RemoveRow("Virtual machines", 3); err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	if err := f.Write(&b); err != nil {
		t.Fatal(err)
	}
	return b.Bytes(), changedVM, removedVM
}

func writeFiles(t *testing.T) (oldPath, newPath, changedVM, removedVM string) {
	t.Helper()
	dir := t.TempDir()
	base := demoWorkbook(t)
	edited, c, r := editedDemoWorkbook(t, base)
	oldPath, newPath = filepath.Join(dir, "old.xlsx"), filepath.Join(dir, "new.xlsx")
	for p, d := range map[string][]byte{oldPath: base, newPath: edited} {
		if err := os.WriteFile(p, d, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return oldPath, newPath, c, r
}

func TestDiffOfAWorkbookWithItselfSaysNothingChanged(t *testing.T) {
	oldPath, _, _, _ := writeFiles(t)
	var out bytes.Buffer
	if err := run([]string{"diff", oldPath, oldPath}, &out, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Added 0, removed 0, changed 0, unchanged 50") {
		t.Errorf("%s", out.String())
	}
}

func TestDiffListsTheRemovedAndChangedVMsAndTheColumnThatChanged(t *testing.T) {
	oldPath, newPath, changed, removed := writeFiles(t)
	var out bytes.Buffer
	if err := run([]string{"diff", oldPath, newPath}, &out, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Added 0, removed 1, changed 1, unchanged 48", "/" + removed + " (", "/" + changed + " (", "Status: ", "-> Changed-by-test"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("the output lacks %q:\n%s", want, out.String())
		}
	}
}

func TestDiffWritesAWorkbookWithDashOAndKeepsItPrivate(t *testing.T) {
	oldPath, newPath, changed, _ := writeFiles(t)
	target := filepath.Join(t.TempDir(), "diff.xlsx")
	if err := run([]string{"diff", oldPath, newPath, "-o", target}, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(target)
	if err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("%v %v", err, st)
	}
	f, err := excelize.OpenFile(target)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	rows, _ := f.GetRows("Changed")
	if len(rows) != 2 || rows[1][0] != changed || rows[1][3] != "Status" {
		t.Errorf("%v", rows)
	}
}

func TestDiffRefusesToOverwriteOneOfItsInputs(t *testing.T) {
	oldPath, newPath, _, _ := writeFiles(t)
	before, _ := os.ReadFile(newPath)
	err := run([]string{"diff", oldPath, newPath, "-o", newPath}, &bytes.Buffer{}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "one of the workbooks") {
		t.Fatalf("%v", err)
	}
	if after, _ := os.ReadFile(newPath); !bytes.Equal(before, after) {
		t.Error("the input was overwritten")
	}
}

func TestDiffNeedsTwoFilesAndNamesAFileItCannotUse(t *testing.T) {
	oldPath, _, _, _ := writeFiles(t)
	if err := run([]string{"diff", oldPath}, &bytes.Buffer{}, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "old.xlsx new.xlsx") {
		t.Errorf("one file: %v", err)
	}
	text := filepath.Join(t.TempDir(), "notes.xlsx")
	_ = os.WriteFile(text, []byte("hello"), 0o600)
	err := run([]string{"diff", oldPath, text}, &bytes.Buffer{}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "notes.xlsx") || !strings.Contains(err.Error(), "not an Excel workbook") {
		t.Errorf("a file that is not a workbook: %v", err)
	}
	if err := run([]string{"diff", oldPath, filepath.Join(t.TempDir(), "missing.xlsx")}, &bytes.Buffer{}, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "missing.xlsx") {
		t.Errorf("a missing file: %v", err)
	}
}

func TestDiffRefusesAFileOver50MBWithoutReadingIt(t *testing.T) {
	oldPath, _, _, _ := writeFiles(t)
	big := filepath.Join(t.TempDir(), "big.xlsx")
	f, _ := os.Create(big)
	_ = f.Truncate(51 << 20)
	_ = f.Close()
	err := run([]string{"diff", oldPath, big}, &bytes.Buffer{}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "50 MB") {
		t.Errorf("%v", err)
	}
}
