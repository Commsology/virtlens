package noticegen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/diagramtext"
)

const mit = `MIT License

Copyright (c) 2020 Someone

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction.`

const bsd2 = `Copyright (c) 2020 Someone. All rights reserved.

Redistribution and use in source and binary forms, with or without
modification, are permitted provided that the following conditions are met:

1. Redistributions of source code must retain the above copyright notice.
2. Redistributions in binary form must reproduce the above copyright notice.`

const bsd3 = `Copyright (c) 2020 Someone.

Redistribution and use in source and binary forms, with or without
modification, are permitted provided that the following conditions are met:

   * Redistributions of source code must retain the above copyright notice.
   * Neither the name of Someone nor the names of its contributors may be used
     to endorse or promote products derived from this software.`

const apache = `                                 Apache License
                           Version 2.0, January 2004
                        http://www.apache.org/licenses/`

const gpl = `GNU GENERAL PUBLIC LICENSE
Version 3, 29 June 2007`

func TestClassifyNamesTheLicencesItKnows(t *testing.T) {
	for want, text := range map[string]string{
		"MIT": mit, "BSD-2-Clause": bsd2, "BSD-3-Clause": bsd3, "Apache-2.0": apache,
		"ISC": "Permission to use, copy, modify, and/or distribute this software for any purpose with or without fee is hereby granted",
	} {
		if got := Classify(text); got != want {
			t.Errorf("Classify(%s text) = %q", want, got)
		}
	}
}

func TestClassifyDoesNotGuess(t *testing.T) {
	for name, text := range map[string]string{
		"empty":         "",
		"made up":       "You may use this however you like as long as you tell nobody.",
		"copyleft":      gpl,
		"lesser":        "GNU LESSER GENERAL PUBLIC LICENSE Version 3",
		"four clauses":  bsd3 + "\n* All advertising materials mentioning features of this software must display the following acknowledgement",
		"mit with gpl":  mit + "\n\n" + gpl,
		"mentions MIT":  "Dual licensed. See the MIT website for the terms.",
		"no permission": "MIT License. All rights reserved.",
	} {
		if got := Classify(text); Allowed[got] {
			t.Errorf("%s: classified as the allowed licence %q", name, got)
		}
	}
	if Allowed[Classify(gpl)] || Classify(gpl) == "" {
		t.Errorf("a GPL text should be named and denied, got %q", Classify(gpl))
	}
}

func writeModule(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestRenderListsEveryModuleWithItsLicenceAndTextOnce(t *testing.T) {
	a := writeModule(t, map[string]string{"LICENSE": mit})
	b := writeModule(t, map[string]string{"LICENSE": mit, "NOTICE": "Notice of b"})
	c := writeModule(t, map[string]string{"LICENSE": apache})
	out, err := Render([]Module{{"example.com/c", "v3.0.0", c}, {"example.com/a", "v1.0.0", a}, {"example.com/b", "v2.0.0", b}})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"example.com/a", "v1.0.0", "example.com/b", "example.com/c", "Apache-2.0", "Notice of b", "Permission is hereby granted"} {
		if !strings.Contains(out, want) {
			t.Errorf("the output lacks %q", want)
		}
	}
	if n := strings.Count(out, "Permission is hereby granted"); n != 1 {
		t.Errorf("the MIT text is given %d times, want once", n)
	}
	if strings.Index(out, "example.com/a") > strings.Index(out, "example.com/b") {
		t.Error("the modules are not in order")
	}
	again, _ := Render([]Module{{"example.com/b", "v2.0.0", b}, {"example.com/a", "v1.0.0", a}, {"example.com/c", "v3.0.0", c}})
	if again != out {
		t.Error("the output depends on the order the modules are given in")
	}
}

func TestRenderRefusesWhatItCannotAccountFor(t *testing.T) {
	cases := map[string]map[string]string{
		"no licence file":              {"README.md": "hello"},
		"unknown licence":              {"LICENSE": "Do what you like."},
		"denied licence":               {"LICENSE": gpl},
		"a second file that is denied": {"LICENSE": mit, "LICENSE.extra": gpl},
	}
	for name, files := range cases {
		dir := writeModule(t, files)
		_, err := Render([]Module{{"example.com/x", "v1.0.0", dir}})
		if err == nil {
			t.Errorf("%s: no error", name)
			continue
		}
		if !strings.Contains(err.Error(), "example.com/x") {
			t.Errorf("%s: the error does not name the module: %v", name, err)
		}
	}
	if _, err := Render(nil); err == nil {
		t.Error("an empty list of modules gave no error")
	}
}

func TestTheAllowedLicencesAreTheOnesFoundInTheBinaryAndNoCopyleft(t *testing.T) {
	for _, bad := range []string{"GPL-2.0", "GPL-3.0", "AGPL-3.0", "LGPL-3.0", "SSPL", "BUSL"} {
		if Allowed[bad] {
			t.Errorf("%s is allowed", bad)
		}
	}
	for _, ok := range []string{"MIT", "BSD-2-Clause", "BSD-3-Clause", "Apache-2.0"} {
		if !Allowed[ok] {
			t.Errorf("%s is not allowed", ok)
		}
	}
}

func TestCollectNamesTheModulesTheBinaryLinksOnEachSystem(t *testing.T) {
	mods, err := Collect(filepath.Join("..", ".."), "./cmd/virtlens", []string{"linux", "darwin", "windows"})
	if err != nil {
		t.Fatal(err)
	}
	have := map[string]Module{}
	for _, m := range mods {
		have[m.Path] = m
		if m.Version == "" || m.Dir == "" {
			t.Errorf("%s has no version or folder", m.Path)
		}
	}
	for _, want := range []string{"github.com/yuin/goldmark", "k8s.io/client-go", "golang.org/x/sys"} {
		if _, ok := have[want]; !ok {
			t.Errorf("%s is linked and not listed", want)
		}
	}
	if _, ok := have["github.com/neil1taylor/virtlens"]; ok {
		t.Error("VirtLens itself is listed as a third party")
	}
	if len(mods) < 50 {
		t.Errorf("only %d modules", len(mods))
	}
}

func TestTheProgramsOwnLicenceIsNamedFirstAndItsTextIsGiven(t *testing.T) {
	own := writeModule(t, map[string]string{"LICENSE": apache})
	dep := writeModule(t, map[string]string{"LICENSE": mit})
	out, err := RenderWithOwn(Module{"VirtLens", "", own}, []Module{{"example.com/a", "v1.0.0", dep}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "VirtLens is licensed under Apache-2.0") {
		t.Errorf("the page does not state the program's own licence:\n%.600s", out)
	}
	if strings.Index(out, "VirtLens is licensed under") > strings.Index(out, "## Go modules") {
		t.Error("the program's own licence is not named before the modules")
	}
	if !strings.Contains(out, "Used by: VirtLens") || strings.Count(out, "Apache License") != 1 {
		t.Error("the licence text is not given once with VirtLens among its users")
	}
}

func TestTheProgramsOwnLicenceMustBeKnownAndAllowed(t *testing.T) {
	dep := writeModule(t, map[string]string{"LICENSE": mit})
	for name, files := range map[string]map[string]string{"none": {"README": "x"}, "unknown": {"LICENSE": "Do what you like."}, "copyleft": {"LICENSE": gpl}} {
		own := writeModule(t, files)
		if _, err := RenderWithOwn(Module{"VirtLens", "", own}, []Module{{"example.com/a", "v1.0.0", dep}}); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestThePageHasATitleAndDescriptionWithinTheLimitsAndNoPositionalWords(t *testing.T) {
	a := writeModule(t, map[string]string{"LICENSE": mit})
	out, err := Render([]Module{{"example.com/a", "v1.0.0", a}})
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(out, "\n")
	if n := len([]rune(lines[0])) - 2; !strings.HasPrefix(lines[0], "# ") || n < 45 || n > 60 {
		t.Errorf("the title %q is %d characters, not 45 to 60", lines[0], n)
	}
	if n := len([]rune(lines[2])); lines[1] != "" || n < 120 || n > 160 {
		t.Errorf("the short description is %d characters, not 120 to 160: %q", n, lines[2])
	}
	for _, word := range []string{" above ", " below "} {
		if strings.Contains(out, word) {
			t.Errorf("the page points by position with %q", word)
		}
	}
}

func TestADiagramGivenToThePageIsShownAfterTheDescription(t *testing.T) {
	a := writeModule(t, map[string]string{"LICENSE": mit})
	d := diagramtext.Diagram{Slug: "notices", Alt: "A diagram.", Sentence: "Bold labels show the notices.", Key: []string{"1. One."}}
	out, err := RenderWithDiagram(Module{}, []Module{{"example.com/a", "v1.0.0", a}}, d)
	if err != nil {
		t.Fatal(err)
	}
	if i, j := strings.Index(out, "](images/notices.drawio.svg)"), strings.Index(out, "## Go modules"); i < 0 || j < i || !strings.Contains(out, "[Download the diagram](images/notices.drawio.svg)") {
		t.Errorf("the diagram block is missing or in the wrong place:\n%.900s", out)
	}
}
