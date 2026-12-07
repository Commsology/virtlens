package reports

import (
	"fmt"
	"sort"

	"github.com/neil1taylor/virtlens/internal/netpolcover"
	"github.com/neil1taylor/virtlens/internal/notknown"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

// NetPolicies is the id of the network policy coverage report and of its table, which the tables
// package registers: the page reads the table's rows, so the page, the table and NW001 agree.
const NetPolicies = tables.NetPolicies

func buildNetPolicies(s *snapshot.Snapshot) Report {
	tbl, _ := tables.Get(NetPolicies)
	rows := tbl.Rows(s)
	counts := map[string]int{}
	vms := map[string]bool{}
	secondary := 0
	reasons := map[string]bool{}
	for _, r := range rows {
		cov, _ := r.Cells["coverage"].(string)
		counts[cov]++
		vms[r.Cells["namespace"].(string)+"/"+r.Cells["vm"].(string)] = true
		if n, _ := r.Cells["network"].(string); n == "Secondary network" {
			secondary++
		}
		if why, _ := r.Cells["reason"].(string); cov == netpolcover.CoverUnknown && why != "" {
			reasons[why] = true
		}
	}
	n := len(rows)
	unknown := counts[netpolcover.CoverUnknown]
	var why []string
	for r := range reasons {
		why = append(why, r)
	}
	sort.Strings(why)
	reason := notknown.Reasons(why...)
	ifaceNoun := notknown.Noun{One: "VM interface", Many: "VM interfaces"}
	card := func(id, label, coverage string) Card {
		return foundCard(id, label, counts[coverage], n, unknown, ifaceNoun, reason)
	}
	r := Report{}
	r.Summary.Cards = []Card{
		countCard("vms", "VMs", len(vms)),
		countCard("interfaces", "VM interfaces", n),
		card("selected", "Interfaces a policy selects", netpolcover.CoverSelected),
		card("none", "Interfaces with no policy VirtLens can see", netpolcover.CoverNone),
		card("notenforceable", "Interfaces where a policy cannot be enforced here", netpolcover.CoverNotEnforceable),
		countCard("notknown", "Interfaces whose coverage is not known", counts[netpolcover.CoverUnknown]),
	}
	if n == 0 {
		r.Sentences = []string{"There are no VM interfaces to cover."}
		return r
	}
	head := notknown.Headline{
		Found: counts[netpolcover.CoverNone], Total: n, Unknown: unknown, Thing: ifaceNoun,
		Have:    notknown.Noun{One: "has no policy VirtLens can see", Many: "have no policy VirtLens can see"},
		Checked: "for a policy", Reason: reason,
	}.Sentence()
	if unknown >= n {
		// Nothing was judged: what the report does not read still belongs beside the reason.
		r.Sentences = []string{head + " " + netpolcover.Tools}
		return r
	}
	r.Sentences = []string{head + " That does not mean they are unrestricted. " + netpolcover.Tools}
	if secondary > 0 {
		r.Sentences = append(r.Sentences, fmt.Sprintf("%s on a secondary network can be policed only by a MultiNetworkPolicy, and only where it is switched on. %s",
			plural(secondary, "interface", "interfaces"), netpolcover.SecondaryNote))
	}
	if unknown > 0 {
		r.Sentences = append(r.Sentences, "The reason column says what could not be read.")
	}
	return r
}
