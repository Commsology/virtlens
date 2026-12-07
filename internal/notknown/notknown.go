// Package notknown words a headline that counts things, some of which could not be checked.
// "0 of 44 VMs have no backup" reads as good news when none of the 44 could be checked, so a
// headline over a population that holds unknown members goes through this one rule.
package notknown

import (
	"fmt"
	"sort"
	"strings"
)

// Noun is a word in its singular and plural form.
type Noun struct{ One, Many string }

func (n Noun) Of(count int) string {
	if count == 1 {
		return n.One
	}
	return n.Many
}

func counted(count int, n Noun) string { return fmt.Sprintf("%d %s", count, n.Of(count)) }

// Headline is a sentence of the form "Found of Total Things Have". Unknown of the Total could not be
// checked, so Found counts only among the rest.
type Headline struct {
	Found, Total, Unknown int
	// Thing is what is counted: VM, VMs.
	Thing Noun
	// Have is what the Found ones share, with its verb: "has no recent backup", "have no recent backup".
	Have Noun
	// Checked finishes "No <thing> could be checked": "for a recent backup".
	Checked string
	// Reason says why the unknown ones could not be checked; see Reasons.
	Reason string
}

// Sentence is the headline, always ending in a full stop.
//   - Nothing unknown: "0 of 44 VMs have no recent backup."
//   - Everything unknown: "No VM could be checked for a recent backup: <reason>"; no count leads.
//   - Some unknown: the known count and the unknown count in one sentence, "Of the 38 VMs that could be checked, 3 have
//     no recent backup, and 12 more VMs are not known."
func (h Headline) Sentence() string {
	checked := h.Total - h.Unknown
	switch {
	case h.Unknown <= 0:
		return fmt.Sprintf("%d of %s %s.", h.Found, counted(h.Total, h.Thing), h.Have.Of(h.Total))
	case checked <= 0:
		s := fmt.Sprintf("No %s could be checked %s", h.Thing.One, h.Checked)
		if h.Reason == "" {
			return s + "."
		}
		return s + ": " + h.Reason
	}
	return fmt.Sprintf("Of the %s that could be checked, %d %s, and %d more %s %s not known.",
		counted(checked, h.Thing), h.Found, h.Have.Of(h.Found), h.Unknown, h.Thing.Of(h.Unknown), isOrAre(h.Unknown))
}

func isOrAre(n int) string {
	if n == 1 {
		return "is"
	}
	return "are"
}

// Also is the end of a finding that counts the things it found: it says how many more could not be
// checked, "" when none could not.
func Also(unknown int, thing Noun) string {
	if unknown <= 0 {
		return ""
	}
	return fmt.Sprintf(" %d more %s could not be checked, so this may not be all of them.", unknown, thing.Of(unknown))
}

// Reasons joins the distinct reasons, in order, each ending in a full stop. More than three are cut to
// three and counted, because the table's reason column holds them all.
func Reasons(reasons ...string) string {
	seen := map[string]bool{}
	var out []string
	for _, r := range reasons {
		r = strings.TrimSpace(r)
		if r == "" {
			continue
		}
		if !strings.HasSuffix(r, ".") {
			r += "."
		}
		if !seen[r] {
			seen[r] = true
			out = append(out, r)
		}
	}
	sort.Strings(out)
	if len(out) > 3 {
		out = append(out[:3], fmt.Sprintf("%d more reasons are in the reason column.", len(out)-3))
	}
	return strings.Join(out, " ")
}
