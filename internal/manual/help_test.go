package manual_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/manual"
)

const goodSlugs = `{
  "tables": {"vms": "table-vms"},
  "reports": {"rightsize": "report-rightsize"},
  "webPages": {"vms": {"page": "table-vms"}, "dashboard": {"page": null, "reason": "Not written."}},
  "pluginPages": {"virtlens-health": {"page": "report-rightsize"}, "node-tab": {"page": null, "reason": "Not written."}}
}`

func helpManual(t *testing.T) *manual.Manual {
	t.Helper()
	src := withReference("# Reference\ntable-vms\nreport-rightsize\n", map[string]string{
		"reference/table-vms.md":        "# Virtual machines\n\ntext",
		"reference/report-rightsize.md": "# Right-sizing\n\ntext",
	})
	m, err := manual.Load(src, manual.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestHelpGivesEachPageTheAddressAndTitleOfItsManualPage(t *testing.T) {
	h, err := helpManual(t).Help([]byte(goodSlugs))
	if err != nil {
		t.Fatal(err)
	}
	if got := h.Tables["vms"]; got.Path != "/docs/table-vms" || got.Title != "Virtual machines" {
		t.Errorf("table vms: %+v", got)
	}
	if got := h.Reports["rightsize"]; got.Path != "/docs/report-rightsize" || got.Title != "Right-sizing" {
		t.Errorf("report rightsize: %+v", got)
	}
	if got := h.Pages["vms"]; got.Path != "/docs/table-vms" {
		t.Errorf("page vms: %+v", got)
	}
	if got := h.PluginPages["virtlens-health"]; got.Path != "/docs/report-rightsize" {
		t.Errorf("plugin page: %+v", got)
	}
}

func TestAPageWithNoManualPageGetsTheContentsNotAnAddressThatGoesNowhere(t *testing.T) {
	h, err := helpManual(t).Help([]byte(goodSlugs))
	if err != nil {
		t.Fatal(err)
	}
	if h.Contents.Path != "/docs/" || h.Contents.Title == "" {
		t.Fatalf("contents: %+v", h.Contents)
	}
	for name, got := range map[string]manual.HelpEntry{"dashboard": h.Pages["dashboard"], "node-tab": h.PluginPages["node-tab"]} {
		if got != h.Contents {
			t.Errorf("%s: %+v, want the contents %+v", name, got, h.Contents)
		}
	}
}

func TestHelpRefusesWhatWouldMakeALinkThatGoesNowhere(t *testing.T) {
	bad := map[string]string{
		"a table whose page does not exist":         `{"tables": {"vms": "table-ghost"}}`,
		"a report whose page does not exist":        `{"reports": {"x": "report-ghost"}}`,
		"a web page whose page does not exist":      `{"webPages": {"x": {"page": "ghost"}}}`,
		"a plugin page whose page does not exist":   `{"pluginPages": {"x": {"page": "ghost"}}}`,
		"a web page with a null page and no reason": `{"webPages": {"x": {"page": null}}}`,
		"a plugin page with an empty entry":         `{"pluginPages": {"x": {}}}`,
		"an address instead of a page name":         `{"tables": {"vms": "/docs/table-vms"}}`,
		"a page name with a fragment":               `{"tables": {"vms": "table-vms#columns"}}`,
		"text that is not JSON":                     `not json`,
		"an unknown top-level field":                `{"tabels": {}}`,
	}
	for name, src := range bad {
		t.Run(name, func(t *testing.T) {
			if _, err := helpManual(t).Help([]byte(src)); err == nil {
				t.Fatal("Help accepted it")
			}
		})
	}
}

func TestTheHelpAnswerIsJSONThatAnyoneMayReadAndNothingElseMayAsk(t *testing.T) {
	h, err := helpManual(t).Help([]byte(goodSlugs))
	if err != nil {
		t.Fatal(err)
	}
	rec, body := get(t, h.Handler(), "GET", "/api/v1/help")
	if rec.Code != 200 || !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("%d %s", rec.Code, rec.Header().Get("Content-Type"))
	}
	var out struct {
		Contents    manual.HelpEntry            `json:"contents"`
		Tables      map[string]manual.HelpEntry `json:"tables"`
		Reports     map[string]manual.HelpEntry `json:"reports"`
		Pages       map[string]manual.HelpEntry `json:"pages"`
		PluginPages map[string]manual.HelpEntry `json:"pluginPages"`
	}
	if err := json.Unmarshal([]byte(body), &out); err != nil {
		t.Fatal(err)
	}
	if out.Tables["vms"].Path != "/docs/table-vms" || out.Pages["dashboard"].Path != "/docs/" || out.PluginPages["node-tab"].Path != "/docs/" || out.Contents.Path != "/docs/" {
		t.Errorf("%s", body)
	}
	if rec.Header().Get("Set-Cookie") != "" {
		t.Error("the help answer sets a cookie")
	}
	for _, method := range []string{"POST", "PUT", "DELETE"} {
		if rec, _ := get(t, h.Handler(), method, "/api/v1/help"); rec.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s: %d", method, rec.Code)
		}
	}
}
