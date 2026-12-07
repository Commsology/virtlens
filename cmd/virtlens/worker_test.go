package main

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/xlsxguard/xlsxtest"
	"github.com/neil1taylor/virtlens/internal/xlsxworker"
)

func TestTheHiddenSubcommandReadsAWorkbookFromStandardInputAndAnswersInJSON(t *testing.T) {
	rv, _, _ := xlsxtest.RVToolsShape(5).Build()
	old := stdin
	stdin = bytes.NewReader(rv)
	t.Cleanup(func() { stdin = old })
	var out bytes.Buffer
	if err := run([]string{xlsxworker.Subcommand, xlsxworker.RVTools}, &out, io.Discard); err != nil {
		t.Fatal(err)
	}
	var got struct {
		Problem string
		File    struct{ VMs []struct{ Name string } }
	}
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("%v: %.200s", err, out.String())
	}
	if got.Problem != "" || len(got.File.VMs) != 5 {
		t.Errorf("problem %q, %d VMs", got.Problem, len(got.File.VMs))
	}
}

func TestTheHiddenSubcommandFailsOnAKindItDoesNotKnowAndIsNotInTheUsage(t *testing.T) {
	if err := run([]string{xlsxworker.Subcommand, "other"}, io.Discard, io.Discard); err == nil {
		t.Error("an unknown kind was accepted")
	}
	err := run(nil, io.Discard, io.Discard)
	if err == nil || strings.Contains(err.Error(), "parse") {
		t.Errorf("the usage names the hidden subcommand: %v", err)
	}
}

func TestTheServerReadsUploadedWorkbooksInAChildWhereTheSystemCanLimitOne(t *testing.T) {
	r := workbookReader()
	if xlsxworker.Limited {
		p, ok := r.(*xlsxworker.Process)
		if !ok || p.MemoryLimit != xlsxworker.DefaultMemoryLimit || p.Timeout != xlsxworker.DefaultTimeout {
			t.Errorf("the server's reader is %#v", r)
		}
		return
	}
	if r != nil {
		t.Errorf("on a system that cannot limit a child the server reads in its own process, not %#v", r)
	}
}

func TestWhereTheChildCannotBeLimitedTheServerSaysSoAtStartUp(t *testing.T) {
	var logged bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })
	workbookReader()
	said := strings.Contains(logged.String(), "not applied on this platform")
	if said == xlsxworker.Limited {
		t.Errorf("limited %v but the start-up line was logged: %v (%q)", xlsxworker.Limited, said, logged.String())
	}
}
