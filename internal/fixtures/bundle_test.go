package fixtures_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

func sampleBundle() *fixtures.Bundle {
	return &fixtures.Bundle{
		Meta: fixtures.Meta{
			BundleVersion: fixtures.BundleVersion, ClusterName: "c", ClusterVersion: "v1.34.2",
			CapturedAt: time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC), VirtLensVersion: "dev",
			FullRead: true, Missing: []string{"widgets.example.com"},
		},
		Lists: []fixtures.List{
			{Group: "", Version: "v1", Resource: "nodes", Items: []snapshot.Object{
				{"metadata": map[string]any{"name": "n1"}},
			}},
			{Group: "kubevirt.io", Version: "v1", Resource: "virtualmachines", Items: []snapshot.Object{
				{"metadata": map[string]any{"name": "a", "namespace": "ns"}, "spec": map[string]any{"cpu": float64(2)}},
				{"metadata": map[string]any{"name": "b", "namespace": "ns"}},
			}},
		},
		Subresources: map[string]json.RawMessage{"ns/a/guestosinfo": json.RawMessage(`{"name":"x"}`)},
		Prometheus:   map[string]json.RawMessage{"cpu-usage": json.RawMessage(`{"status":"success"}`)},
	}
}

func entries(t *testing.T, data []byte) map[string]string {
	t.Helper()
	zr, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(zr)
	out := map[string]string{}
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return out
		}
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(tr)
		out[h.Name] = string(b)
	}
}

func TestABundleIsATarGzWithMetaListsPrometheusAndSubresources(t *testing.T) {
	var buf bytes.Buffer
	if err := fixtures.Write(&buf, sampleBundle()); err != nil {
		t.Fatal(err)
	}
	got := entries(t, buf.Bytes())
	for _, name := range []string{
		"meta.json", "core_v1_nodes.json", "kubevirt.io_v1_virtualmachines.json",
		"prometheus/cpu-usage.json", "subresources/ns/a/guestosinfo.json",
	} {
		if _, ok := got[name]; !ok {
			t.Errorf("no %s in %v", name, keys(got))
		}
	}
	if !strings.Contains(got["meta.json"], `"sanitisationVersion"`) || !strings.Contains(got["meta.json"], `"virtlensVersion"`) {
		t.Errorf("meta.json lacks the version fields: %s", got["meta.json"])
	}
}

func keys(m map[string]string) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}

func TestWritingTheSameBundleTwiceGivesTheSameBytes(t *testing.T) {
	var a, b bytes.Buffer
	if err := fixtures.Write(&a, sampleBundle()); err != nil {
		t.Fatal(err)
	}
	if err := fixtures.Write(&b, sampleBundle()); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a.Bytes(), b.Bytes()) {
		t.Fatal("two writes of one bundle differ, so a committed bundle would change on every capture")
	}
}

func TestAWrittenBundleReadsBackEqual(t *testing.T) {
	var buf bytes.Buffer
	if err := fixtures.Write(&buf, sampleBundle()); err != nil {
		t.Fatal(err)
	}
	got, err := fixtures.Read(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, sampleBundle()) {
		t.Fatalf("read back %+v", got)
	}
}

func TestTheLoaderGivesASnapshotWithEveryKindScopeAndMissingList(t *testing.T) {
	s := sampleBundle().Snapshot()
	if got := len(s.VMs()); got != 2 {
		t.Fatalf("%d VMs", got)
	}
	if got := s.Of("nodes"); len(got) != 1 || got[0].Str("metadata", "name") != "n1" {
		t.Fatalf("core kind id is the plural alone: %v", s.Objects)
	}
	if !s.Scope.FullRead || !s.IsMissing("widgets.example.com") || !s.TakenAt.Equal(sampleBundle().Meta.CapturedAt) {
		t.Fatalf("%+v", s)
	}
	if n, ok := s.VMs()[0].Int("spec", "cpu"); !ok || n != 2 {
		t.Fatalf("number lost: %d %v", n, ok)
	}
}

func TestAReaderRefusesAnEntryThatIsNotPartOfTheFormat(t *testing.T) {
	for _, name := range []string{"../evil.json", "/abs.json", "prometheus/../../x.json", "notes.txt", "subresources/ns/a.json", "core_v1.json"} {
		var buf bytes.Buffer
		zw := gzip.NewWriter(&buf)
		tw := tar.NewWriter(zw)
		_ = tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: 2})
		_, _ = tw.Write([]byte("{}"))
		_ = tw.Close()
		_ = zw.Close()
		if _, err := fixtures.Read(&buf); err == nil {
			t.Errorf("%q was accepted", name)
		}
	}
}

func TestAnEmptyOrNonBundleFileIsAnErrorNotAnEmptyCluster(t *testing.T) {
	if _, err := fixtures.Read(strings.NewReader("not gzip")); err == nil {
		t.Fatal("garbage was read as a bundle")
	}
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	_ = tar.NewWriter(zw).Close()
	_ = zw.Close()
	if _, err := fixtures.Read(&buf); err == nil {
		t.Fatal("a bundle with no meta.json was accepted")
	}
}
