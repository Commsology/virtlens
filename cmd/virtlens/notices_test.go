package main

import (
	"bytes"
	"strings"
	"testing"
)

// virtlens notices prints the third-party notices the binary carries, so a person who has only the file can read
// them, and the same page is served at /docs/notices.
func TestNoticesPrintsTheModulesAndTheirLicenceTexts(t *testing.T) {
	var out bytes.Buffer
	if err := run([]string{"notices"}, &out, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"github.com/yuin/goldmark", "v1.7.17", "k8s.io/client-go", "Permission is hereby granted", "Apache License"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("the output lacks %q", want)
		}
	}
}

func TestNoticesSaysSoWhenTheWebInterfaceNoticesAreNotInThisBuild(t *testing.T) {
	var out bytes.Buffer
	if err := run([]string{"notices"}, &out, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	// The unit tests run without a built web interface (web/dist holds a placeholder), so the browser list is absent.
	if !strings.Contains(out.String(), "not in this build") && !strings.Contains(out.String(), "elkjs") {
		t.Error("the output neither holds the browser packages nor says they are missing")
	}
}

func TestNoticesTakesNoArguments(t *testing.T) {
	if err := run([]string{"notices", "--all"}, &bytes.Buffer{}, &bytes.Buffer{}); err == nil {
		t.Error("an argument was accepted")
	}
}

func TestTheNoticesPageIsServedAtDocsNotices(t *testing.T) {
	h, _, err := manualHandlers()
	if err != nil {
		t.Fatal(err)
	}
	rec := newRecorder()
	h.ServeHTTP(rec, mustGet(t, "/docs/notices"))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "github.com/yuin/goldmark") {
		t.Fatalf("%d %.200s", rec.Code, rec.Body.String())
	}
}
