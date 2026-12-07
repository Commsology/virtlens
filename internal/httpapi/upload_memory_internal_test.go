package httpapi

import (
	"os"
	"strconv"
	"strings"
	"testing"

	"sigs.k8s.io/yaml"

	"github.com/neil1taylor/virtlens/internal/workbookdiff"
	"github.com/neil1taylor/virtlens/internal/xlsxworker"
)

// What the pod holds, in MiB, measured on Linux (docs/manual/limits-and-sizing.md has the method and
// the numbers). The uploaded workbook is read in a child process whose memory is limited, so the
// pod holds the server, the bodies it is receiving, the books it got back, and one child.
const (
	// measuredWorstChildMiB is the most resident memory one child took to read one file of the
	// largest the check accepts (750 000 shared strings, 66 MiB expanded): 407, rounded up.
	measuredWorstChildMiB = 420
	// receivePlaceMiB is what the server held above idle to receive the two 49 MB files of a
	// comparison: parent resident 285 against 72 idle, rounded up.
	receivePlaceMiB = 220
	// booksMiB is what the server may hold of the two books a comparison gets back, with the
	// buffer the decoder reads one reply into. A book is at most workbookdiff.MaxBookCells cells,
	// each a string header of 16 bytes decoded however small the string (a cell of one character is
	// 4 bytes of JSON, so 4 times larger decoded, the worst), and at most xlsxworker.MaxOutput of
	// JSON, which holds the characters: 2 x (cells x 16 + 32 MiB) + 32 MiB = 132 MiB.
	booksMiB = 150
	// answerBoundMiB is the most JSON the answer of a comparison can be (diffAnswerBytes; the tests of the
	// worst shapes in upload_worker_test.go measure it); answerMiB is it and the structure it is made
	// from, which is about the same size again. The books and the answer are held together, while the slot is.
	answerBoundMiB = 24
	answerMiB      = 2 * answerBoundMiB
	// restOfTheProcessMiB is what the server needs besides uploads and snapshots: an idle
	// process measured 72, with sessions and the garbage collector's room.
	restOfTheProcessMiB = 150
	// headroomPercent is the share of the pod's limit that is left unused, so that a sum of
	// worst cases does not decide whether the kernel stops the pod.
	headroomPercent = 15
	// slackMiB is what is kept between the server's soft limit plus a child and the pod's limit.
	slackMiB = 100
)

type chartValues struct {
	Resources struct {
		Limits struct{ Memory string }
	}
	MigrationCheckMemoryMiB int
	MaxSnapshotMemoryMiB    int
	GoMemLimit              string
}

func readChartValues(t *testing.T) (v chartValues, limitMiB int) {
	t.Helper()
	raw, err := os.ReadFile("../../deploy/helm/virtlens/values.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := yaml.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(v.Resources.Limits.Memory, "Mi") {
		t.Fatalf("the pod's memory limit %q is not in Mi", v.Resources.Limits.Memory)
	}
	limitMiB, _ = strconv.Atoi(strings.TrimSuffix(v.Resources.Limits.Memory, "Mi"))
	return v, limitMiB
}

// placesMiB is what the places that receive bodies hold at the worst: the one that is being
// read has handed over its body and holds the books it gets back and the answer made from them (or
// still holds the body, while the child reads it), and every other place is receiving a full body.
func placesMiB() int {
	return (maxReceiving-1)*receivePlaceMiB + max(receivePlaceMiB, booksMiB+answerMiB)
}

// The pod's limit holds the server, its snapshots, its held uploads, its places to receive and one
// child reading the worst file, with 15% headroom. This is the sum of what was measured.
func TestTheServerAndOneChildReadingTheWorstFileFitTheChartsPodLimitWithHeadroom(t *testing.T) {
	v, limit := readChartValues(t)
	need := restOfTheProcessMiB + placesMiB() + v.MigrationCheckMemoryMiB + v.MaxSnapshotMemoryMiB + maxParsing*measuredWorstChildMiB
	room := limit * (100 - headroomPercent) / 100
	if need > room {
		t.Errorf("%d (server) + %d (places to receive) + %d (held uploads) + %d (snapshots) + %d slot(s) x %d (child) = %d MiB, over the %d MiB that %d%% headroom leaves of the %d MiB limit",
			restOfTheProcessMiB, placesMiB(), v.MigrationCheckMemoryMiB, v.MaxSnapshotMemoryMiB, maxParsing, measuredWorstChildMiB, need, room, headroomPercent, limit)
	}
}

// The server's soft memory limit leaves room for the child: the server and a child count against
// the pod together, and the sums count live memory only. The limit is computed from the chart's, not typed.
func TestTheServersSoftMemoryLimitLeavesRoomForAChildAndSlack(t *testing.T) {
	v, limit := readChartValues(t)
	if !strings.HasSuffix(v.GoMemLimit, "MiB") {
		t.Fatalf("goMemLimit %q is not in MiB", v.GoMemLimit)
	}
	goLimit, _ := strconv.Atoi(strings.TrimSuffix(v.GoMemLimit, "MiB"))
	childMiB := int(xlsxworker.DefaultMemoryLimit >> 20)
	if goLimit+childMiB > limit-slackMiB {
		t.Errorf("goMemLimit %d + a child's %d MiB is over the %d MiB limit less %d MiB of slack", goLimit, childMiB, limit, slackMiB)
	}
	if goLimit < limit-childMiB-slackMiB-100 {
		t.Errorf("goMemLimit %d MiB is far below %d, the limit less the child and the slack: the server's collector would work harder than it need", goLimit, limit-childMiB-slackMiB)
	}
}

// A child cannot take the pod down: its memory is limited, and with the limit and not the
// measure in its place the sum still fits the pod's limit (without the headroom).
func TestTheChildsMemoryLimitInPlaceOfItsMeasureStillFitsThePodLimit(t *testing.T) {
	v, limit := readChartValues(t)
	limitMiB := int(xlsxworker.DefaultMemoryLimit >> 20)
	need := restOfTheProcessMiB + placesMiB() + v.MigrationCheckMemoryMiB + v.MaxSnapshotMemoryMiB + maxParsing*limitMiB
	if need > limit {
		t.Errorf("%d MiB (the sum with a child at its %d MiB limit) is over the %d MiB pod limit", need, limitMiB, limit)
	}
}

func TestTheBooksAComparisonGetsBackFitTheAllowance(t *testing.T) {
	book := workbookdiff.MaxBookCells*16>>20 + xlsxworker.MaxOutput>>20
	if got := 2*book + xlsxworker.MaxOutput>>20; got > booksMiB {
		t.Errorf("two books of %d cells and %d MiB of JSON, and the decoder's buffer, are %d MiB; the sizing allows %d", workbookdiff.MaxBookCells, xlsxworker.MaxOutput>>20, got, booksMiB)
	}
}

func TestTheBooksAndTheAnswerOfAComparisonFitAPlace(t *testing.T) {
	if booksMiB+answerMiB > receivePlaceMiB {
		t.Errorf("books (%d) and the answer (%d) of a comparison are more than the %d MiB a place may hold", booksMiB, answerMiB, receivePlaceMiB)
	}
}
