package migrationcheck_test

import (
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/migrationcheck"
	"github.com/neil1taylor/virtlens/internal/xlsxguard/xlsxtest"
)

// A file of 160 KiB whose shared strings expand to 60 MiB made the spreadsheet library
// hold one object per string: about 0.9 GiB. It must be refused without being read.
func TestAFileOfTinySharedStringsIsRefusedWithoutBeingReadIn(t *testing.T) {
	data := xlsxtest.SharedStringBomb("vInfo", "VM", 3_500_000)
	t.Logf("crafted file: %d KiB", len(data)>>10)
	var err error
	s := xlsxtest.Measure(func() { _, err = migrationcheck.Parse(data) })
	t.Logf("took %v, peak heap %d MiB, error %v", s.Took, s.Peak>>20, err)
	if err == nil {
		t.Fatal("the file was accepted")
	}
	if s.Peak > 64<<20 {
		t.Errorf("refusing the file held %d MiB; the limit for refusing is 64 MiB", s.Peak>>20)
	}
}

// The columns of a sheet are limited: a row of millions of cells is held whole while it is read.
func TestASheetWithTooManyHeadingsOrCellsInARowIsRefused(t *testing.T) {
	shapes := map[string][]byte{"2 001 cells in a row": xlsxtest.Wide("vInfo", []string{"VM"}, 0, 1, 2_001)}
	if !xlsxtest.Race { // millions of cells are several times slower to read with the race detector
		shapes["1.2 million headings"] = xlsxtest.Wide("vInfo", []string{"VM"}, 1_200_000, 0, 0)
		shapes["3.5 million cells in a row"] = xlsxtest.Wide("vInfo", []string{"VM"}, 0, 1, 3_500_000)
	}
	for name, data := range shapes {
		_, err := migrationcheck.Parse(data)
		if err == nil || !strings.Contains(err.Error(), "2 000 columns") {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := migrationcheck.Parse(xlsxtest.Wide("vInfo", []string{"VM"}, 1_999, 1, 2_000)); err != nil {
		t.Errorf("2 000 columns: %v", err)
	}
}
