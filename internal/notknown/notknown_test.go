package notknown_test

import (
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/notknown"
)

var vm = notknown.Noun{One: "VM", Many: "VMs"}

func headline(found, total, unknown int, reason string) notknown.Headline {
	return notknown.Headline{
		Found: found, Total: total, Unknown: unknown, Thing: vm,
		Have:    notknown.Noun{One: "has no recent backup", Many: "have no recent backup"},
		Checked: "for a recent backup", Reason: reason,
	}
}

func TestWhenEveryOneIsKnownTheSentenceIsTheOldOne(t *testing.T) {
	if got, want := headline(0, 44, 0, "").Sentence(), "0 of 44 VMs have no recent backup."; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got, want := headline(1, 1, 0, "").Sentence(), "1 of 1 VM has no recent backup."; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestWhenNoneCouldBeCheckedTheSentenceSaysSoWithTheReasonAndLeadsWithNoCount(t *testing.T) {
	got := headline(0, 44, 44, "OADP's backups cannot be read.").Sentence()
	want := "No VM could be checked for a recent backup: OADP's backups cannot be read."
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if strings.Contains(got, "0 of") || strings.Contains(got, "44") {
		t.Errorf("a zero or the whole count leads: %q", got)
	}
}

func TestWhenSomeCouldNotBeCheckedTheKnownCountAndTheUnknownCountShareTheSentence(t *testing.T) {
	got := headline(3, 50, 12, "x").Sentence()
	want := "Of the 38 VMs that could be checked, 3 have no recent backup, and 12 more VMs are not known."
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got, want := headline(0, 3, 2, "x").Sentence(), "Of the 1 VM that could be checked, 0 have no recent backup, and 2 more VMs are not known."; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got, want := headline(2, 3, 1, "x").Sentence(), "Of the 2 VMs that could be checked, 2 have no recent backup, and 1 more VM is not known."; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestOneOfOneReadsNaturallyInTheSingular(t *testing.T) {
	if got, want := headline(1, 2, 1, "x").Sentence(), "Of the 1 VM that could be checked, 1 has no recent backup, and 1 more VM is not known."; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestAReasonMissingStillSaysNoneCouldBeChecked(t *testing.T) {
	if got, want := headline(0, 2, 2, "").Sentence(), "No VM could be checked for a recent backup."; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestReasonsAreDistinctOrderedAndEndWithAFullStop(t *testing.T) {
	got := notknown.Reasons("b reason", "a reason.", "b reason", "")
	if want := "a reason. b reason."; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	many := notknown.Reasons("a", "b", "c", "d", "e")
	if want := "a. b. c. 2 more reasons are in the reason column."; many != want {
		t.Errorf("got %q, want %q", many, want)
	}
}

func TestAlsoIsEmptyWhenNoneIsUnknownAndCountsWhenSomeAre(t *testing.T) {
	if got := notknown.Also(0, vm); got != "" {
		t.Errorf("got %q", got)
	}
	if got, want := notknown.Also(1, vm), " 1 more VM could not be checked, so this may not be all of them."; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got, want := notknown.Also(5, vm), " 5 more VMs could not be checked, so this may not be all of them."; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
