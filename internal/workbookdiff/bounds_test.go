package workbookdiff_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/workbookdiff"
	"github.com/neil1taylor/virtlens/internal/xlsxguard/xlsxtest"
)

func TestAFileOfTinySharedStringsIsRefusedWithoutBeingReadIn(t *testing.T) {
	data := xlsxtest.SharedStringBomb("Virtual machines", "Name", 3_500_000)
	var err error
	s := xlsxtest.Measure(func() { _, err = workbookdiff.Read(data) })
	t.Logf("took %v, peak heap %d MiB, error %v", s.Took, s.Peak>>20, err)
	if err == nil {
		t.Fatal("the file was accepted")
	}
	if s.Peak > 64<<20 {
		t.Errorf("refusing the file held %d MiB; the limit for refusing is 64 MiB", s.Peak>>20)
	}
}

// A book read in another process is sent as JSON and must compare as the book it was.
func TestABookSentAsJSONComparesAsTheBookItWas(t *testing.T) {
	old := workbook(t, defaultKeys, lab, defaultRow("u1", "web-01"), defaultRow("u2", "db-01"), defaultRow("u3", "gone"))
	now := workbook(t, defaultKeys, lab, with(defaultRow("u1", "web-01"), "status", "Stopped"), defaultRow("u2", "db-01"), defaultRow("u4", "new"))
	a, err := workbookdiff.Read(old)
	if err != nil {
		t.Fatal(err)
	}
	b, err := workbookdiff.Read(now)
	if err != nil {
		t.Fatal(err)
	}
	want := workbookdiff.Compare(a, b)
	var sent [2]*workbookdiff.Book
	for i, book := range []*workbookdiff.Book{a, b} {
		raw, err := json.Marshal(book)
		if err != nil {
			t.Fatal(err)
		}
		sent[i] = &workbookdiff.Book{}
		if err := json.Unmarshal(raw, sent[i]); err != nil {
			t.Fatal(err)
		}
	}
	got := workbookdiff.Compare(sent[0], sent[1])
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the comparison of books sent as JSON differs:\n got %+v\nwant %+v", got, want)
	}
}

// The headings of the VM sheet and the cells of a row are limited, and so are all its cells: what
// the child sends back is decoded by the server, many tiny strings are several times larger
// decoded than sent, and a sheet may hold millions of cells inside every other limit.
func TestAVMSheetWithTooManyHeadingsCellsOrCellsInAllIsRefused(t *testing.T) {
	heads := []string{header(t, "name"), header(t, "uid")}
	type shape struct {
		name string
		data []byte
		want string
	}
	shapes := []shape{
		{"2 001 headings", xlsxtest.Wide("Virtual machines", heads, 2_000-len(heads)+1, 0, 0), "2 000 columns"},
		{"a row of 2 001 cells", xlsxtest.Wide("Virtual machines", heads, 0, 1, 2_001), "2 000 columns"},
	}
	accepted := []shape{{name: "2 000 headings", data: xlsxtest.Wide("Virtual machines", heads, 2_000-len(heads), 1, 2_000)}}
	if !xlsxtest.Race { // millions of cells are several times slower to read with the race detector
		shapes = append(shapes,
			shape{"1.2 million headings", xlsxtest.Wide("Virtual machines", heads, 1_200_000, 0, 0), "2 000 columns"},
			shape{"3.5 million cells in a row", xlsxtest.Wide("Virtual machines", heads, 0, 1, 3_500_000), "2 000 columns"},
			shape{"1.2 million and one cells in all", xlsxtest.Wide("Virtual machines", heads, 0, 5_000, 241), "cells in all"})
		accepted = append(accepted, shape{name: "1.2 million cells in all", data: xlsxtest.Wide("Virtual machines", heads, 0, 5_000, 240)})
	}
	for _, c := range shapes {
		_, err := workbookdiff.Read(c.data)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", c.name, err, c.want)
		}
	}
	for _, c := range accepted {
		if _, err := workbookdiff.Read(c.data); err != nil {
			t.Errorf("%s: %v", c.name, err)
		}
	}
}

// ---- the answer of a comparison is bounded ----

// changedBooks are two books of vms VMs with the same UIDs, columns headings of chars characters
// each, and every cell 1 in the old and 2 in the new: every cell of every VM is a change.
func changedBooks(t *testing.T, columns, chars, vms int) (*workbookdiff.Book, *workbookdiff.Book) {
	t.Helper()
	heads := []string{header(t, "name"), header(t, "uid")}
	read := func(value string) *workbookdiff.Book {
		data := xlsxtest.Changed("Virtual machines", heads, columns, chars, vms, value)
		b, err := workbookdiff.Read(data)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	return read("1"), read("2")
}

func TestAnAnswerListsAtMostSomeChangesOfSomeVMsAndSaysHowManyMore(t *testing.T) {
	columns, vms, listed := 2000, 600, 500
	if xlsxtest.Race {
		columns, vms, listed = 200, 60, 50 // a million cells are several times slower to read with the race detector
	}
	old, now := changedBooks(t, columns, 100, vms)
	lim := workbookdiff.Limits{ChangedVMs: listed, ChangesPerVM: 50, ValueChars: 200, NameChars: 100, Ambiguous: 500}
	r := workbookdiff.CompareWithin(old, now, lim)
	if len(r.Changed) != vms {
		t.Fatalf("%d VMs changed, want %d", len(r.Changed), vms)
	}
	kept, more := 0, 0
	for i, c := range r.Changed {
		if i >= listed {
			if len(c.Changes) != 0 {
				t.Fatalf("VM %d of %d carries %d changes; only the first %d are listed", i, vms, len(c.Changes), listed)
			}
			continue
		}
		if len(c.Changes) != 50 || c.More != columns-2-50 {
			t.Fatalf("VM %d lists %d changes and says %d more; want 50 and %d", i, len(c.Changes), c.More, columns-2-50)
		}
		for _, ch := range c.Changes {
			if len([]rune(ch.Column)) > 100+len("… [1000 characters]") {
				t.Fatalf("a column name of %d characters", len(ch.Column))
			}
		}
		kept += len(c.Changes)
		more += c.More
	}
	if r.MoreChanges != more || more != listed*(columns-2-50) {
		t.Errorf("the result says %d more changes, the VMs say %d, want %d", r.MoreChanges, more, listed*(columns-2-50))
	}
	if kept != listed*50 {
		t.Errorf("%d changes kept, want %d", kept, listed*50)
	}
}

func TestWithNoLimitsEveryChangeIsListedAsTheCommandNeeds(t *testing.T) {
	old, now := changedBooks(t, 30, 8, 5)
	r := workbookdiff.Compare(old, now)
	if len(r.Changed) != 5 || len(r.Changed[0].Changes) != 28 || r.Changed[0].More != 0 || r.MoreChanges != 0 {
		t.Errorf("%d VMs, %d changes of the first, %d more", len(r.Changed), len(r.Changed[0].Changes), r.MoreChanges)
	}
}

func TestMoreAmbiguousUIDsThanTheLimitAreCountedAndNotAllListed(t *testing.T) {
	heads := []string{header(t, "name"), header(t, "uid")}
	data := xlsxtest.Duplicated("Virtual machines", heads, 700)
	b, err := workbookdiff.Read(data)
	if err != nil {
		t.Fatal(err)
	}
	r := workbookdiff.CompareWithin(b, b, workbookdiff.Limits{Ambiguous: 500})
	if len(r.Ambiguous) != 500 || r.MoreAmbiguous != 2*700-500 {
		t.Errorf("%d listed and %d more, want 500 and %d", len(r.Ambiguous), r.MoreAmbiguous, 2*700-500)
	}
}

// A cluster name and a cluster ID are text from the file, and the answer carries each of them four times
// (the two sides, each as a field and in the warning). With a limit they are cut like every other name,
// and the clusters are still told apart on the whole of the text: two that differ only after the cut
// are warned about.
func TestAClusterNameAndIDAreCutInTheAnswerAndComparedWhole(t *testing.T) {
	heads := []string{header(t, "name"), header(t, "uid")}
	book := func(cluster, uid string) *workbookdiff.Book {
		b, err := workbookdiff.Read(xlsxtest.Changed("Virtual machines", heads, 3, 5, 2, "1"))
		if err != nil {
			t.Fatal(err)
		}
		b.Cluster, b.ClusterUID = cluster, uid
		return b
	}
	long := strings.Repeat("c", 1<<20)
	lim := workbookdiff.Limits{ChangedVMs: 500, ChangesPerVM: 50, ValueChars: 200, NameChars: 100, Ambiguous: 500}
	r := workbookdiff.CompareWithin(book(long+"a", long+"1"), book(long+"b", long+"2"), lim)
	if len(r.Warnings) != 1 {
		t.Fatalf("clusters that differ after the cut were not warned about: %q", r.Warnings)
	}
	const most = 100 + len("… [1048577 characters]")
	for _, got := range []string{r.Old.Cluster, r.Old.ClusterUID, r.New.Cluster, r.New.ClusterUID} {
		if len(got) > most || !strings.Contains(got, "[1048577 characters]") {
			t.Errorf("a cluster field of %d bytes: %.60s", len(got), got)
		}
	}
	if len(r.Warnings[0]) > 4*most+300 {
		t.Errorf("the warning is %d bytes", len(r.Warnings[0]))
	}
	whole := workbookdiff.Compare(book(long+"a", long+"1"), book(long+"b", long+"2"))
	if len(whole.Old.Cluster) != len(long)+1 || len(whole.Warnings[0]) < 4*len(long) {
		t.Errorf("with no limits the cluster is cut: %d bytes", len(whole.Old.Cluster))
	}
	same := workbookdiff.CompareWithin(book(long+"a", long+"1"), book(long+"a", long+"1"), lim)
	if len(same.Warnings) != 0 {
		t.Errorf("the same cluster was warned about: %q", same.Warnings)
	}
}
