package fixtures_test

import (
	"testing"

	"github.com/neil1taylor/virtlens/internal/fixtures"
)

// The sanitiser's rules changed for the platform-strings ticket: a word of a customer's name never changes a
// string the platform defines (a network type, a key, an alert label, a rule), so a bundle made by the version before
// must be captured again.
func TestSanitisationVersionTwentySix(t *testing.T) {
	if fixtures.SanitisationVersion != 26 {
		t.Fatal(fixtures.SanitisationVersion)
	}
}
