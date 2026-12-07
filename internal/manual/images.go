package manual

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image/png"
	"io/fs"
	"regexp"
	"sort"
	"strings"
)

// The manual may show screenshots. A screenshot is a PNG file in docs/manual/images, embedded in the program, so
// the manual still works with no network and no image can come from anywhere else. The rules, each of which
// makes Load fail:
//
//   - a page may write ![alt](images/name.png) and no other image: no address, no other folder, no other format;
//   - the alt text says what the image shows, so it may not be empty;
//   - the file exists, is a PNG that decodes, and is within the size budget, for one file and for all;
//   - images/sources.json has one entry for each file saying which data the picture was made from, and none
//     for a file that is not there. The pixels cannot be checked for a real name or address, so the record of
//     where they came from is what a reviewer can check: only the demo and the cleaned lab bundle are sources;
//   - every file is used by a page, so none is left behind.
const (
	imagesDir   = "images"
	sourcesFile = imagesDir + "/sources.json"
	// DefaultMaxImageBytes is the most one image may hold, and DefaultMaxImagesBytes the most all may hold.
	DefaultMaxImageBytes  = 300 << 10
	DefaultMaxImagesBytes = 6 << 20
)

// SourceDemo and SourceLab are the only data a screenshot may be made from.
const (
	SourceDemo = "demo"
	SourceLab  = "lab-bundle"
)

var imageName = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*\.png$`)

// ImageSource says where one image came from.
type ImageSource struct {
	// Source is SourceDemo or SourceLab.
	Source string `json:"source"`
	// Version is what identifies the data: "built in" for the demo, the date of the bundle for the lab.
	Version string `json:"version"`
	// Page is the page of the manual that shows the image, and Step says which step of it.
	Page string `json:"page"`
	Step string `json:"step"`
	// Viewport and Theme are the browser the picture was taken in.
	Viewport string `json:"viewport"`
	Theme    string `json:"theme"`
	// Shows is the visible text the generator found on the screen before it took the picture, for example the count
	// on a card. A picture may not say it shows a number the screen did not show.
	Shows []string `json:"shows,omitempty"`
}

type imageSet struct {
	files map[string][]byte
	used  map[string]bool
	// declared is the page the record says each image belongs to.
	declared map[string]string
	// diagrams are the .drawio.svg files, which have their own rules (diagrams.go).
	diagrams     map[string][]byte
	usedDiagrams map[string]bool
}

func loadImages(src fs.FS, opts Options) (*imageSet, error) {
	set := &imageSet{files: map[string][]byte{}, used: map[string]bool{}, declared: map[string]string{}, diagrams: map[string][]byte{}, usedDiagrams: map[string]bool{}}
	entries, err := fs.ReadDir(src, imagesDir)
	if err != nil {
		return set, nil // a manual with no images has no folder
	}
	maxOne, maxAll := opts.MaxImageBytes, opts.MaxImagesBytes
	if maxOne == 0 {
		maxOne = DefaultMaxImageBytes
	}
	if maxAll == 0 {
		maxAll = DefaultMaxImagesBytes
	}
	maxDiagram, maxDiagrams := opts.MaxDiagramBytes, opts.MaxDiagramsBytes
	if maxDiagram == 0 {
		maxDiagram = DefaultMaxDiagramBytes
	}
	if maxDiagrams == 0 {
		maxDiagrams = DefaultMaxDiagramsBytes
	}
	total, diagramTotal := 0, 0
	for _, e := range entries {
		name := e.Name()
		if name == "sources.json" && !e.IsDir() {
			continue
		}
		if !e.IsDir() && diagramName.MatchString(name) {
			b, err := fs.ReadFile(src, imagesDir+"/"+name)
			if err != nil {
				return nil, err
			}
			if err := set.loadDiagram(name, b, maxDiagram); err != nil {
				return nil, err
			}
			diagramTotal += len(b)
			continue
		}
		if e.IsDir() || !imageName.MatchString(name) {
			return nil, fmt.Errorf("%s/%s is not an image the manual can use; the folder may hold PNG files named like get-started.png, diagrams named like read-only.drawio.svg, and sources.json", imagesDir, name)
		}
		b, err := fs.ReadFile(src, imagesDir+"/"+name)
		if err != nil {
			return nil, err
		}
		if len(b) > maxOne {
			return nil, fmt.Errorf("%s/%s is %d bytes; one image may be at most %d bytes, so take a smaller picture of less of the screen", imagesDir, name, len(b), maxOne)
		}
		if _, err := png.DecodeConfig(bytes.NewReader(b)); err != nil {
			return nil, fmt.Errorf("%s/%s is not a PNG image: %v", imagesDir, name, err)
		}
		total += len(b)
		set.files[name] = b
	}
	if total > maxAll {
		return nil, fmt.Errorf("the images hold %d bytes together; the manual's images may add up to at most %d bytes", total, maxAll)
	}
	if diagramTotal > maxDiagrams {
		return nil, fmt.Errorf("the diagrams hold %d bytes together; the manual's diagrams may add up to at most %d bytes", diagramTotal, maxDiagrams)
	}
	if len(set.files) == 0 {
		return set, nil
	}
	raw, err := fs.ReadFile(src, sourcesFile)
	if err != nil {
		return nil, fmt.Errorf("the manual has images but no %s, which says which data each was made from: %w", sourcesFile, err)
	}
	if leak := newForbidden(opts.Forbidden).find(string(raw)); leak != "" {
		return nil, fmt.Errorf("%s holds %s; it may hold no string from a real environment", sourcesFile, leak)
	}
	var rec struct {
		Images map[string]ImageSource `json:"images"`
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&rec); err != nil {
		return nil, fmt.Errorf("%s is not valid: %v", sourcesFile, err)
	}
	var names []string
	for n := range rec.Images {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		s := rec.Images[n]
		if _, ok := set.files[n]; !ok {
			return nil, fmt.Errorf("%s describes %s, which is not in %s", sourcesFile, n, imagesDir)
		}
		if s.Source != SourceDemo && s.Source != SourceLab {
			return nil, fmt.Errorf("%s: image %s has source %q; a screenshot may be made only from %q or %q", sourcesFile, n, s.Source, SourceDemo, SourceLab)
		}
		for field, v := range map[string]string{"version": s.Version, "page": s.Page, "step": s.Step, "viewport": s.Viewport, "theme": s.Theme} {
			if strings.TrimSpace(v) == "" {
				return nil, fmt.Errorf("%s: image %s has no %s", sourcesFile, n, field)
			}
		}
	}
	for n, s := range rec.Images {
		set.declared[n] = s.Page
	}
	for n := range set.files {
		if _, ok := rec.Images[n]; !ok {
			return nil, fmt.Errorf("%s/%s has no entry in %s, so nobody can say what it was made from", imagesDir, n, sourcesFile)
		}
	}
	return set, nil
}

// use checks the image a page writes and returns the address it is served on.
func (s *imageSet) use(dest, alt, slug string) (string, error) {
	if s == nil {
		return "", fmt.Errorf("there are no images")
	}
	if name, ok := strings.CutPrefix(dest, imagesDir+"/"); ok && diagramName.MatchString(name) {
		return s.useDiagram(name, alt)
	}
	name, ok := strings.CutPrefix(dest, imagesDir+"/")
	if !ok || !imageName.MatchString(name) {
		return "", fmt.Errorf("an image must be a file of the form images/name.png or images/name.drawio.svg in the manual's own folder; an address, another folder or another format is not allowed")
	}
	if _, ok := s.files[name]; !ok {
		return "", fmt.Errorf("there is no file %s/%s", imagesDir, name)
	}
	if strings.TrimSpace(alt) == "" {
		return "", fmt.Errorf("an image needs alt text that says what it shows, for a reader who cannot see it")
	}
	if s.declared[name] != slug {
		return "", fmt.Errorf("%s says the image belongs to the page %q, not this page; make the record say %q", sourcesFile, s.declared[name], slug)
	}
	s.used[name] = true
	return "/docs/" + imagesDir + "/" + name, nil
}

// unused fails when a file in the folder is shown by no page.
func (s *imageSet) unused() error {
	var names []string
	for n := range s.files {
		if !s.used[n] {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	if len(names) > 0 {
		return fmt.Errorf("%s/%s is used by no page; use it or delete it", imagesDir, names[0])
	}
	return nil
}
