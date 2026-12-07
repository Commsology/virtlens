package reports

// Doc is what the manual says about one report, beyond what a built report holds itself (its title, the labels of
// its cards, its thresholds and the table under it). The manual's reference page for each report is generated from
// the report's own build and from this.
type Doc struct {
	// What says what the report is for and what its numbers cover.
	What string
	// Cards and Lists document every card and list the report can show, by id.
	Cards, Lists []ItemDoc
}

// ItemDoc documents one card or list. Means says what it counts or lists; Unknown says when it is not known,
// and what it shows then.
type ItemDoc struct {
	ID, Means, Unknown string
}

var docs = docEntries()

// DocOf is the Doc of the report with the id.
func DocOf(id string) (Doc, bool) {
	d, ok := docs[id]
	return d, ok
}

// DocIDs lists the reports that have a Doc.
func DocIDs() []string {
	out := make([]string, 0, len(docs))
	for id := range docs {
		out = append(out, id)
	}
	return out
}
