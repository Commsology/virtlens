package main

import (
	"strings"
	"testing"
)

func TestTheCapacityFlagsSetTheRatioAndTheCustomSize(t *testing.T) {
	o, err := parseReportFlags(t, "--capacity-cpu-ratio", "4", "--capacity-vcpus", "6", "--capacity-memory-gib", "24")
	if err != nil {
		t.Fatal(err)
	}
	if o.report.CapacityCPURatio != 4 || o.report.CapacityVCPUs != 6 || o.report.CapacityMemoryGiB != 24 {
		t.Errorf("%+v", o.report)
	}
}

func TestCapacityFlagsThatCannotWorkAreRefusedByName(t *testing.T) {
	for args, name := range map[string]string{
		"--capacity-cpu-ratio=0":      "--capacity-cpu-ratio",
		"--capacity-vcpus=0":          "--capacity-vcpus",
		"--capacity-memory-gib=0":     "--capacity-memory-gib",
		"--capacity-memory-gib=99999": "--capacity-memory-gib",
	} {
		_, err := parseReportFlags(t, args)
		if err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("%s: %v, want an error naming %s", args, err, name)
		}
	}
}
