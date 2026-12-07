// Package manual holds the sources of the user manual: Markdown pages and contents.txt, which lists them
// in order. They are embedded here so the binary carries the manual of its own release. The folder reference/
// holds the pages generated from the registries (make manual) and their own contents.txt. The folder images/ holds
// the screenshots (make screenshots) and sources.json, which says which data each was made from.
// internal/manual loads, checks and serves them; docs/architecture.md says how to add a page.
package manual

import (
	"embed"
	"io/fs"
)

//go:embed contents.txt *.md reference/contents.txt reference/*.md reference/slugs.json images/*.png images/*.drawio.svg images/sources.json
var files embed.FS

// Files is the manual's sources, rooted at contents.txt.
func Files() fs.FS { return files }
