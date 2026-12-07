package main

import (
	"bytes"
	"flag"
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/reports"
)

func parseReportFlags(t *testing.T, args ...string) (serveOptions, error) {
	t.Helper()
	var o serveOptions
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(&bytes.Buffer{})
	reportFlags(fs, &o)
	if err := fs.Parse(args); err != nil {
		return o, err
	}
	return o, o.report.Validate()
}

func TestTheReportFlagsDefaultToVirtLensOwnThresholds(t *testing.T) {
	o, err := parseReportFlags(t)
	if err != nil {
		t.Fatal(err)
	}
	want := reports.DefaultSettings()
	if o.report.CPUPercent != want.CPUPercent || o.report.MemoryPercent != want.MemoryPercent || o.report.StoppedDays != want.StoppedDays ||
		o.report.WindowDays != want.WindowDays || o.report.MinDataDays != want.MinDataDays {
		t.Errorf("%+v, want %+v", o.report, want)
	}
	if o.report.Rates.VCPUMonth != nil || o.report.Rates.MemoryGiBMonth != nil || o.report.Rates.StorageGiBMonth != nil {
		t.Errorf("a rate has a default: %+v", o.report.Rates)
	}
	if want := (20); o.report.CPUPercent != want {
		t.Errorf("cpu line %d", o.report.CPUPercent)
	}
}

func TestTheReportFlagsSetTheThresholdsAndTheRates(t *testing.T) {
	o, err := parseReportFlags(t, "--rightsize-cpu-percent", "30", "--rightsize-memory-percent", "50", "--rightsize-stopped-days", "10",
		"--rightsize-window-days", "14", "--rightsize-min-days", "5", "--showback-currency", "EUR", "--showback-vcpu-rate", "12.5",
		"--showback-memory-rate", "2", "--showback-storage-rate", "0.1")
	if err != nil {
		t.Fatal(err)
	}
	r := o.report
	if r.CPUPercent != 30 || r.MemoryPercent != 50 || r.StoppedDays != 10 || r.WindowDays != 14 || r.MinDataDays != 5 {
		t.Errorf("%+v", r)
	}
	if r.Rates.Currency != "EUR" || r.Rates.VCPUMonth == nil || *r.Rates.VCPUMonth != 12.5 || *r.Rates.MemoryGiBMonth != 2 || *r.Rates.StorageGiBMonth != 0.1 {
		t.Errorf("%+v", r.Rates)
	}
}

func TestReportFlagsThatCannotWorkAreRefusedByName(t *testing.T) {
	for args, name := range map[string]string{
		"--rightsize-cpu-percent=0":  "--rightsize-cpu-percent",
		"--rightsize-window-days=91": "--rightsize-window-days",
		"--rightsize-min-days=9":     "--rightsize-min-days",
		"--rightsize-stopped-days=0": "--rightsize-stopped-days",
		"--showback-vcpu-rate=-1":    "rate",
		"--showback-currency=A\"B":   "currency",
	} {
		_, err := parseReportFlags(t, args)
		if err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("%s: %v, want an error naming %s", args, err, name)
		}
	}
	if _, err := parseReportFlags(t, "--showback-vcpu-rate=abc"); err == nil {
		t.Error("a rate that is not a number was accepted")
	}
}

func TestServeRefusesBadReportFlagsBeforeItStarts(t *testing.T) {
	err := serve([]string{"--demo", "--rightsize-cpu-percent", "0"}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "--rightsize-cpu-percent") {
		t.Fatalf("%v", err)
	}
}

func TestTheUsageReadFlagsHaveDefaults(t *testing.T) {
	var o serveOptions
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	prometheusFlags(fs, &o)
	if err := fs.Parse(nil); err != nil {
		t.Fatal(err)
	}
	if o.usageTTL != 30*time.Minute || o.usageTimeout != 2*time.Minute {
		t.Errorf("ttl %v timeout %v", o.usageTTL, o.usageTimeout)
	}
}
