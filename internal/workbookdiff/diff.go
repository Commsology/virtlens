// Package workbookdiff compares two native VirtLens workbooks and says which VMs
// were added, removed or changed between them. A workbook is untrusted input: it
// is read in memory, with limits, and nothing in it is evaluated.
package workbookdiff

import (
	"fmt"
	"sort"
	"strings"

	"github.com/neil1taylor/virtlens/internal/tables"
)

// MaxVMs is the most VMs one workbook may list.
const MaxVMs = 10000

// MeasurementKeys are the columns of the VMs table that are live readings. They
// move every time they are taken, so a difference says nothing about the VM; they
// are not compared and are named in the result.
var MeasurementKeys = []string{"cpuUsage", "cpuReady", "memUsage", "netRx", "netTx", "iopsRead", "iopsWrite", "uptime"}

const measurementReason = "A live reading: it changes every time it is taken, so a difference between two workbooks says nothing about the VM."

// maxShown is the most characters of one value that a result carries. Values are
// compared whole; only what is shown is cut.
const maxShown = 1000

// Issue is one row of a workbook's Issues sheet: something that workbook could not read.
type Issue struct {
	Where   string `json:"where"`
	Problem string `json:"problem"`
	Detail  string `json:"detail"`
}

// VM names a VM in a workbook.
type VM struct {
	UID       string `json:"uid"`
	Name      string `json:"name"`
	Namespace string `json:"namespace"`
}

// Change is one column whose value differs. An empty value is "not known".
type Change struct {
	Column string `json:"column"`
	Old    string `json:"old"`
	New    string `json:"new"`
}

// Changed is a VM in both workbooks with at least one column that differs.
type Changed struct {
	VM
	Changes []Change `json:"changes"`
	// More is how many more changes the VM has than Changes lists, when the comparison was limited.
	More int `json:"more,omitempty"`
}

// Limits bounds what a Result carries, for an answer that is sent to a person: the VMs whose changes
// are listed (the others are counted), the changes listed for each, the characters of a value or a
// column name shown, and the ambiguous UIDs listed. A field that is zero is no limit; Compare has none,
// which the command that writes every change needs.
type Limits struct {
	ChangedVMs, ChangesPerVM, ValueChars, NameChars, Ambiguous int
}

// NotCompared is a column left out of the comparison, and why.
type NotCompared struct {
	Column string `json:"column"`
	Reason string `json:"reason"`
}

// Ambiguous is a UID that more than one row of one workbook holds. Side is "old" or "new".
type Ambiguous struct {
	UID   string `json:"uid"`
	Side  string `json:"side"`
	Count int    `json:"count"`
}

// Side says what the comparison knows about one workbook.
type Side struct {
	Cluster    string  `json:"cluster"`
	ClusterUID string  `json:"clusterUID"`
	VMs        int     `json:"vms"`
	NoUID      int     `json:"noUID"`
	Issues     []Issue `json:"issues"`
	IssueCount int     `json:"issueCount"`
}

// Result is what changed from the old workbook to the new one.
type Result struct {
	Old, New       Side
	Added, Removed []VM
	Changed        []Changed
	Unchanged      int
	// Compared are the columns both workbooks have; OnlyOld and OnlyNew are the
	// columns only one has, which are "not in this workbook" and never a change.
	Compared         []string
	OnlyOld, OnlyNew []string
	NotCompared      []NotCompared
	Ambiguous        []Ambiguous
	Warnings         []string
	// MoreChanges is the changes of the listed VMs that are not listed, and MoreAmbiguous the
	// ambiguous UIDs that are not listed, when the comparison was limited.
	MoreChanges, MoreAmbiguous int
}

func shown(s string) string { return shownTo(s, maxShown) }

// shownTo cuts s to n characters (maxShown when n is zero) and says how long it was.
func shownTo(s string, n int) string {
	if n <= 0 {
		n = maxShown
	}
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + fmt.Sprintf("… [%d characters]", len(r))
	}
	return s
}

// names cuts every column name to n characters, when n is not zero.
func names(l []string, n int) []string {
	if n <= 0 {
		return l
	}
	out := make([]string, len(l))
	for i, h := range l {
		out[i] = shownTo(h, n)
	}
	return out
}

func measurementHeadings() map[string]bool {
	out := map[string]bool{}
	vms, _ := tables.Get("vms")
	for _, c := range vms.Columns {
		for _, k := range MeasurementKeys {
			if c.Key == k {
				out[tables.HeaderOf(c)] = true
			}
		}
	}
	return out
}

// side says what is known of b; with a name limit the cluster's name and ID are shown cut to it.
func side(b *Book, lim Limits) Side {
	cluster, uid := b.Cluster, b.ClusterUID
	if lim.NameChars > 0 {
		cluster, uid = shownTo(cluster, lim.NameChars), shownTo(uid, lim.NameChars)
	}
	return Side{Cluster: cluster, ClusterUID: uid, VMs: len(b.rows), NoUID: b.NoUID, Issues: b.Issues, IssueCount: b.IssueCount}
}

// Compare says what differs between two books, by UID. A column is compared only
// when both books have it; a column in one book is "not in this workbook". Values
// are compared exactly as written.
func Compare(old, new *Book) *Result { return CompareWithin(old, new, Limits{}) }

// CompareWithin is Compare with its answer bounded by lim.
func CompareWithin(old, new *Book, lim Limits) *Result {
	res := &Result{Old: side(old, lim), New: side(new, lim)}
	res.Warnings = clusterWarnings(old, new, lim)

	measured := measurementHeadings()
	oldHas, newHas := old.headingSet(), new.headingSet()
	var shared []string // headings both have, in the new workbook's order, to compare
	for _, h := range new.Headings {
		switch {
		case h == uidHeading() || measured[h]:
		case oldHas[h]:
			shared = append(shared, h)
			res.Compared = append(res.Compared, h)
		default:
			res.OnlyNew = append(res.OnlyNew, h)
		}
	}
	for _, h := range old.Headings {
		if h != uidHeading() && !measured[h] && !newHas[h] {
			res.OnlyOld = append(res.OnlyOld, h)
		}
	}
	for _, h := range append(append([]string{}, new.Headings...), old.Headings...) {
		if measured[h] && !containsNC(res.NotCompared, h) {
			res.NotCompared = append(res.NotCompared, NotCompared{h, measurementReason})
		}
	}

	oi, ni := old.index(), new.index()
	res.Ambiguous = append(oi.ambiguous("old"), ni.ambiguous("new")...)
	sort.SliceStable(res.Ambiguous, func(i, j int) bool { return res.Ambiguous[i].UID < res.Ambiguous[j].UID })
	if lim.Ambiguous > 0 && len(res.Ambiguous) > lim.Ambiguous {
		res.MoreAmbiguous = len(res.Ambiguous) - lim.Ambiguous
		res.Ambiguous = res.Ambiguous[:lim.Ambiguous]
	}

	for uid, i := range ni.first {
		if ni.count[uid] > 1 {
			continue
		}
		if oi.count[uid] == 0 {
			res.Added = append(res.Added, new.vm(i))
		}
	}
	type pair struct {
		vm   VM
		i, j int
	}
	var pairs []pair
	for uid, i := range oi.first {
		if oi.count[uid] > 1 {
			continue
		}
		j, ok := ni.first[uid]
		if !ok {
			res.Removed = append(res.Removed, old.vm(i))
			continue
		}
		if ni.count[uid] > 1 {
			continue
		}
		differs := false
		for _, h := range shared {
			if old.cell(i, h) != new.cell(j, h) {
				differs = true
				break
			}
		}
		if !differs {
			res.Unchanged++
			continue
		}
		pairs = append(pairs, pair{new.vm(j), i, j})
	}
	sort.Slice(pairs, func(a, b int) bool { return before(pairs[a].vm, pairs[b].vm) })
	// The changes themselves are made only for the VMs that are listed, in their order: a
	// result that lists every change of every VM can be a thousand times the workbooks.
	for n, p := range pairs {
		c := Changed{VM: p.vm}
		if lim.ChangedVMs == 0 || n < lim.ChangedVMs {
			for _, h := range shared {
				o, nw := old.cell(p.i, h), new.cell(p.j, h)
				if o == nw {
					continue
				}
				if lim.ChangesPerVM > 0 && len(c.Changes) >= lim.ChangesPerVM {
					c.More++
					continue
				}
				c.Changes = append(c.Changes, Change{Column: shownTo(h, lim.NameChars), Old: shownTo(o, lim.ValueChars), New: shownTo(nw, lim.ValueChars)})
			}
			res.MoreChanges += c.More
		}
		res.Changed = append(res.Changed, c)
	}
	sortVMs(res.Added)
	sortVMs(res.Removed)
	res.Compared, res.OnlyOld, res.OnlyNew = names(res.Compared, lim.NameChars), names(res.OnlyOld, lim.NameChars), names(res.OnlyNew, lim.NameChars)
	for i := range res.NotCompared {
		res.NotCompared[i].Column = shownTo(res.NotCompared[i].Column, lim.NameChars)
	}
	return res
}

func containsNC(l []NotCompared, h string) bool {
	for _, n := range l {
		if n.Column == h {
			return true
		}
	}
	return false
}

func before(a, b VM) bool {
	if a.Namespace != b.Namespace {
		return a.Namespace < b.Namespace
	}
	if a.Name != b.Name {
		return a.Name < b.Name
	}
	return a.UID < b.UID
}

func sortVMs(v []VM) { sort.Slice(v, func(i, j int) bool { return before(v[i], v[j]) }) }

// clusterWarnings says so when both books name their cluster and the names, or
// the cluster IDs, differ: nearly every VM will then be added or removed. They are compared whole and
// shown cut to the name limit.
func clusterWarnings(old, new *Book, lim Limits) []string {
	differ := old.Cluster != "" && new.Cluster != "" && old.Cluster != new.Cluster ||
		old.ClusterUID != "" && new.ClusterUID != "" && old.ClusterUID != new.ClusterUID
	if !differ {
		return nil
	}
	name := func(b *Book) string {
		s := b.Cluster
		if s == "" {
			s = "not named"
		} else if lim.NameChars > 0 {
			s = shownTo(s, lim.NameChars)
		}
		if b.ClusterUID != "" {
			uid := b.ClusterUID
			if lim.NameChars > 0 {
				uid = shownTo(uid, lim.NameChars)
			}
			s += " (cluster ID " + uid + ")"
		}
		return s
	}
	return []string{fmt.Sprintf("These workbooks are from different clusters: %s and %s. VMs of one cluster are not matched to VMs of another, so most will show as added or removed.", strings.TrimSpace(name(old)), strings.TrimSpace(name(new)))}
}
