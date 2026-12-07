package export_test

import (
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/export"
)

func TestParseFileNameReadsBothLayoutsBack(t *testing.T) {
	when := time.Date(2026, 11, 20, 14, 5, 59, 0, time.UTC)
	for _, cluster := range []string{"example-cluster", "lab", "a.b_c", "x-rvtools", "c-20260101-1200", "unknown-cluster"} {
		n, ok := export.ParseFileName(export.FileName(cluster, when))
		if !ok || n.Cluster != cluster || n.Layout != "native" || !n.At.Equal(when.Truncate(time.Minute)) {
			t.Errorf("native %q: %+v %v", cluster, n, ok)
		}
		n, ok = export.ParseFileName(export.RVToolsFileName(cluster, when))
		if !ok || n.Cluster != cluster || n.Layout != "rvtools" || !n.At.Equal(when.Truncate(time.Minute)) {
			t.Errorf("rvtools %q: %+v %v", cluster, n, ok)
		}
	}
}

func TestParseFileNameRefusesEveryNameVirtLensDidNotWrite(t *testing.T) {
	for _, name := range []string{
		"", "report.xlsx", "virtlens-lab.xlsx", "virtlens--20261120-1405.xlsx", "virtlens-lab-20261301-1405.xlsx",
		"virtlens-lab-20261120-1405.xlsx.bak", "virtlens-lab-20261120-1405.csv", "Virtlens-lab-20261120-1405.xlsx",
		"virtlens-Lab-20261120-1405.xlsx", "virtlens-lab-20261120-1405-other.xlsx", "x/virtlens-lab-20261120-1405.xlsx",
		".virtlens-export-123.tmp", "virtlens-lab-2026112-1405.xlsx",
	} {
		if n, ok := export.ParseFileName(name); ok {
			t.Errorf("%q was taken for a VirtLens export: %+v", name, n)
		}
	}
}
