package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/neil1taylor/virtlens/internal/workbookdiff"
	"github.com/neil1taylor/virtlens/internal/xlsxworker"
)

const (
	diffPath = "/api/v1/workbook-diff"
	// diffListLimit is the most VMs of each list the answer carries. The counts are of the whole.
	diffListLimit = 500
)

// diffLimits bound the answer, in the words of the API: 500 VMs of each list, 50 changes of each changed
// VM, 200 characters of a value, 100 of a column name, 500 ambiguous UIDs. What is not listed is counted
// and the answer says how many (moreChanges, more of each VM, moreAmbiguous). The limits count
// characters, and a character can be more than one byte in the answer, so the answer is also held to
// diffAnswerBytes of JSON as it is sent: when the lists come to more, the last changed VMs, then the last
// removed and added ones, are left out and truncated says so. With ordinary text the most an answer can
// be is about 22 MiB (500 changed VMs of 50 changes: 119 + 2 x 219 characters and 60 of JSON, 1 000
// added and removed VMs of 3 000 characters, and the column lists), so nothing is left out for it.
var diffLimits = workbookdiff.Limits{ChangedVMs: diffListLimit, ChangesPerVM: 50, ValueChars: 200, NameChars: 100, Ambiguous: 500}

// diffAnswerBytes is the most JSON the lists of an answer may hold; what the answer holds besides the
// lists (the column names, the issues, the ambiguous UIDs) is each bounded by its own limit.
const diffAnswerBytes = 24 << 20

// encodeAnswer is v as the answer is sent. HTML characters are not escaped: Go writes "<", ">" and "&"
// as six bytes each unless told not to, which made an answer of 22 MiB 74 MiB. The answer is JSON read by
// the page, never put in HTML by the server.
func encodeAnswer(v any) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	err := enc.Encode(v)
	return b.Bytes(), err
}

func encodedSize(v any) int {
	b, _ := encodeAnswer(v)
	return len(b)
}

// encodedSizes is the bytes of JSON of each item, and the comma after it.
func encodedSizes[T any](l []T) []int {
	out := make([]int, len(l))
	for i := range l {
		out[i] = encodedSize(l[i]) + 1
	}
	return out
}

// fit leaves out the last changed VMs, then the last removed and added ones, until the lists come to at
// most limit bytes of JSON, and keeps moreChanges the changes of the VMs still listed.
func (r *diffResponse) fit(limit int) {
	rest := *r
	rest.Added, rest.Removed, rest.Changed = []workbookdiff.VM{}, []workbookdiff.VM{}, []workbookdiff.Changed{}
	total := encodedSize(rest)
	added, removed, changed := encodedSizes(r.Added), encodedSizes(r.Removed), encodedSizes(r.Changed)
	for _, l := range [][]int{added, removed, changed} {
		for _, n := range l {
			total += n
		}
	}
	for total > limit && len(r.Changed) > 0 {
		total -= changed[len(changed)-1]
		changed = changed[:len(changed)-1]
		r.MoreChanges -= r.Changed[len(r.Changed)-1].More
		r.Changed = r.Changed[:len(r.Changed)-1]
		r.Truncated.Changed = true
	}
	for total > limit && len(r.Removed) > 0 {
		total -= removed[len(removed)-1]
		removed = removed[:len(removed)-1]
		r.Removed = r.Removed[:len(r.Removed)-1]
		r.Truncated.Removed = true
	}
	for total > limit && len(r.Added) > 0 {
		total -= added[len(added)-1]
		added = added[:len(added)-1]
		r.Added = r.Added[:len(r.Added)-1]
		r.Truncated.Added = true
	}
}

// diffSide is what the answer says about one uploaded workbook.
type diffSide struct {
	FileName string `json:"fileName"`
	workbookdiff.Side
}

type diffSummary struct {
	Added     int `json:"added"`
	Removed   int `json:"removed"`
	Changed   int `json:"changed"`
	Unchanged int `json:"unchanged"`
}

type diffTruncated struct {
	Added   bool `json:"added"`
	Removed bool `json:"removed"`
	Changed bool `json:"changed"`
}

type diffResponse struct {
	Old         diffSide                   `json:"old"`
	New         diffSide                   `json:"new"`
	Summary     diffSummary                `json:"summary"`
	Added       []workbookdiff.VM          `json:"added"`
	Removed     []workbookdiff.VM          `json:"removed"`
	Changed     []workbookdiff.Changed     `json:"changed"`
	ListLimit   int                        `json:"listLimit"`
	Truncated   diffTruncated              `json:"truncated"`
	Compared    []string                   `json:"compared"`
	OnlyOld     []string                   `json:"onlyOld"`
	OnlyNew     []string                   `json:"onlyNew"`
	NotCompared []workbookdiff.NotCompared `json:"notCompared"`
	Ambiguous   []workbookdiff.Ambiguous   `json:"ambiguous"`
	Warnings    []string                   `json:"warnings"`
	// MoreChanges is the changes of the listed VMs that are not listed; MoreAmbiguous the ambiguous UIDs not listed.
	MoreChanges   int `json:"moreChanges,omitempty"`
	MoreAmbiguous int `json:"moreAmbiguous,omitempty"`
}

// cut is the first limit items of a list, never nil.
func cut[T any](l []T, limit int) ([]T, bool) {
	if len(l) > limit {
		return l[:limit], true
	}
	if l == nil {
		return []T{}, false
	}
	return l, false
}

func answerOf(r *workbookdiff.Result, oldName, newName string) diffResponse {
	side := func(name string, s workbookdiff.Side) diffSide {
		s.Issues, _ = cut(s.Issues, len(s.Issues))
		return diffSide{FileName: name, Side: s}
	}
	out := diffResponse{
		Old: side(oldName, r.Old), New: side(newName, r.New),
		Summary:   diffSummary{len(r.Added), len(r.Removed), len(r.Changed), r.Unchanged},
		ListLimit: diffListLimit,
	}
	out.Added, out.Truncated.Added = cut(r.Added, diffListLimit)
	out.Removed, out.Truncated.Removed = cut(r.Removed, diffListLimit)
	out.Changed, out.Truncated.Changed = cut(r.Changed, diffListLimit)
	out.Compared, _ = cut(r.Compared, len(r.Compared))
	out.OnlyOld, _ = cut(r.OnlyOld, len(r.OnlyOld))
	out.OnlyNew, _ = cut(r.OnlyNew, len(r.OnlyNew))
	out.NotCompared, _ = cut(r.NotCompared, len(r.NotCompared))
	out.Ambiguous, _ = cut(r.Ambiguous, len(r.Ambiguous))
	out.Warnings, _ = cut(r.Warnings, len(r.Warnings))
	out.MoreChanges, out.MoreAmbiguous = r.MoreChanges, r.MoreAmbiguous
	return out
}

// workbookDiff compares two VirtLens workbooks the caller uploads. It never
// reads the cluster, and keeps nothing: each file is read in memory as it
// arrives, and only the answer is sent back. A GET hands out the CSRF token.
func workbookDiff(state *checkState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sess := sessionIn(r)
		if r.Method != http.MethodPost {
			writeJSON(w, map[string]string{"csrfToken": state.csrf(sess)})
			return
		}
		if !state.csrfOK(r, sess) {
			writeError(w, http.StatusForbidden, "The request was refused. Reload the page and try again.")
			return
		}
		// The same places to receive and the same parsing slot as the migration check: a
		// workbook is a zip that expands in memory. Both files are received in full before
		// the slot is taken.
		release, ok := state.admit(w, sess)
		if !ok {
			return
		}
		defer release()
		defer state.limitBodyTime(w)()
		r.Body = http.MaxBytesReader(w, r.Body, 2*maxUpload+(1<<20))
		mr, err := r.MultipartReader()
		if err != nil {
			writeError(w, http.StatusBadRequest, "Send the two workbooks as a multipart form with the files in parts named old and new.")
			return
		}
		files := map[string][]byte{}
		names := map[string]string{}
		for {
			part, err := mr.NextPart()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				diffReadFailed(w, err)
				return
			}
			which := part.FormName()
			if which != "old" && which != "new" {
				continue
			}
			if files[which] != nil {
				writeError(w, http.StatusBadRequest, fmt.Sprintf("The %s workbook was sent twice.", which))
				return
			}
			names[which] = displayName(part.FileName())
			data, err := readPart(part, r.ContentLength-int64(len(files["old"])+len(files["new"])))
			if err != nil {
				diffReadFailed(w, err)
				return
			}
			if len(data) > maxUpload {
				writeError(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("The %s workbook is larger than 50 MB. Compare workbooks of one cluster each.", which))
				return
			}
			files[which] = data
		}
		for _, which := range []string{"old", "new"} {
			if files[which] == nil {
				writeError(w, http.StatusBadRequest, fmt.Sprintf("No file came for the %s workbook. Send both workbooks, in parts named old and new.", which))
				return
			}
		}
		slot, ok := state.waitForSlot(w, r)
		if !ok {
			return
		}
		oldBook, newBook, err := state.parser.NativePair(r.Context(), files["old"], files["new"])
		if err != nil {
			slot()
			prefix := ""
			var in *xlsxworker.Of
			var unavailable *xlsxworker.Unavailable
			if errors.As(err, &in) && !errors.As(err, &unavailable) {
				which := []string{"old", "new"}[in.Index]
				prefix = fmt.Sprintf("The %s workbook (%s) cannot be compared. ", which, names[which])
			}
			readFailed(w, err, prefix)
			return
		}
		clear(files) // the received bytes are not needed again
		// The comparison and the building of its answer are made while the slot is held, so that one
		// of them at a time holds the two books and the answer; the answer is then written from bytes.
		built := answerOf(workbookdiff.CompareWithin(oldBook, newBook, diffLimits), names["old"], names["new"])
		built.fit(diffAnswerBytes)
		answer, err := encodeAnswer(built)
		slot()
		if err != nil {
			writeError(w, http.StatusInternalServerError, "The answer could not be made.")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(answer)
	}
}

// diffReadFailed answers a request whose body could not be read, saying which
// limit a request over the whole cap went over.
func diffReadFailed(w http.ResponseWriter, err error) {
	var big *http.MaxBytesError
	if errors.As(err, &big) {
		writeError(w, http.StatusRequestEntityTooLarge, "The request is larger than 101 MiB, which is more than one comparison takes: two workbooks of at most 50 MB each. Compare workbooks of one cluster each.")
		return
	}
	writeError(w, http.StatusBadRequest, "The upload could not be read.")
}
