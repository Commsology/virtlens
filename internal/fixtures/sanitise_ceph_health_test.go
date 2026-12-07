package fixtures_test

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/metrics/fakeprom"
)

// The names of Ceph's health checks are Ceph's own vocabulary. The lab bundle numbered the three raised
// ones vm-001 to vm-003 because the sanitiser took every `name` label for an object name.
func TestCephHealthCheckNamesAreKeptAndOtherNameLabelsAreStillRenamed(t *testing.T) {
	checks := []string{"AUTH_INSECURE_CLIENT_KEY_TYPE", "AUTH_INSECURE_KEYS_ALLOWED", "OSD_DOWN", "POOL_NEAR_FULL", "PG_DEGRADED"}
	var rows [][]string
	for _, c := range checks {
		rows = append(rows, []string{"name", c, "severity", "HEALTH_WARN", "1"})
	}
	b := seededBundle() // its cpu-usage answer has a `name` label that is a VM
	b.Prometheus["m15-ceph-health-detail"] = fakeprom.Vector(rows...)
	b.Prometheus["m15-ceph-metadata"] = fakeprom.Vector([]string{"pool_id", "99", "name", "acme-fast-pool", "1"}, []string{"pool_id", "98", "name", "ACME_SLOW_POOL", "1"})
	out, err := fixtures.Sanitise(b, identity())
	if err != nil {
		t.Fatal(err)
	}
	var detail struct {
		Data struct {
			Result []struct{ Metric map[string]string }
		}
	}
	if err := json.Unmarshal(out.Prometheus["m15-ceph-health-detail"], &detail); err != nil {
		t.Fatal(err)
	}
	if len(detail.Data.Result) != len(checks) {
		t.Fatalf("%d series", len(detail.Data.Result))
	}
	for i, r := range detail.Data.Result {
		if r.Metric["name"] != checks[i] || r.Metric["severity"] != "HEALTH_WARN" {
			t.Errorf("series %d reads %v, want %s", i, r.Metric, checks[i])
		}
	}
	_, content := written(t, out)
	for _, s := range []string{"payroll-db-01", "acme-fast-pool", "ACME_SLOW_POOL"} {
		if strings.Contains(content, s) {
			t.Errorf("%q survived: a name label outside the Ceph health series is no longer renamed", s)
		}
	}
	if !regexp.MustCompile(`"name":"vm-[0-9]{3}"`).MatchString(content) {
		t.Error("the VM's name label in the other series was not given a VM fake")
	}
}

// Only the vocabulary is kept: a check name that is not shaped like Ceph's (capitals, digits and
// underscores) is still taken for a customer's name, so a series that is not Ceph's cannot carry one through.
func TestAHealthSeriesNameThatIsNotCephVocabularyIsStillRenamed(t *testing.T) {
	b := seededBundle()
	b.Prometheus["m15-ceph-health-detail"] = fakeprom.Vector([]string{"name", "zz-unknown-thing", "severity", "HEALTH_WARN", "1"})
	out, err := fixtures.Sanitise(b, identity())
	if err != nil {
		t.Fatal(err)
	}
	if _, content := written(t, out); strings.Contains(content, "zz-unknown-thing") {
		t.Error("a name that is not a Ceph check name survived")
	}
}

// A raw ceph_health_detail series carries its metric name; the rule follows the series, not only the query id.
func TestARawCephHealthDetailSeriesKeepsItsCheckNames(t *testing.T) {
	b := seededBundle()
	b.Prometheus["adhoc"] = fakeprom.Vector([]string{"__name__", "ceph_health_detail", "name", "MON_DISK_LOW", "severity", "HEALTH_WARN", "1"})
	out, err := fixtures.Sanitise(b, identity())
	if err != nil {
		t.Fatal(err)
	}
	if _, content := written(t, out); !strings.Contains(content, `"name":"MON_DISK_LOW"`) {
		t.Error("MON_DISK_LOW was renamed")
	}
}
