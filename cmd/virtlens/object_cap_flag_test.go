package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestTheObjectCapsAreInTheHelpWithTheirDefaults(t *testing.T) {
	var out bytes.Buffer
	_ = run([]string{"serve", "--help"}, &out, &out)
	for _, want := range []string{"-max-objects-per-kind", "(default 50000)", "-max-objects ", "(default 150000)", "-max-event-objects", "(default 200000)", "-max-snapshot-size", "(default 512)"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("help lacks %q:\n%s", want, out.String())
		}
	}
}

func TestAnObjectCapOfZeroIsRefused(t *testing.T) {
	for _, flag := range []string{"--max-objects-per-kind", "--max-objects", "--max-event-objects", "--max-snapshot-size"} {
		err := run([]string{"serve", "--login", "--bind", "0.0.0.0", flag, "0"}, &bytes.Buffer{}, &bytes.Buffer{})
		if err == nil || !strings.Contains(err.Error(), flag) {
			t.Errorf("%s: %v", flag, err)
		}
	}
}

func TestTheObjectCapsReachTheCollector(t *testing.T) {
	opts := collectorOptions(serveOptions{concurrency: 8, qps: 50, burst: 100, maxObjectsPerKind: 123, maxObjects: 456, maxEventObjects: 789, maxSnapshotSize: 64})
	if opts.MaxObjectsPerKind != 123 || opts.MaxObjects != 456 || opts.MaxEventObjects != 789 || opts.MaxSnapshotBytes != 64<<20 {
		t.Errorf("%+v", opts)
	}
}
