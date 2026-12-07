package httpapi_test

import (
	"io"
	"regexp"
	"strings"
	"testing"
)

var rvtoolsName = regexp.MustCompile(`^attachment; filename="virtlens-demo-cluster-\d{8}-\d{4}-rvtools\.xlsx"$`)

func TestTheRVToolsLayoutIsAnXLSXAttachmentWithRVToolsSheetNames(t *testing.T) {
	srv := newDemoServer(t)
	res := get(t, srv.URL+"/api/v1/export.xlsx?layout=rvtools", nil)
	body, _ := io.ReadAll(res.Body)
	if res.StatusCode != 200 || res.Header.Get("Content-Type") != xlsxType {
		t.Fatalf("%d %s %.200s", res.StatusCode, res.Header.Get("Content-Type"), body)
	}
	if cd := res.Header.Get("Content-Disposition"); !rvtoolsName.MatchString(cd) {
		t.Errorf("Content-Disposition %q", cd)
	}
	if res.Header.Get("Cache-Control") != "no-store" {
		t.Errorf("Cache-Control %q", res.Header.Get("Cache-Control"))
	}
	f := openWorkbook(t, body)
	got := f.GetSheetList()
	if got[0] != "vInfo" {
		t.Fatalf("sheets %q", got)
	}
	for _, name := range []string{"vCPU", "vMemory", "vDisk", "vNetwork", "vHost", "vDatastore"} {
		if idx, _ := f.GetSheetIndex(name); idx < 0 {
			t.Errorf("no sheet %s in %q", name, got)
		}
	}
}

func TestAnUnknownLayoutIsRefusedAndNamesTheTwoThatExist(t *testing.T) {
	srv := newDemoServer(t)
	res := get(t, srv.URL+"/api/v1/export.xlsx?layout=other", nil)
	body, _ := io.ReadAll(res.Body)
	if res.StatusCode != 400 || !strings.Contains(string(body), "native") || !strings.Contains(string(body), "rvtools") {
		t.Errorf("%d %s", res.StatusCode, body)
	}
}
