package fixtures_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/metrics/fakeprom"
)

// Ceph names these pools itself; none says anything about a customer. The lab
// bundle's Ceph manager pool, ".mgr", came out as obj-001.
func TestCephsOwnPoolNamesAreKeptAndACustomersAreNot(t *testing.T) {
	builtin := []string{".mgr", ".nfs", ".rgw.root", "device_health_metrics", "default.rgw.control", "default.rgw.meta", "default.rgw.log",
		"default.rgw.buckets.index", "default.rgw.buckets.data", "default.rgw.buckets.non-ec"}
	var rows [][]string
	for i, name := range builtin {
		rows = append(rows, []string{"pool_id", string(rune('1' + i)), "name", name, "1"})
	}
	rows = append(rows, []string{"pool_id", "99", "name", "acme-fast-pool", "1"})
	b := seededBundle()
	b.Prometheus = map[string]json.RawMessage{"m15-ceph-metadata": fakeprom.Vector(rows...)}
	out, err := fixtures.Sanitise(b, identity())
	if err != nil {
		t.Fatal(err)
	}
	_, content := written(t, out)
	for _, name := range builtin {
		if !strings.Contains(content, `"name":"`+name+`"`) {
			t.Errorf("the Ceph pool %q was renamed", name)
		}
	}
	if strings.Contains(content, "acme-fast-pool") {
		t.Error("a customer's pool name survived")
	}
}
