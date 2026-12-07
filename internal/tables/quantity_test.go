package tables

import "testing"

func TestParseBytes(t *testing.T) {
	for _, c := range []struct {
		in   string
		want int64
		ok   bool
	}{
		{"4Gi", 4 << 30, true},
		{"512Mi", 512 << 20, true},
		{"1Ti", 1 << 40, true},
		{"2Ki", 2048, true},
		{"1G", 1_000_000_000, true},
		{"1500M", 1_500_000_000, true},
		{"1024", 1024, true},
		{"1.5Gi", 3 << 29, true},
		// Every valid Kubernetes form: decimal and binary suffixes, exponents, milli.
		{"528070964Ki", 528070964 * 1024, true},
		{"522579472056320m", 522579472056, true}, // milli-bytes round down to whole bytes
		{"1999m", 1, true},
		{"999m", 0, true},
		{"1e3", 1000, true},
		{"12E6", 12_000_000, true},
		{"129e6", 129_000_000, true},
		{"1.5k", 1500, true},
		{"1Pi", 1 << 50, true},
		{"", 0, false},
		{"lots", 0, false},
		{"4Xi", 0, false},
		{"-1Gi", 0, false},
	} {
		got, ok := parseBytes(c.in)
		if ok != c.ok || got != c.want {
			t.Errorf("parseBytes(%q) = %d, %v; want %d, %v", c.in, got, ok, c.want, c.ok)
		}
	}
}

func TestParseCPUCoresRoundsUp(t *testing.T) {
	for _, c := range []struct {
		in   string
		want int64
		ok   bool
	}{
		{"2", 2, true}, {"500m", 1, true}, {"1500m", 2, true}, {"0.5", 1, true}, {"1", 1, true},
		{"", 0, false}, {"0", 0, false}, {"x", 0, false},
	} {
		got, ok := parseCPUCores(c.in)
		if ok != c.ok || got != c.want {
			t.Errorf("parseCPUCores(%q) = %d, %v; want %d, %v", c.in, got, ok, c.want, c.ok)
		}
	}
}
