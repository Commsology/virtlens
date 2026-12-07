package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/manualgen"
)

// The reference pages of the manual are made from the registries by internal/manualgen. This test makes them
// again and fails when the committed files differ, so a page cannot be out of date with its registry. To
// rewrite them, run `make manual`, which is
//
//	UPDATE_GOLDEN=1 go test ./cmd/virtlens -run TheReferencePagesAreWhatTheGeneratorMakes
//
// and review the diff.
const (
	referenceDir   = "../../docs/manual/reference"
	introDir       = "../../docs/manual-intros"
	contractFile   = "../../api/openapi.yaml"
	navFile        = "../../web/src/nav.ts"
	extensionsFile = "../../console-plugin/console-extensions.json"
	viewsDir       = "../../web/src/views"
	layoutDir      = "../../docs/diagrams/layouts"
)

// webPagesFile is the hand-written part of the web page list: the pages that are not tables, reports or the
// health view, with the manual page that explains each or the reason none does, and the view file of each page.
type webPagesFile struct {
	Pages     map[string]manualgen.Override `json:"pages"`
	ViewFiles map[string]string             `json:"viewFiles"`
	// PluginPages is the same for the console plugin: each route, and each tab it adds to a page of the console.
	PluginPages map[string]manualgen.Override `json:"pluginPages"`
}

func readWebPages(t *testing.T) webPagesFile {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(introDir, "web-pages.json"))
	if err != nil {
		t.Fatal(err)
	}
	var f webPagesFile
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil {
		t.Fatal(err)
	}
	return f
}

var usageList = regexp.MustCompile(`virtlens ([a-z|-]+)$`)

// commandNames are the commands run knows, read from its own usage message so a command added to run is not
// missed here.
func commandNames(t *testing.T) []string {
	t.Helper()
	err := run(nil, &bytes.Buffer{}, &bytes.Buffer{})
	if err == nil {
		t.Fatal("run with no arguments gave no usage")
	}
	m := usageList.FindStringSubmatch(err.Error())
	if m == nil {
		t.Fatalf("cannot read the commands from %q", err)
	}
	return strings.Split(m[1], "|")
}

// helpOf runs `virtlens <command> -h` and returns what it printed. The flag package writes to the process's
// standard error for some commands and to the writer given for others, so both are read.
func helpOf(t *testing.T, command string) string {
	t.Helper()
	tmp, err := os.CreateTemp(t.TempDir(), "stderr")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tmp.Close() }()
	saved := os.Stderr
	os.Stderr = tmp
	var out, errOut bytes.Buffer
	runErr := run([]string{command, "-h"}, &out, &errOut)
	os.Stderr = saved
	if runErr != nil && !errors.Is(runErr, flag.ErrHelp) {
		t.Fatalf("virtlens %s -h: %v", command, runErr)
	}
	raw, err := os.ReadFile(tmp.Name())
	if err != nil {
		t.Fatal(err)
	}
	return string(raw) + errOut.String()
}

// flagless are the commands that take no flags, so there is no -h text to read.
var flagless = map[string]bool{"version": true, "notices": true}

func referenceInput(t *testing.T) manualgen.Input {
	t.Helper()
	in, err := manualgen.FromRegistries()
	if err != nil {
		t.Fatal(err)
	}
	if in.Routes, err = manualgen.RoutesFromContract(contractFile); err != nil {
		t.Fatal(err)
	}
	for _, name := range commandNames(t) {
		if flagless[name] {
			in.Commands = append(in.Commands, manualgen.Command{Name: name})
			continue
		}
		help := helpOf(t, name)
		c, err := manualgen.ParseFlagHelp(name, help)
		if err != nil {
			t.Fatal(err)
		}
		if len(c.Flags) == 0 {
			t.Fatalf("virtlens %s -h listed no flags: %q", name, help)
		}
		in.Commands = append(in.Commands, c)
	}
	nav, err := os.ReadFile(navFile)
	if err != nil {
		t.Fatal(err)
	}
	if in.Nav, err = manualgen.ParseNav(string(nav)); err != nil {
		t.Fatal(err)
	}
	in.WebOverrides = readWebPages(t).Pages
	in.PluginOverrides = readWebPages(t).PluginPages
	in.Intros = map[string]string{}
	for _, g := range manualgen.Groups {
		b, err := os.ReadFile(filepath.Join(introDir, g+".md"))
		if err != nil {
			t.Fatal(err)
		}
		in.Intros[g] = string(b)
	}
	in.Diagrams = map[string]manualgen.Diagram{}
	for _, g := range manualgen.Groups {
		b, err := os.ReadFile(filepath.Join(layoutDir, "reference-"+g+".json"))
		if err != nil {
			t.Fatal(err)
		}
		if in.Diagrams[g], err = manualgen.DiagramFromLayout("reference-"+g, b); err != nil {
			t.Fatal(err)
		}
	}
	return in
}

func TestTheReferencePagesAreWhatTheGeneratorMakes(t *testing.T) {
	files, err := manualgen.Generate(referenceInput(t))
	if err != nil {
		t.Fatal(err)
	}
	if os.Getenv("UPDATE_GOLDEN") != "" {
		old, _ := filepath.Glob(filepath.Join(referenceDir, "*"))
		for _, f := range old {
			if err := os.Remove(f); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.MkdirAll(referenceDir, 0o755); err != nil {
			t.Fatal(err)
		}
		for name, body := range files {
			if err := os.WriteFile(filepath.Join(referenceDir, name), []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return
	}
	have, err := filepath.Glob(filepath.Join(referenceDir, "*"))
	if err != nil {
		t.Fatal(err)
	}
	onDisk := map[string]bool{}
	for _, f := range have {
		name := filepath.Base(f)
		onDisk[name] = true
		want, ok := files[name]
		if !ok {
			t.Errorf("%s is committed but the generator does not make it; run make manual", name)
			continue
		}
		got, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != want {
			t.Errorf("%s differs from what the generator makes; run make manual and review the diff", name)
		}
	}
	for name := range files {
		if !onDisk[name] {
			t.Errorf("%s is not committed; run make manual", name)
		}
	}
}

func TestEveryCommandHasItsFlagsDocumentedAndTheListIsComplete(t *testing.T) {
	names := commandNames(t)
	for _, want := range []string{"serve", "mcp", "capture", "export", "diff", "rbac", "check-cel", "healthcheck", "notices", "version"} {
		found := false
		for _, n := range names {
			found = found || n == want
		}
		if !found {
			t.Errorf("run's usage no longer lists %s", want)
		}
	}
	for _, n := range names {
		if flagless[n] {
			continue
		}
		c, err := manualgen.ParseFlagHelp(n, helpOf(t, n))
		if err != nil || len(c.Flags) == 0 {
			t.Errorf("virtlens %s: %v (%d flags)", n, err, len(c.Flags))
		}
	}
}

var (
	headingLine = regexp.MustCompile(`(?m)^(#{1,2}) (.+)$`)
	imageLine   = regexp.MustCompile(`!\[[^\]]+\]\((images/[a-z0-9-]+\.drawio\.svg)\)`)
)

// groupOf says which group's diagram a generated page shows.
func groupOf(slug string) string {
	switch {
	case slug == "reference-tables" || strings.HasPrefix(slug, "table-"):
		return "tables"
	case slug == "reference-reports" || strings.HasPrefix(slug, "report-"):
		return "reports"
	case slug == "reference-health-checks":
		return "health-checks"
	case slug == "reference-command-line" || strings.HasPrefix(slug, "command-"):
		return "command-line"
	}
	return "api"
}

// Every generated page meets the writing rules for a reference page: a title of 45 to 60 characters, a short
// description straight after it of 120 to 160, no section of more than 800 words, and the diagram of its group
// with a download link, a sentence on bold and grey, and a numbered key.
func TestEveryGeneratedPageMeetsTheWritingLimits(t *testing.T) {
	files, err := manualgen.Generate(referenceInput(t))
	if err != nil {
		t.Fatal(err)
	}
	pages := 0
	for name, body := range files {
		if !strings.HasSuffix(name, ".md") {
			continue
		}
		pages++
		slug := strings.TrimSuffix(name, ".md")
		lines := strings.Split(body, "\n")
		if !strings.HasPrefix(lines[0], "# ") {
			t.Errorf("%s does not start with its title", name)
			continue
		}
		if n := len([]rune(lines[0][2:])); n < 45 || n > 60 {
			t.Errorf("%s: the title %q is %d characters, not 45 to 60", name, lines[0][2:], n)
		}
		if n := len([]rune(lines[2])); lines[1] != "" || n < 120 || n > 160 {
			t.Errorf("%s: the short description is %d characters, not 120 to 160: %q", name, n, lines[2])
		}
		group := groupOf(slug)
		want := "images/reference-" + group + ".drawio.svg"
		if m := imageLine.FindStringSubmatch(body); m == nil || m[1] != want {
			t.Errorf("%s does not show the diagram %s", name, want)
		}
		for _, w := range []string{"[Download the diagram](" + want + ")", "Bold labels show ", "\n1. "} {
			if !strings.Contains(body, w) {
				t.Errorf("%s lacks %q", name, w)
			}
		}
		locs := headingLine.FindAllStringSubmatchIndex(body, -1)
		for i, l := range locs {
			end := len(body)
			if i+1 < len(locs) {
				end = locs[i+1][0]
			}
			words := 0
			for _, line := range strings.Split(body[l[1]:end], "\n") {
				if !strings.HasPrefix(line, "#") {
					words += len(strings.Fields(line))
				}
			}
			if words > 800 {
				t.Errorf("%s: the section %q is %d words, not at most 800", name, body[l[4]:l[5]], words)
			}
		}
	}
	if pages < 60 {
		t.Errorf("checked %d pages", pages)
	}
}
