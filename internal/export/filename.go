package export

import (
	"regexp"
	"time"
)

// NamedFile is what a VirtLens export file's name says about it.
type NamedFile struct {
	Cluster string    // the cluster name as it appears in the file name
	Layout  string    // "native" or "rvtools"
	At      time.Time // the time in the name, UTC, to the minute
}

// The cluster part is what FileName leaves: lower-case letters, digits, dots,
// underscores and hyphens, not starting or ending with a hyphen or dot.
var fileName = regexp.MustCompile(`^virtlens-([a-z0-9_]|[a-z0-9_][a-z0-9._-]*[a-z0-9_])-(\d{8}-\d{4})(-rvtools)?\.xlsx$`)

// ParseFileName reads a name written by FileName or RVToolsFileName. It says no
// for any other name, so a caller that deletes old exports never deletes a file
// VirtLens did not write.
func ParseFileName(name string) (NamedFile, bool) {
	m := fileName.FindStringSubmatch(name)
	if m == nil {
		return NamedFile{}, false
	}
	at, err := time.Parse("20060102-1504", m[2])
	if err != nil {
		return NamedFile{}, false
	}
	layout := "native"
	if m[3] != "" {
		layout = "rvtools"
	}
	return NamedFile{Cluster: m[1], Layout: layout, At: at}, true
}
