// Package noticegen makes the third-party notices of the Go modules linked into the virtlens binary: each
// module's version, licence and source, and each licence text once. It is used by tools/notices and by the
// tests that keep the committed notices current; the binary itself does not link it.
package noticegen

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/neil1taylor/virtlens/internal/diagramtext"
)

// Allowed are the licences a linked module may be under. The list is the set found in the binary's modules
// when it was written: a module under any other licence fails the build until the owner decides it. A licence
// that asks for the source of the module to be offered (MPL-2.0, EPL-2.0) is not here because no Go module
// under it is linked; add it with a source note when one is.
var Allowed = map[string]bool{
	"MIT": true, "BSD-2-Clause": true, "BSD-3-Clause": true, "Apache-2.0": true, "ISC": true,
}

// Module is one linked Go module: its path, version and the folder of its source in the module cache.
type Module struct{ Path, Version, Dir string }

var space = regexp.MustCompile(`\s+`)

// Classify names the licence a text is, or returns "" when it is none of those it knows. A text that holds
// a copyleft licence anywhere is named GPL, LGPL or AGPL, so it can never pass for a permissive one.
func Classify(text string) string {
	t := strings.ToLower(space.ReplaceAllString(text, " "))
	has := func(s string) bool { return strings.Contains(t, s) }
	switch {
	case has("gnu affero general public license"):
		return "AGPL"
	case has("gnu lesser general public license"):
		return "LGPL"
	case has("gnu general public license"):
		return "GPL"
	case has("apache license") && has("version 2.0, january 2004"):
		return "Apache-2.0"
	case has("permission is hereby granted, free of charge"):
		return "MIT"
	case has("permission to use, copy, modify, and/or distribute this software for any purpose with or without fee"):
		return "ISC"
	case has("redistribution and use in source and binary forms"):
		switch {
		case has("all advertising materials"):
			return "BSD-4-Clause"
		case has("neither the name"):
			return "BSD-3-Clause"
		case has("redistributions in binary form must reproduce"):
			return "BSD-2-Clause"
		}
	}
	return ""
}

var licenceFile = regexp.MustCompile(`(?i)^(licen[cs]e|copying|unlicense|notice)`)

type file struct{ name, text string }

type entry struct {
	Module
	licence string
	files   []file
}

func read(m Module) (entry, error) {
	e := entry{Module: m}
	names, err := os.ReadDir(m.Dir)
	if err != nil {
		return e, fmt.Errorf("%s %s: %w", m.Path, m.Version, err)
	}
	var found []string
	for _, n := range names {
		if !n.IsDir() && licenceFile.MatchString(n.Name()) {
			found = append(found, n.Name())
		}
	}
	sort.Strings(found)
	for _, name := range found {
		b, err := os.ReadFile(filepath.Join(m.Dir, name))
		if err != nil {
			return e, fmt.Errorf("%s %s: %w", m.Path, m.Version, err)
		}
		e.files = append(e.files, file{name, strings.TrimSpace(strings.ReplaceAll(string(b), "\r\n", "\n"))})
	}
	for _, f := range e.files {
		if strings.HasPrefix(strings.ToUpper(f.name), "NOTICE") {
			continue
		}
		l := Classify(f.text)
		if !Allowed[l] {
			return e, fmt.Errorf("%s %s: %s is under a licence that is not allowed or not known (%q); the owner decides", m.Path, m.Version, f.name, l)
		}
		if e.licence == "" {
			e.licence = l
		} else if e.licence != l {
			e.licence += " and " + l
		}
	}
	if e.licence == "" {
		return e, fmt.Errorf("%s %s: no licence file in %s", m.Path, m.Version, m.Dir)
	}
	return e, nil
}

// Render makes the notices page (Markdown) for the modules.
func Render(mods []Module) (string, error) { return RenderWithOwn(Module{}, mods) }

// RenderWithOwn makes the page for the modules and names the program's own licence first, read from the licence file
// in own.Dir; a program with no known and allowed licence file is an error, like a module. An own with no Dir leaves
// the line out.
func RenderWithOwn(own Module, mods []Module) (string, error) {
	return RenderWithDiagram(own, mods, diagramtext.Diagram{})
}

// RenderWithDiagram is RenderWithOwn with the page's diagram shown after its short description. A Diagram with no
// Slug leaves it out.
func RenderWithDiagram(own Module, mods []Module, diagram diagramtext.Diagram) (string, error) {
	if len(mods) == 0 {
		return "", errors.New("no modules to make notices for")
	}
	entries := make([]entry, 0, len(mods))
	var problems []string
	for _, m := range mods {
		e, err := read(m)
		if err != nil {
			problems = append(problems, err.Error())
			continue
		}
		entries = append(entries, e)
	}
	if len(problems) > 0 {
		sort.Strings(problems)
		return "", errors.New(strings.Join(problems, "\n"))
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Path < entries[j].Path })
	var ownEntry *entry
	if own.Dir != "" {
		e, err := read(own)
		if err != nil {
			return "", err
		}
		ownEntry = &e
	}

	type text struct {
		body  string
		users []string
	}
	texts := map[string]*text{}
	var order []string
	add := func(body, user string) {
		sum := sha256.Sum256([]byte(body))
		h := hex.EncodeToString(sum[:])[:12]
		if texts[h] == nil {
			texts[h] = &text{body: body}
			order = append(order, h)
		}
		texts[h].users = append(texts[h].users, user)
	}
	var b strings.Builder
	b.WriteString("# Read the licences of the modules VirtLens links\n\n")
	b.WriteString("This page lists the Go modules linked into the virtlens program, each module's version and licence, and the full text of every licence.\n\n")
	if diagram.Slug != "" {
		b.WriteString(diagram.Block("images/" + diagram.Slug + ".drawio.svg"))
		b.WriteString("\n")
	}
	b.WriteString("This page is generated by `make notices` from the modules linked into virtlens. VirtLens is one program. It links the Go modules listed here, and the Go standard library, under their own licences. ")
	b.WriteString("Each licence text is given in full in the section Licence texts. The web interface that the program serves holds the browser packages listed in the file `/third-party-notices.txt` on the same server, ")
	b.WriteString("and the optional console plugin image serves its own list of packages at the same path. The list is made from the binary's own dependencies, ")
	b.WriteString("for Linux, macOS and Windows, so a module the program does not link is not named.\n\n")
	if ownEntry != nil {
		fmt.Fprintf(&b, "## VirtLens\n\nVirtLens is licensed under %s. The licence text is given in the section Licence texts, with the others.\n\n", ownEntry.licence)
		for _, f := range ownEntry.files {
			add(f.text, "VirtLens "+f.name)
		}
	}
	b.WriteString("## Go modules\n\n| Module | Version | Licence | Source |\n| --- | --- | --- | --- |\n")
	for _, e := range entries {
		fmt.Fprintf(&b, "| `%s` | `%s` | %s | https://pkg.go.dev/%s@%s |\n", e.Path, e.Version, e.licence, e.Path, e.Version)
		for _, f := range e.files {
			add(f.text, e.Path+" "+f.name)
		}
	}
	b.WriteString("\nThe Go standard library, which the program also holds, is under the BSD-3-Clause licence of The Go Authors. Its text is the same as the one in the section Licence texts for the `golang.org/x` modules.\n\n## Licence texts\n\n")
	for _, t := range texts {
		sort.Strings(t.users)
	}
	sort.Slice(order, func(i, j int) bool { return texts[order[i]].users[0] < texts[order[j]].users[0] })
	for _, h := range order {
		t := texts[h]
		fence := "```"
		for strings.Contains(t.body, fence) {
			fence += "`"
		}
		fmt.Fprintf(&b, "### %s\n\nUsed by: %s\n\n%s\n%s\n%s\n\n", h, strings.Join(t.users, ", "), fence, t.body, fence)
	}
	return strings.TrimRight(b.String(), "\n") + "\n", nil
}

// Collect lists the third-party modules the package pkg links on each of the given operating systems
// (linux, darwin, windows), run from the module root. It asks the go tool for the dependencies of the
// package with cgo off, as the release builds are, and joins the answers, because a module such as
// golang.org/x/sys can be linked on one system and not another. The main module is left out.
func Collect(root, pkg string, systems []string) ([]Module, error) {
	seen := map[string]Module{}
	for _, goos := range systems {
		cmd := exec.Command("go", "list", "-deps", "-f", `{{with .Module}}{{if .Version}}{{.Path}} {{.Version}} {{.Dir}}{{end}}{{end}}`, pkg)
		cmd.Dir = root
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS="+goos, "GOARCH=amd64", "GOFLAGS=-mod=readonly")
		out, err := cmd.Output()
		if err != nil {
			var ee *exec.ExitError
			if errors.As(err, &ee) {
				return nil, fmt.Errorf("go list for %s: %w: %s", goos, err, ee.Stderr)
			}
			return nil, fmt.Errorf("go list for %s: %w", goos, err)
		}
		for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
			f := strings.Fields(line)
			if len(f) < 3 {
				continue
			}
			seen[f[0]] = Module{f[0], f[1], strings.Join(f[2:], " ")}
		}
	}
	mods := make([]Module, 0, len(seen))
	for _, m := range seen {
		mods = append(mods, m)
	}
	sort.Slice(mods, func(i, j int) bool { return mods[i].Path < mods[j].Path })
	return mods, nil
}

// Systems are the operating systems the release builds binaries for.
var Systems = []string{"linux", "darwin", "windows"}

// Page makes the notices page of the virtlens binary, run from the module root.
func Page(root string) (string, error) {
	mods, err := Collect(root, "./cmd/virtlens", Systems)
	if err != nil {
		return "", err
	}
	layout, err := os.ReadFile(filepath.Join(root, "docs", "diagrams", "layouts", "notices.json"))
	if err != nil {
		return "", err
	}
	d, err := diagramtext.FromLayout("notices", layout)
	if err != nil {
		return "", err
	}
	return RenderWithDiagram(Module{Path: "VirtLens", Dir: root}, mods, d)
}
