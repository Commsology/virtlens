package main

import (
	"bytes"
	"io/fs"
	"regexp"
	"sort"
	"strings"
	"testing"

	docs "github.com/neil1taylor/virtlens/docs/manual"
)

// The manual shows commands. A command or a flag that the program does not have would send a reader to an error, so
// every `virtlens ...` command in a code block or a code span is read here against the flags the program itself
// reports with -h, and so is every code span that is only a flag.

var subcommands = []string{"serve", "mcp", "capture", "export", "diff", "rbac", "check-cel", "healthcheck", "notices", "version"}

// flagsOf is the flags of one subcommand, as the program lists them for -h.
func flagsOf(t *testing.T, sub string) map[string]bool {
	t.Helper()
	out := map[string]bool{}
	if flagless[sub] {
		return out
	}
	var stderr bytes.Buffer
	_ = run([]string{sub, "-h"}, &bytes.Buffer{}, &stderr)
	for _, m := range regexp.MustCompile(`(?m)^\s+--?([A-Za-z0-9][A-Za-z0-9-]*)`).FindAllStringSubmatch(stderr.String(), -1) {
		out[m[1]] = true
	}
	if len(out) == 0 {
		t.Fatalf("virtlens %s -h listed no flags: %q", sub, stderr.String())
	}
	return out
}

var (
	fence      = regexp.MustCompile("(?s)```[a-z]*\n(.*?)```")
	span       = regexp.MustCompile("`([^`\n]+)`")
	flagToken  = regexp.MustCompile(`^--?[A-Za-z][A-Za-z0-9-]*(=.*)?$`)
	flagOnly   = regexp.MustCompile(`^--[a-z][a-z0-9-]*(=\S*)?( <[a-z -]+>)?$`)
	foreign    = map[string]bool{"no-hooks": true, "set": true, "dry-run": true, "pass-access-token": true, "scope": true} // options of Helm, and of the sign-in proxy
	endOfOrder = regexp.MustCompile(`\s*(\||>|;|&&)`)
)

// commandsIn lists the `virtlens ...` commands in a page: each logical line of a code block that starts with the
// program's name (a line that ends in a backslash goes on), and each code span that starts with it. Anything from a
// pipe, a redirect or a semicolon on belongs to another program.
func commandsIn(page string) []string {
	var out []string
	add := func(line string) {
		line = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "$ "))
		if loc := endOfOrder.FindStringIndex(line); loc != nil {
			line = line[:loc[0]]
		}
		if strings.HasPrefix(line, "virtlens ") {
			out = append(out, strings.TrimSpace(line))
		}
	}
	for _, block := range fence.FindAllStringSubmatch(page, -1) {
		var logical strings.Builder
		for _, line := range strings.Split(block[1], "\n") {
			if strings.HasSuffix(line, "\\") {
				logical.WriteString(strings.TrimSuffix(line, "\\") + " ")
				continue
			}
			logical.WriteString(line)
			add(logical.String())
			logical.Reset()
		}
	}
	for _, m := range span.FindAllStringSubmatch(fence.ReplaceAllString(page, ""), -1) {
		add(m[1])
	}
	return out
}

// flagSpansIn lists the code spans that are only a flag, such as `--loki-url` or `--kubeconfig <file>`.
func flagSpansIn(page string) []string {
	var out []string
	for _, m := range span.FindAllStringSubmatch(fence.ReplaceAllString(page, ""), -1) {
		if flagOnly.MatchString(m[1]) {
			out = append(out, m[1])
		}
	}
	return out
}

// commandProblems says what in the page is not a command or flag of the program.
func commandProblems(page string, flags map[string]map[string]bool) []string {
	var problems []string
	for _, c := range commandsIn(page) {
		tokens := strings.Fields(c)
		if len(tokens) < 2 {
			problems = append(problems, c+": a command needs a subcommand")
			continue
		}
		set, ok := flags[tokens[1]]
		if !ok {
			problems = append(problems, c+": virtlens has no command "+tokens[1])
			continue
		}
		for _, tok := range tokens[2:] {
			if !flagToken.MatchString(tok) {
				continue
			}
			name, _, _ := strings.Cut(strings.TrimLeft(tok, "-"), "=")
			if !set[name] {
				problems = append(problems, c+": virtlens "+tokens[1]+" has no flag --"+name)
			}
		}
	}
	for _, f := range flagSpansIn(page) {
		name, _, _ := strings.Cut(strings.TrimLeft(strings.Fields(f)[0], "-"), "=")
		found := foreign[name]
		for _, set := range flags {
			found = found || set[name]
		}
		if !found {
			problems = append(problems, f+": no virtlens command has the flag --"+name)
		}
	}
	return problems
}

func TestACommandOrFlagThatTheProgramDoesNotHaveIsReported(t *testing.T) {
	flags := map[string]map[string]bool{
		"serve":   {"demo": true, "login": true, "bind": true},
		"export":  {"o": true, "layout": true, "s3-url": true},
		"rbac":    {"name": true},
		"version": {},
	}
	good := "Run `virtlens serve --demo`, then:\n\n```\n$ virtlens export --layout=rvtools \\\n  -o report.xlsx\nvirtlens rbac | oc apply -f -\nvirtlens version\n```\n\nSet `--login` and `--bind <address>`; the helm option `--no-hooks` is not ours."
	if got := commandProblems(good, flags); len(got) != 0 {
		t.Errorf("right commands gave %v", got)
	}
	for name, page := range map[string]string{
		"an unknown command in a span":      "Run `virtlens frobnicate`.",
		"an unknown flag in a span":         "Run `virtlens serve --nosuchflag`.",
		"an unknown flag in a block":        "```\nvirtlens export --layout rvtools --nosuchflag\n```",
		"a flag of another command":         "Run `virtlens rbac --demo`.",
		"a flag on a continued line":        "```\nvirtlens export \\\n  --layout=native \\\n  --nope=1\n```",
		"a flag on a line after a $ prompt": "```\n$ virtlens serve --nope\n```",
		"a flag span of no command":         "Use `--nosuchflag` to change it.",
		"a flag span with a value":          "Use `--nosuchflag=5` to change it.",
		"a command with no subcommand":      "Run `virtlens --demo`.",
	} {
		if got := commandProblems(page, flags); len(got) != 1 {
			t.Errorf("%s: got %v, want one problem", name, got)
		}
	}
}

func TestEveryVirtlensCommandAndFlagInTheManualExists(t *testing.T) {
	flags := map[string]map[string]bool{}
	for _, sub := range subcommands {
		flags[sub] = flagsOf(t, sub)
	}
	pages, err := fs.Glob(docs.Files(), "*.md")
	if err != nil || len(pages) < 10 {
		t.Fatalf("found %d manual pages: %v", len(pages), err)
	}
	sort.Strings(pages)
	seen := 0
	for _, name := range pages {
		b, err := fs.ReadFile(docs.Files(), name)
		if err != nil {
			t.Fatal(err)
		}
		seen += len(commandsIn(string(b)))
		for _, p := range commandProblems(string(b), flags) {
			t.Errorf("%s: %s", name, p)
		}
	}
	if seen < 10 {
		t.Errorf("the manual shows only %d commands; the check no longer reads them", seen)
	}
}
