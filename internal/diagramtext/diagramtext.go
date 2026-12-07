// Package diagramtext makes the text that goes with a draw.io diagram on a page (the alt text, the sentence on bold
// and grey, the numbered key and the download link) from the layout file the diagram was built from, so the text
// cannot say something the picture does not. It holds no other dependency, so a package that writes a page can use
// it without linking the manual generator.
package diagramtext

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// Diagram is the draw.io diagram a page shows: its text equivalent, and the sentence and numbered key that go
// under the image.
type Diagram struct {
	// Slug is the file name without .drawio.svg.
	Slug, Alt, Sentence string
	Key                 []string
	Note                string
}

type layoutFile struct {
	Title  string `json:"title"`
	Frames []struct {
		Label string `json:"label"`
		Muted bool   `json:"muted"`
	} `json:"frames"`
	Nodes []struct {
		Label string `json:"label"`
		X, Y  int
	} `json:"nodes"`
	Legend []string `json:"legend"`
}

var numbered = regexp.MustCompile(`^(\d+)\s+(.*)$`)

// FromLayout reads the layout file a diagram was built from, and makes the text that goes with it: the alt
// text (title, the labels left to right, and the frames they sit in), the sentence on bold and grey, and the
// numbered key. The first line of the legend is "Bold: ..."; the lines that start with a number are the key, and
// any other line is a note.
func FromLayout(slug string, layout []byte) (Diagram, error) {
	var l layoutFile
	if err := json.Unmarshal(layout, &l); err != nil {
		return Diagram{}, fmt.Errorf("layout %s: %v", slug, err)
	}
	if l.Title == "" || len(l.Nodes) == 0 || len(l.Legend) < 2 || !strings.HasPrefix(l.Legend[0], "Bold: ") {
		return Diagram{}, fmt.Errorf("layout %s needs a title, nodes, and a legend that starts with \"Bold: ...\" and has a key", slug)
	}
	clean := func(s string) string {
		s = strings.NewReplacer("\n", " ", "[", "", "]", "").Replace(s)
		return strings.Join(strings.Fields(s), " ")
	}
	sort.SliceStable(l.Nodes, func(i, j int) bool {
		if l.Nodes[i].X != l.Nodes[j].X {
			return l.Nodes[i].X < l.Nodes[j].X
		}
		return l.Nodes[i].Y < l.Nodes[j].Y
	})
	var labels, frames []string
	for _, n := range l.Nodes {
		labels = append(labels, clean(n.Label))
	}
	muted := false
	for _, f := range l.Frames {
		frames = append(frames, clean(f.Label))
		muted = muted || f.Muted
	}
	d := Diagram{Slug: slug, Alt: fmt.Sprintf("%s: a diagram of %s, drawn inside %s.", clean(l.Title), strings.Join(labels, ", "), strings.Join(frames, ", "))}
	d.Sentence = "Bold labels show " + strings.TrimSuffix(strings.TrimPrefix(l.Legend[0], "Bold: "), ".") + "."
	if muted {
		d.Sentence += " Grey frames show the surrounding context."
	}
	var notes []string
	for _, line := range l.Legend[1:] {
		if m := numbered.FindStringSubmatch(line); m != nil {
			d.Key = append(d.Key, fmt.Sprintf("%s. %s.", m[1], strings.TrimSuffix(m[2], ".")))
		} else {
			notes = append(notes, strings.TrimSuffix(line, ".")+".")
		}
	}
	d.Note = strings.Join(notes, " ")
	return d, nil
}

// Block is the standard block under a title and its description: the image, the download link, the sentence on bold
// and grey, the numbered key and any note. path is the address of the file as the page writes it.
func (d Diagram) Block(path string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "![%s](%s)\n\n[Download the diagram](%s) to open and edit it in draw.io.\n\n%s\n\n", d.Alt, path, path, d.Sentence)
	for _, k := range d.Key {
		b.WriteString(k + "\n")
	}
	if d.Note != "" {
		b.WriteString("\n" + d.Note + "\n")
	}
	return b.String()
}
