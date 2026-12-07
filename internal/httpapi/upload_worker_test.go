package httpapi_test

import (
	"encoding/json"
	"net/http/httptest"
	"runtime/debug"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/httpapi"
	"github.com/neil1taylor/virtlens/internal/tables"
	"github.com/neil1taylor/virtlens/internal/xlsxguard/xlsxtest"
	"github.com/neil1taylor/virtlens/internal/xlsxworker"
	"github.com/neil1taylor/virtlens/internal/xlsxworker/workertest"
)

// workerServer is a server that reads uploaded workbooks in a child process whose
// memory is limited to 700 MiB, and (with noGuard) whose child does not run the counting check.
func workerServer(t *testing.T, variant string) *httptest.Server {
	t.Helper()
	workertest.RequireLimited(t, xlsxworker.Limited)
	srv := httptest.NewServer(httpapi.New(httpapi.Config{
		Static: fstest.MapFS{"index.html": {Data: []byte("x")}}, Cluster: demo.Cluster(), Snapshot: demo.Snapshot(),
		WorkbookReader: &xlsxworker.Process{Exe: workertest.Build(t, variant), MemoryLimit: 700 << 20, Timeout: 40 * time.Second},
	}))
	t.Cleanup(srv.Close)
	return srv
}

// With the counting check off, a hostile workbook still costs the server a 413 and a plain
// sentence, on both routes, and the server is healthy afterwards: the child is the safety net.
func TestWithTheCheckOffAHostileWorkbookIsStillRefusedWith413OnBothRoutes(t *testing.T) {
	srv := workerServer(t, workertest.NoGuard)
	token := diffToken(t, srv.URL)
	good := demoWorkbookBytes(t)
	files := map[string][]byte{
		"nested": xlsxtest.NestedBomb(20_000_000), "comment": xlsxtest.CommentBomb(180), "cdata": xlsxtest.CDATABomb(180),
		"namespaces": xlsxtest.NamespaceBomb(60_000), "duplicate": xlsxtest.DuplicateEntryBomb(30_000_000),
	}
	if xlsxtest.Race { // each shape costs a child 10 seconds or more; with the race detector on a busy machine, too long
		files = map[string][]byte{"nested": files["nested"], "duplicate": files["duplicate"]}
	}
	for name, bad := range files {
		var r resp
		s := xlsxtest.Measure(func() { r = upload(t, srv.URL, bad, withCSRF(token)) })
		if r.StatusCode != 413 || !strings.Contains(string(r.Body), "memory and time limits") {
			t.Errorf("%s, migration check: %d %.200s", name, r.StatusCode, r.Body)
		}
		if s.Peak > 3*uint64(len(bad))+96<<20 {
			t.Errorf("%s: the server held %d MiB", name, s.Peak>>20)
		}
		if name == "duplicate" {
			continue // the comparison refuses a repeated part name itself, before the child
		}
		// A VirtLens workbook has the Virtual machines sheet: the same bombs, as that sheet.
		r = postDiff(t, srv.URL, good, bad, withCSRF(token))
		if r.StatusCode != 400 && r.StatusCode != 413 {
			t.Errorf("%s, comparison: %d %.200s", name, r.StatusCode, r.Body)
		}
	}
	if r := upload(t, srv.URL, rvtoolsFile(t, "a"), withCSRF(token)); r.StatusCode != 200 {
		t.Errorf("after the bombs a good file got %d %.200s", r.StatusCode, r.Body)
	}
	if r := postDiff(t, srv.URL, good, good, withCSRF(token)); r.StatusCode != 200 {
		t.Errorf("after the bombs a good pair got %d %.200s", r.StatusCode, r.Body)
	}
}

func TestWithTheCheckOnTheSameWorkbooksAreRefusedWithAReasonByTheChild(t *testing.T) {
	srv := workerServer(t, workertest.Plain)
	token := diffToken(t, srv.URL)
	for name, bad := range map[string][]byte{"nested": xlsxtest.NestedBomb(20_000_000), "comment": xlsxtest.CommentBomb(180), "duplicate": xlsxtest.DuplicateEntryBomb(30_000_000)} {
		r := upload(t, srv.URL, bad, withCSRF(token))
		if r.StatusCode != 400 || strings.Contains(string(r.Body), "memory and time limits") {
			t.Errorf("%s: %d %.200s", name, r.StatusCode, r.Body)
		}
	}
}

// What the child sends back is decoded by the server, and many small strings are several times
// larger decoded than sent. The shapes that once made the server hold 540 to 640 MiB are refused
// by the child, and the largest book that is accepted costs the server what the sizing allows.
func headerOf(t testing.TB, key string) string {
	t.Helper()
	vms, _ := tables.Get("vms")
	for _, c := range vms.Columns {
		if c.Key == key {
			return tables.HeaderOf(c)
		}
	}
	t.Fatalf("no column %q", key)
	return ""
}

func TestWhatTheChildSendsBackCannotMakeTheServerHoldMuchMore(t *testing.T) {
	srv := workerServer(t, workertest.Plain)
	token := diffToken(t, srv.URL)
	heads := []string{headerOf(t, "name"), headerOf(t, "uid")}
	for name, bad := range map[string][]byte{
		"1.2 million headings":       xlsxtest.Wide("Virtual machines", heads, 1_200_000, 1, 2),
		"3.5 million cells in a row": xlsxtest.Wide("Virtual machines", heads, 0, 1, 3_500_000),
	} {
		var r resp
		s := xlsxtest.Measure(func() { r = postDiff(t, srv.URL, bad, bad, withCSRF(token)) })
		t.Logf("%s: %d, server and client heap %d MiB", name, r.StatusCode, s.Peak>>20)
		if r.StatusCode != 400 || !strings.Contains(string(r.Body), "2 000 columns") {
			t.Errorf("%s: %d %.200s", name, r.StatusCode, r.Body)
		}
		if s.Peak > 96<<20 {
			t.Errorf("%s: the server held %d MiB", name, s.Peak>>20)
		}
	}
	if xlsxtest.Race {
		return // the largest book takes two children 10 seconds each and a decode that the race detector slows
	}
	widest := xlsxtest.Wide("Virtual machines", heads, 0, 5_000, 240) // 1.2 million cells: the most a book may hold
	var r resp
	s := xlsxtest.Measure(func() { r = postDiff(t, srv.URL, widest, widest, withCSRF(token)) })
	t.Logf("the largest book that is accepted, twice: %d, heap %d MiB", r.StatusCode, s.Peak>>20)
	if r.StatusCode != 200 {
		t.Errorf("%d %.200s", r.StatusCode, r.Body)
	}
	if s.Peak > 200<<20 {
		t.Errorf("two books of 1.2 million cells made the server hold %d MiB", s.Peak>>20)
	}
}

// A child that cannot be started (the system is out of processes for a moment) is not about the file: 503
// and "try again", with Retry-After, on both routes, and not the sentence about memory and time.
func TestWhenNoChildCanBeStartedTheAnswerIs503AndTryAgain(t *testing.T) {
	srv := httptest.NewServer(httpapi.New(httpapi.Config{
		Static: fstest.MapFS{"index.html": {Data: []byte("x")}}, Cluster: demo.Cluster(), Snapshot: demo.Snapshot(),
		WorkbookReader: &xlsxworker.Process{Exe: "/nonexistent/virtlens", Timeout: time.Second},
	}))
	t.Cleanup(srv.Close)
	token := diffToken(t, srv.URL)
	for name, r := range map[string]resp{
		"migration check": upload(t, srv.URL, rvtoolsFile(t, "a"), withCSRF(token)),
		"comparison":      postDiff(t, srv.URL, demoWorkbookBytes(t), demoWorkbookBytes(t), withCSRF(token)),
	} {
		if r.StatusCode != 503 || r.Header.Get("Retry-After") == "" || !strings.Contains(string(r.Body), "Try again in a moment") || strings.Contains(string(r.Body), "memory and time") {
			t.Errorf("%s: %d %s %.200s", name, r.StatusCode, r.Header.Get("Retry-After"), r.Body)
		}
	}
}

// The answer of a comparison is bounded, and the server holds the books and the answer of one
// comparison at a time. Every cell of every VM changes, in columns of long names: the answer was
// 1 GB and the server 2.7 GiB resident before the changes listed were limited.
func TestTheAnswerOfAComparisonWhereEveryCellChangesIsBoundedAndSaysWhatItLeftOut(t *testing.T) {
	liveHeap(t)
	srv := workerServer(t, workertest.Plain)
	token := diffToken(t, srv.URL)
	heads := []string{headerOf(t, "name"), headerOf(t, "uid")}
	shapes := []int{1000, 255, 100}
	if xlsxtest.Race {
		shapes = shapes[:1] // reading a million cells and decoding them is several times slower with the race detector
	}
	for _, chars := range shapes {
		old := xlsxtest.Changed("Virtual machines", heads, 2000, chars, 600, "1")
		now := xlsxtest.Changed("Virtual machines", heads, 2000, chars, 600, "2")
		var r resp
		s := xlsxtest.Measure(func() { r = postDiff(t, srv.URL, old, now, withCSRF(token)) })
		t.Logf("%d-character column names: %d, answer %d KiB, server and client heap %d MiB", chars, r.StatusCode, len(r.Body)>>10, s.Peak>>20)
		if r.StatusCode != 200 {
			t.Fatalf("%d %.200s", r.StatusCode, r.Body)
		}
		if len(r.Body) > answerBoundMiB<<20 {
			t.Errorf("%d-character names: the answer is %d MiB; the bound is %d", chars, len(r.Body)>>20, answerBoundMiB)
		}
		var got struct {
			Summary struct{ Changed int }
			Changed []struct {
				Changes []struct{ Column string }
				More    int
			}
			MoreChanges int
		}
		if err := json.Unmarshal(r.Body, &got); err != nil {
			t.Fatal(err)
		}
		if got.Summary.Changed != 600 || len(got.Changed) != 500 || len(got.Changed[0].Changes) != 50 || got.Changed[0].More != 1998-50 || got.MoreChanges != 500*(1998-50) {
			t.Errorf("%d-character names: %d changed, %d listed, %d changes of the first and %d more, %d more in all", chars, got.Summary.Changed, len(got.Changed), len(got.Changed[0].Changes), got.Changed[0].More, got.MoreChanges)
		}
		if s.Peak > (booksAllowanceMiB+answerBoundMiB*2)<<20 {
			t.Errorf("%d-character names: the server held %d MiB; the sizing allows %d for books and answer", chars, s.Peak>>20, booksAllowanceMiB+answerBoundMiB*2)
		}
	}
}

// The bounds the test above uses; internal/httpapi's sizing test holds the same numbers.
const (
	answerBoundMiB    = 24
	booksAllowanceMiB = 150
)

// The bound is of the bytes of the answer as they are sent, not of characters: Go's JSON writes "<" as
// six bytes unless told not to, and U+2028 as six bytes always. Two files of 500 VMs of 50 changes, with
// column names of 100 characters and values of 200 that are all of one such character, made an answer of
// 74 MB and a server of 415 MiB when the bound was counted in characters.
func TestTheAnswerOfAComparisonIsBoundedInBytesWhateverTheCharacters(t *testing.T) {
	liveHeap(t)
	srv := workerServer(t, workertest.Plain)
	token := diffToken(t, srv.URL)
	heads := []string{headerOf(t, "name"), headerOf(t, "uid")}
	for _, c := range []struct{ name, xml string }{
		{"less-than", "&lt;"},
		{"greater-than", "&gt;"},
		{"ampersand", "&amp;"},
		{"line separator", "\u2028"},
	} {
		value := strings.Repeat(c.xml, 199)
		old := xlsxtest.ChangedFilled("Virtual machines", heads, 52, 100, c.xml, 500, value+"1")
		now := xlsxtest.ChangedFilled("Virtual machines", heads, 52, 100, c.xml, 500, value+"2")
		var r resp
		s := xlsxtest.Measure(func() { r = postDiff(t, srv.URL, old, now, withCSRF(token)) })
		t.Logf("%s: %d, answer %d KiB, server and client heap %d MiB", c.name, r.StatusCode, len(r.Body)>>10, s.Peak>>20)
		if r.StatusCode != 200 {
			t.Fatalf("%s: %d %.200s", c.name, r.StatusCode, r.Body)
		}
		if len(r.Body) > answerBoundMiB<<20 {
			t.Errorf("%s: the answer is %d MiB; the bound is %d", c.name, len(r.Body)>>20, answerBoundMiB)
		}
		if c.name != "line separator" && (strings.Contains(string(r.Body), `\u003`) || strings.Contains(string(r.Body), `\u0026`)) {
			t.Errorf("%s: the answer writes the character as six bytes", c.name)
		}
		var got struct {
			Summary     struct{ Changed int }
			Truncated   struct{ Changed bool }
			Changed     []struct{ More int }
			MoreChanges int
		}
		if err := json.Unmarshal(r.Body, &got); err != nil {
			t.Fatal(err)
		}
		more := 0
		for _, c := range got.Changed {
			more += c.More
		}
		if got.Summary.Changed != 500 || more != got.MoreChanges || (len(got.Changed) < 500) != got.Truncated.Changed {
			t.Errorf("%s: %d changed, %d listed, truncated %v, moreChanges %d against %d in the listed VMs", c.name, got.Summary.Changed, len(got.Changed), got.Truncated.Changed, got.MoreChanges, more)
		}
		// The heap measured is the server's and this client's, which reads the answer into a buffer that grows.
		if allowed := booksAllowanceMiB + answerBoundMiB*4; s.Peak > uint64(allowed)<<20 {
			t.Errorf("%s: the server and client held %d MiB; the sizing allows %d for books and answer and the client's copy", c.name, s.Peak>>20, allowed)
		}
	}
}

// A value of 5 000 characters is cut to the limit of 200 and says how long it was, in the answer the
// server sends.
func TestAValueOfFiveThousandCharactersIsCutInTheAnswer(t *testing.T) {
	srv := workerServer(t, workertest.Plain)
	token := diffToken(t, srv.URL)
	heads := []string{headerOf(t, "name"), headerOf(t, "uid")}
	long := strings.Repeat("v", 5000)
	r := postDiff(t, srv.URL, xlsxtest.Changed("Virtual machines", heads, 5, 20, 3, long+"1"), xlsxtest.Changed("Virtual machines", heads, 5, 20, 3, long+"2"), withCSRF(token))
	if r.StatusCode != 200 {
		t.Fatalf("%d %.200s", r.StatusCode, r.Body)
	}
	var got struct {
		Changed []struct{ Changes []struct{ Old, New string } }
	}
	if err := json.Unmarshal(r.Body, &got); err != nil || len(got.Changed) != 3 {
		t.Fatalf("%v %.200s", err, r.Body)
	}
	c := got.Changed[0].Changes[0]
	for _, v := range []string{c.Old, c.New} {
		if len(v) > 300 || !strings.Contains(v, "[5001 characters]") {
			t.Errorf("a value of 5001 characters came back as %d bytes: %.80s", len(v), v)
		}
	}
}

// liveHeap makes the collector run often for the rest of the test, so that the heap Measure sees is
// close to what is live and not what garbage the pacing of one run happened to leave: the sizing is a
// sum of live memory (the collector's soft limit keeps the process from taking more than that for long).
func liveHeap(t *testing.T) {
	t.Helper()
	was := debug.SetGCPercent(10)
	t.Cleanup(func() { debug.SetGCPercent(was) })
}

// The books of a comparison are held by the server as the child sent them back, up to xlsxworker.MaxOutput
// of JSON each, and the server decodes them from a buffer of that size. The text of a book is then
// the worst of what a book can hold: a character of text is one byte decoded and one in the JSON when it is
// ASCII, and the most characters that are several bytes in the JSON (line separators) are three bytes
// decoded and six in the JSON. Each shape here is of the most rows and columns and as much text as one
// reply may hold, so it fails if the reply limit is raised without the sizing. The server held 250 MiB
// above idle for such books before this was measured: garbage, since the live part, which is
// what the sizing sums, was 143 MiB.
func TestTheServerHoldsWhatTheSizingAllowsForTheBooksOfTheWorstText(t *testing.T) {
	if xlsxtest.Race {
		t.Skip("two books of a million cells take the race detector minutes")
	}
	liveHeap(t)
	srv := workerServer(t, workertest.Plain)
	token := diffToken(t, srv.URL)
	heads := []string{headerOf(t, "name"), headerOf(t, "uid")}
	const (
		columns, vms, longCols, valueChars = 100, 10_000, 98, 200
		plainBookJSON                      = 11 << 20 // the JSON of a book of 10 000 x 100 short cells, and a margin
	)
	for _, c := range []struct {
		name, filler string
		jsonPerChar  int
	}{{"line separators", "\u2028", 6}, {"ASCII", "x", 1}} {
		longCells := (xlsxworker.MaxOutput - plainBookJSON) / (valueChars * c.jsonPerChar)
		longRows := longCells/longCols + 1
		old := xlsxtest.Texty("Virtual machines", heads, columns, vms, 40, 100, longRows, longCols, valueChars, c.filler, "1")
		now := xlsxtest.Texty("Virtual machines", heads, columns, vms, 40, 100, longRows, longCols, valueChars, c.filler, "2")
		var r resp
		s := xlsxtest.Measure(func() { r = postDiff(t, srv.URL, old, now, withCSRF(token)) })
		t.Logf("%s, %d rows of text: %d, answer %d KiB, server and client heap %d MiB", c.name, longRows, r.StatusCode, len(r.Body)>>10, s.Peak>>20)
		if r.StatusCode != 200 {
			t.Fatalf("%s: %d %.200s", c.name, r.StatusCode, r.Body)
		}
		if allowed := booksAllowanceMiB + answerBoundMiB*2; s.Peak > uint64(allowed)<<20 {
			t.Errorf("%s: the server and client held %d MiB live; the sizing allows %d for books and answer", c.name, s.Peak>>20, allowed)
		}
	}
}

// The cluster's name and ID are in the answer four times each, and a cell may be made of many runs of
// text, each within the limit of one run. A cluster name of eight runs of 1 MiB made an answer of 64 MB and
// a server of 350 MiB over idle when the answer's bound did not count on them. The check refuses such a cell;
// with the check off the answer cuts the name, so the bound holds without it.
func TestAClusterNameOfManyRunsIsRefusedAndWithTheCheckOffCutInTheAnswer(t *testing.T) {
	heads := []string{headerOf(t, "name"), headerOf(t, "uid"), tables.ClusterColumnLabel}
	old := xlsxtest.RichLast("Virtual machines", heads, 8, 1<<20-1024, 'a')
	now := xlsxtest.RichLast("Virtual machines", heads, 8, 1<<20-1024, 'b')

	srv := workerServer(t, workertest.Plain)
	r := postDiff(t, srv.URL, old, now, withCSRF(diffToken(t, srv.URL)))
	if r.StatusCode != 400 || !strings.Contains(string(r.Body), "1 MiB of text") {
		t.Errorf("with the check on: %d %.200s", r.StatusCode, r.Body)
	}

	liveHeap(t)
	srv = workerServer(t, workertest.NoGuard)
	token := diffToken(t, srv.URL)
	s := xlsxtest.Measure(func() { r = postDiff(t, srv.URL, old, now, withCSRF(token)) })
	t.Logf("with the check off: %d, answer %d KiB, server and client heap %d MiB", r.StatusCode, len(r.Body)>>10, s.Peak>>20)
	if r.StatusCode != 200 {
		t.Fatalf("%d %.200s", r.StatusCode, r.Body)
	}
	if len(r.Body) > 64<<10 {
		t.Errorf("the answer is %d KiB for two books of one VM", len(r.Body)>>10)
	}
	var got struct {
		Old, New struct{ Cluster string }
		Warnings []string
	}
	if err := json.Unmarshal(r.Body, &got); err != nil || len(got.Warnings) != 1 || !strings.Contains(got.Old.Cluster, "characters]") {
		t.Errorf("%v: the cluster name is not cut, or the clusters are not told apart: %.100s", err, r.Body)
	}
	if allowed := booksAllowanceMiB + answerBoundMiB*2; s.Peak > uint64(allowed)<<20 {
		t.Errorf("the server and client held %d MiB; the sizing allows %d", s.Peak>>20, allowed)
	}
}
