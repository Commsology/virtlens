package activity_test

import (
	"testing"

	"github.com/neil1taylor/virtlens/internal/activity"
)

func podWorld() world {
	return world{of: map[string][]string{
		kVMs: {vm("web", "", ``)},
		kEvents: {
			event("e1", "Pod", "virt-launcher-web-abcde", "Normal", "SuccessfulMountVolume", "2026-11-19T11:00:00Z", "MountVolume.SetUp succeeded"),
			event("e2", "Pod", "virt-launcher-web-abcde", "Normal", "Pulled", "2026-11-19T11:00:01Z", "Container image pulled"),
			event("e3", "VirtualMachineInstance", "web", "Normal", "SomethingNew", "2026-11-19T11:01:00Z", "a reason the table has no word for"),
			event("e4", "VirtualMachineInstance", "web", "Normal", "Migrating", "2026-11-19T11:02:00Z", "migrating"),
		},
	}}
}

func TestAnEventAboutTheLauncherPodIsReadFromAPodEventAndOneAboutTheInstanceIsNot(t *testing.T) {
	rows := podWorld().rows(t, "prod", "web")
	pods, other := 0, 0
	for _, r := range rows {
		switch str(r.Cells["source"]) {
		case "Pod event":
			pods++
		case "Event":
			other++
		}
	}
	if pods != 2 {
		t.Errorf("two launcher pod events want source %q, have %d: %s", "Pod event", pods, dump(rows))
	}
	if other != 2 { // the unmapped instance event and the migration event
		t.Errorf("events about the instance stay source %q, have %d: %s", "Event", other, dump(rows))
	}
}

func TestSplittingPodEventsKeepsEveryRowAndCountsTheHiddenOnes(t *testing.T) {
	rows := podWorld().rows(t, "prod", "web")
	shown, hidden := activity.WithoutPodEvents(rows)
	if hidden != 2 {
		t.Errorf("hidden %d, want 2", hidden)
	}
	if len(shown)+hidden != len(rows) {
		t.Errorf("%d shown and %d hidden are not the %d rows: nothing may be dropped", len(shown), hidden, len(rows))
	}
	for _, r := range shown {
		if str(r.Cells["source"]) == "Pod event" {
			t.Errorf("a pod event is still shown: %v", r.Cells)
		}
	}
	if len(rows) != 5 { // Created, two pod events, the unmapped event and the migration event
		t.Errorf("the table itself keeps all rows: %s", dump(rows))
	}
}

func TestAWarningPodEventStaysInTheListAndIsNotCountedAsHidden(t *testing.T) {
	w := world{of: map[string][]string{
		kVMs: {vm("web", "", ``)},
		kEvents: {
			event("e1", "Pod", "virt-launcher-web-abcde", "Warning", "FailedMount", "2026-11-19T11:00:00Z", "Unable to attach or mount volumes"),
			event("e2", "Pod", "virt-launcher-web-abcde", "Warning", "BackOff", "2026-11-19T11:00:30Z", "Back-off restarting failed container"),
			event("e3", "Pod", "virt-launcher-web-abcde", "Normal", "Pulled", "2026-11-19T11:01:00Z", "Container image pulled"),
		},
	}}
	shown, hidden := activity.WithoutPodEvents(w.rows(t, "prod", "web"))
	if hidden != 1 {
		t.Errorf("only the Normal pod event is hidden, hidden %d: %s", hidden, dump(shown))
	}
	warnings := 0
	for _, r := range shown {
		if r.Cells["outcome"] == "Warning" {
			warnings++
		}
	}
	if warnings != 2 {
		t.Errorf("both Warning pod events stay: %s", dump(shown))
	}
}
