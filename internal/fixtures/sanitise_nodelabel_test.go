package fixtures_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/metrics/fakeprom"
)

// The deprecated machine type figure names its node in a `node` label. A node the
// inventory does not hold (it was removed since) must be hidden like one it does.
func TestANodeLabelOfAMetricIsHidden(t *testing.T) {
	b := seededBundle()
	b.Prometheus = map[string]json.RawMessage{
		"m17-deprecated-machine-types": fakeprom.Vector([]string{"machine_type", "pc-i440fx-rhel7.6.0", "node", "zetabox", "1"}),
	}
	out, err := fixtures.Sanitise(b, identity())
	if err != nil {
		t.Fatal(err)
	}
	_, content := written(t, out)
	if strings.Contains(strings.ToLower(content), "zetabox") {
		t.Error("the node's real name survived in the bundle")
	}
	if !strings.Contains(content, "pc-i440fx-rhel7.6.0") {
		t.Error("the machine type names nothing of the customer's and should stay")
	}
}
