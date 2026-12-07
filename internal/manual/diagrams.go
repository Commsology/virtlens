package manual

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strings"
)

// The manual may show draw.io diagrams. A diagram is an SVG file with the draw.io source embedded, named like
// read-only.drawio.svg, in docs/manual/images, embedded in the program like a screenshot. An SVG file can hold
// script, so the manual never puts one into a page as markup. It shows a diagram only as the source of an <img>,
// where a browser runs no script, and the server sends it with a Content-Security-Policy that forbids script and
// every request even when someone opens the file on its own. Load adds a third check: it refuses a file that
// holds a script, an event handler, an address to fetch from, or an entity, so a diagram that could do harm
// never reaches a release. The rules, each of which makes Load fail:
//
//   - a page may write ![alt](images/name.drawio.svg), and may link a diagram with [text](images/name.drawio.svg)
//     so a reader can download it; no other address, folder or name is allowed;
//   - the alt text says what the diagram shows, so it may not be empty;
//   - the file is XML whose root is an SVG element and it passes the safety scan below;
//   - the file is within the size budget, for one file and for all;
//   - every file is used by a page.
const (
	// DefaultMaxDiagramBytes is the most one diagram may hold, and DefaultMaxDiagramsBytes the most all may hold.
	// A draw.io SVG holds a small picture of each icon for viewers that cannot draw the icons themselves, which
	// is why one is about 200 KiB.
	DefaultMaxDiagramBytes  = 400 << 10
	DefaultMaxDiagramsBytes = 12 << 20

	diagramSuffix = ".drawio.svg"
	svgNamespace  = "http://www.w3.org/2000/svg"
)

var diagramName = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*\.drawio\.svg$`)

// forbiddenElements are elements that run code or load another document, whatever their namespace.
var forbiddenElements = map[string]bool{
	"script": true, "iframe": true, "object": true, "embed": true, "link": true, "meta": true, "base": true,
	"handler": true, "listener": true,
}

// addressAttributes hold an address the browser may fetch.
var addressAttributes = map[string]bool{"href": true, "src": true, "data": true, "action": true, "formaction": true, "poster": true}

// styleURL finds an address inside a style, which may only point inside the file or hold a picture.
var styleURL = regexp.MustCompile(`(?i)url\(\s*['"]?\s*([^'")\s]*)`)

// checkDiagram refuses a file that is not an SVG or that could run code or fetch anything.
func checkDiagram(name string, b []byte) error {
	if bytes.Contains(bytes.ToUpper(b), []byte("<!ENTITY")) {
		return fmt.Errorf("%s/%s declares an entity, which can read files or grow without limit; remove the declaration", imagesDir, name)
	}
	dec := xml.NewDecoder(bytes.NewReader(b))
	root := false
	inStyle := 0
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("%s/%s is not an SVG image: %v", imagesDir, name, err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			local := strings.ToLower(t.Name.Local)
			if !root {
				if local != "svg" || t.Name.Space != svgNamespace {
					return fmt.Errorf("%s/%s is not an SVG image: its root element is <%s>", imagesDir, name, t.Name.Local)
				}
				root = true
			}
			if forbiddenElements[local] {
				return fmt.Errorf("%s/%s holds the element <%s>, which can run code or load another document", imagesDir, name, t.Name.Local)
			}
			if local == "style" {
				inStyle++
			}
			for _, a := range t.Attr {
				if err := checkAttribute(name, local, a); err != nil {
					return err
				}
			}
		case xml.EndElement:
			if strings.EqualFold(t.Name.Local, "style") {
				inStyle--
			}
		case xml.CharData:
			if inStyle > 0 {
				if err := checkStyle(name, string(t)); err != nil {
					return err
				}
			}
		}
	}
	if !root {
		return fmt.Errorf("%s/%s is not an SVG image: it holds no element", imagesDir, name)
	}
	return nil
}

func checkAttribute(file, element string, a xml.Attr) error {
	attr := strings.ToLower(a.Name.Local)
	if strings.HasPrefix(attr, "on") {
		return fmt.Errorf("%s/%s has the event handler %s on <%s>, which runs code", imagesDir, file, a.Name.Local, element)
	}
	v := strings.ToLower(strings.TrimSpace(a.Value))
	switch {
	case attr == "style":
		return checkStyle(file, a.Value)
	case addressAttributes[attr]:
		switch {
		case strings.HasPrefix(v, "#"):
		case strings.HasPrefix(v, "data:image/") && !strings.HasPrefix(v, "data:image/svg+xml;utf8"):
		case element == "a" && strings.HasPrefix(v, "https://"):
			// A link in a diagram is followed only when someone clicks it, and in an <img> not even then.
		default:
			return fmt.Errorf("%s/%s has the address %q in %s on <%s>; a diagram may point only inside itself, at an embedded picture, or (on a link) at an https page", imagesDir, file, clip(a.Value), a.Name.Local, element)
		}
	}
	return nil
}

func checkStyle(file, css string) error {
	low := strings.ToLower(css)
	if strings.Contains(low, "@import") || strings.Contains(low, "expression(") {
		return fmt.Errorf("%s/%s has a style that loads another file or runs code: %q", imagesDir, file, clip(css))
	}
	for _, m := range styleURL.FindAllStringSubmatch(css, -1) {
		if v := strings.ToLower(m[1]); !strings.HasPrefix(v, "#") && !strings.HasPrefix(v, "data:image/") {
			return fmt.Errorf("%s/%s has a style that fetches %q", imagesDir, file, clip(m[1]))
		}
	}
	return nil
}

func clip(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 40 {
		return s[:40] + "..."
	}
	return s
}

// loadDiagram checks one diagram file and keeps it.
func (s *imageSet) loadDiagram(name string, b []byte, maxOne int) error {
	if len(b) > maxOne {
		return fmt.Errorf("%s/%s is %d bytes; one diagram may be at most %d bytes", imagesDir, name, len(b), maxOne)
	}
	if err := checkDiagram(name, b); err != nil {
		return err
	}
	s.diagrams[name] = b
	return nil
}

// useDiagram checks the diagram a page shows and returns the address it is served on.
func (s *imageSet) useDiagram(name, alt string) (string, error) {
	if _, ok := s.diagrams[name]; !ok {
		return "", fmt.Errorf("there is no file %s/%s", imagesDir, name)
	}
	if strings.TrimSpace(alt) == "" {
		return "", fmt.Errorf("a diagram needs alt text that says what it shows, for a reader who cannot see it")
	}
	s.usedDiagrams[name] = true
	return "/docs/" + imagesDir + "/" + name, nil
}

// download checks the link a page writes to a diagram file and returns the address it is served on.
func (s *imageSet) download(dest string) (string, error) {
	name, ok := strings.CutPrefix(dest, imagesDir+"/")
	if !ok || !diagramName.MatchString(name) {
		return "", fmt.Errorf("a link to a file must be of the form images/name.drawio.svg in the manual's own folder")
	}
	if _, ok := s.diagrams[name]; !ok {
		return "", fmt.Errorf("there is no file %s/%s", imagesDir, name)
	}
	s.usedDiagrams[name] = true
	return "/docs/" + imagesDir + "/" + name, nil
}

// unusedDiagram fails when a diagram is shown or linked by no page.
func (s *imageSet) unusedDiagram() error {
	var names []string
	for n := range s.diagrams {
		if !s.usedDiagrams[n] {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	if len(names) > 0 {
		return fmt.Errorf("%s/%s is used by no page; use it or delete it", imagesDir, names[0])
	}
	return nil
}
