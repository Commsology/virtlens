package reports_test

import (
	"testing"

	"github.com/neil1taylor/virtlens/internal/reports"
)

func TestCapacitySettingsMustBeUsable(t *testing.T) {
	bad := map[string]func(*reports.Settings){
		"ratio zero":  func(s *reports.Settings) { s.CapacityCPURatio = 0 },
		"ratio huge":  func(s *reports.Settings) { s.CapacityCPURatio = 50 },
		"vcpus zero":  func(s *reports.Settings) { s.CapacityVCPUs = 0 },
		"vcpus huge":  func(s *reports.Settings) { s.CapacityVCPUs = 1025 },
		"memory zero": func(s *reports.Settings) { s.CapacityMemoryGiB = 0 },
		"memory huge": func(s *reports.Settings) { s.CapacityMemoryGiB = 16385 },
	}
	for name, change := range bad {
		s := reports.DefaultSettings()
		change(&s)
		if err := s.Validate(); err == nil {
			t.Errorf("%s: settings accepted", name)
		}
	}
	if err := reports.DefaultSettings().Validate(); err != nil {
		t.Errorf("the defaults are refused: %v", err)
	}
}
