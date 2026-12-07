//go:build !linux

package xlsxworker

// limitSelf does nothing: only Linux limits the memory of a process this way.
func limitSelf(uint64) (string, error) { return "", nil }

// SetMemoryLimit is not used here.
var SetMemoryLimit = func(uint64) error { return nil }

// OomScoreAdjFile is not used here.
var OomScoreAdjFile = ""

// Harden does nothing here.
func Harden() error { return nil }

func statsOfSelf() Stats { return Stats{} }

// Limited reports whether this system can limit the child.
const Limited = false
