package reports_test

import (
	"encoding/json"
	"os"
	"regexp"
	"testing"
	"unicode/utf8"

	"github.com/neil1taylor/virtlens/internal/reports"
)

type currencyFile struct {
	Rule  reports.CurrencyRule `json:"rule"`
	Cases []struct {
		Value string `json:"value"`
		Valid bool   `json:"valid"`
	} `json:"cases"`
}

// api/currency-cases.json holds the rule as the API must publish it and the cases it must give. The web
// interface and the console plugin read the rule from the API and are tested against the same file, so
// a rule changed in Go and not published, or published and not honoured, fails a test.
func readCurrencyFile(t *testing.T) currencyFile {
	t.Helper()
	raw, err := os.ReadFile("../../api/currency-cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var f currencyFile
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestTheServersCurrencyRuleGivesTheSharedCasesAnswers(t *testing.T) {
	for _, c := range readCurrencyFile(t).Cases {
		err := reports.Rates{Currency: c.Value}.Validate()
		if (err == nil) != c.Valid {
			t.Errorf("currency %q: valid=%v, error %v", c.Value, c.Valid, err)
		}
	}
}

func TestTheShowbackReportPublishesTheRuleTheServerValidatesWith(t *testing.T) {
	f := readCurrencyFile(t)
	r := showbackWorld(t).report(t, "showback")
	if r.Rates == nil || r.Rates.CurrencyRule != f.Rule {
		t.Fatalf("published rule %+v, want %+v", r.Rates, f.Rule)
	}
	pattern := regexp.MustCompile(r.Rates.CurrencyRule.Pattern)
	for _, c := range f.Cases {
		ok := pattern.MatchString(c.Value) && utf8.RuneCountInString(c.Value) <= r.Rates.CurrencyRule.MaxLength
		if ok != c.Valid {
			t.Errorf("published rule on %q: %v, want %v", c.Value, ok, c.Valid)
		}
	}
}
