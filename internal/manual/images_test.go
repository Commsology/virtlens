package manual_test

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"math/rand"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/neil1taylor/virtlens/internal/manual"
)

// pngOf is a small real PNG. noise makes one that does not compress, to test the size budget.
func pngOf(t *testing.T, size int, noise bool) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	r := rand.New(rand.NewSource(1))
	for x := 0; x < size; x++ {
		for y := 0; y < size; y++ {
			c := color.RGBA{R: 200, G: 200, B: 200, A: 255}
			if noise {
				c = color.RGBA{R: uint8(r.Intn(256)), G: uint8(r.Intn(256)), B: uint8(r.Intn(256)), A: 255}
			}
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func sidecar(t *testing.T, entries map[string]manual.ImageSource) []byte {
	t.Helper()
	b, err := json.Marshal(map[string]any{"images": entries})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func okSource() manual.ImageSource {
	return manual.ImageSource{Source: manual.SourceDemo, Version: "built in", Page: "index", Step: "1", Viewport: "1280x800", Theme: "light"}
}

// withImages is a one-page manual with the given page body, image files and sidecar.
func withImages(t *testing.T, body string, files map[string][]byte, side []byte) fstest.MapFS {
	t.Helper()
	fsys := source("# S\nindex\n", map[string]string{"index.md": "# Title\n\n" + body})
	for name, b := range files {
		fsys["images/"+name] = &fstest.MapFile{Data: b}
	}
	if side != nil {
		fsys["images/sources.json"] = &fstest.MapFile{Data: side}
	}
	return fsys
}

func oneImage(t *testing.T, body string) fstest.MapFS {
	return withImages(t, body, map[string][]byte{"x.png": pngOf(t, 8, false)}, sidecar(t, map[string]manual.ImageSource{"x.png": okSource()}))
}

func TestAnEmbeddedPNGWithAltTextAndASourceLoadsAndIsServedFromTheManual(t *testing.T) {
	m, err := manual.Load(oneImage(t, "![The VMs table with two rows](images/x.png)"), manual.Options{})
	if err != nil {
		t.Fatal(err)
	}
	body := string(m.Pages()[0].Body)
	if !strings.Contains(body, `<img src="/docs/images/x.png" alt="The VMs table with two rows"`) {
		t.Fatalf("the image was not rewritten to the manual's address: %s", body)
	}
	if !strings.Contains(m.Pages()[0].Text, "VMs table with two rows") {
		t.Error("the alt text is not searchable")
	}
}

func TestLoadRefusesAnImageThatBreaksARule(t *testing.T) {
	good := pngOf(t, 8, false)
	side := sidecar(t, map[string]manual.ImageSource{"x.png": okSource()})
	badSource := func(f func(*manual.ImageSource)) []byte {
		s := okSource()
		f(&s)
		return sidecar(t, map[string]manual.ImageSource{"x.png": s})
	}
	one := map[string][]byte{"x.png": good}
	cases := []struct {
		name string
		src  fstest.MapFS
		want string
	}{
		{"alt text is empty", oneImage(t, "![](images/x.png)"), "alt"},
		{"alt text is only spaces", oneImage(t, "![   ](images/x.png)"), "alt"},
		{"the file is missing", oneImage(t, "![Shot](images/missing.png)"), "missing.png"},
		{"the image is an address", oneImage(t, "![Shot](https://example.com/x.png)"), "image"},
		{"the image is a protocol-relative address", oneImage(t, "![Shot](//example.com/x.png)"), "image"},
		{"the image climbs out of the folder", oneImage(t, "![Shot](images/../x.png)"), "image"},
		{"the image is an absolute path", oneImage(t, "![Shot](/docs/images/x.png)"), "image"},
		{"the image is in another folder", oneImage(t, "![Shot](pictures/x.png)"), "image"},
		{"the image is in a folder of the folder", oneImage(t, "![Shot](images/sub/x.png)"), "image"},
		{"the image is a data address", oneImage(t, "![Shot](data:image/png;base64,iVBORw0KGgo=)"), "image"},
		{"the image is not a PNG name", oneImage(t, "![Shot](images/x.gif)"), "image"},
		{"the image is the sidecar", oneImage(t, "![Shot](images/sources.json)"), "image"},
		{"the image name has capitals", oneImage(t, "![Shot](images/X.PNG)"), "image"},
		{"raw HTML names an embedded image", oneImage(t, `<img src="/docs/images/x.png" alt="x">`), "raw HTML"},
		{"an image file is shown by no page", oneImage(t, "No picture here."), "x.png is used by no page"},
		{"a file named .png is text", withImages(t, "![Shot](images/x.png)", map[string][]byte{"x.png": []byte("not a png at all")}, side), "not a PNG"},
		{"a file with the PNG signature and nothing else", withImages(t, "![Shot](images/x.png)", map[string][]byte{"x.png": good[:8]}, side), "not a PNG"},
		{"the folder holds another kind of file", withImages(t, "![Shot](images/x.png)", map[string][]byte{"x.png": good, "notes.txt": []byte("hi")}, side), "notes.txt"},
		{"the folder holds a folder", func() fstest.MapFS {
			f := withImages(t, "![Shot](images/x.png)", one, side)
			f["images/old.png/a.png"] = &fstest.MapFile{Data: good}
			return f
		}(), "old.png"},
		{"there is no sidecar", withImages(t, "![Shot](images/x.png)", one, nil), "sources.json"},
		{"the sidecar is not JSON", withImages(t, "![Shot](images/x.png)", one, []byte("{")), "sources.json"},
		{"the sidecar has an unknown field", withImages(t, "![Shot](images/x.png)", one, []byte(`{"images":{"x.png":{"source":"demo","version":"v","page":"p","step":"s","viewport":"v","theme":"t","who":"me"}}}`)), "sources.json"},
		{"the sidecar has no entry for the file", withImages(t, "![Shot](images/x.png)", one, sidecar(t, map[string]manual.ImageSource{})), "no entry"},
		{"the sidecar describes a file that is not there", withImages(t, "![Shot](images/x.png)", one, sidecar(t, map[string]manual.ImageSource{"x.png": okSource(), "gone.png": okSource()})), "gone.png"},
		{"the source is a real cluster", withImages(t, "![Shot](images/x.png)", one, badSource(func(s *manual.ImageSource) { s.Source = "cluster" })), "source"},
		{"the source is empty", withImages(t, "![Shot](images/x.png)", one, badSource(func(s *manual.ImageSource) { s.Source = "" })), "source"},
		{"the version is empty", withImages(t, "![Shot](images/x.png)", one, badSource(func(s *manual.ImageSource) { s.Version = " " })), "version"},
		{"the step is empty", withImages(t, "![Shot](images/x.png)", one, badSource(func(s *manual.ImageSource) { s.Step = "" })), "step"},
		{"the theme is empty", withImages(t, "![Shot](images/x.png)", one, badSource(func(s *manual.ImageSource) { s.Theme = "" })), "theme"},
		{"the sidecar names another page", withImages(t, "![Shot](images/x.png)", one, badSource(func(s *manual.ImageSource) { s.Page = "getting-started" })), "belongs to the page"},
		{"the sidecar holds a real-looking address", withImages(t, "![Shot](images/x.png)", one, badSource(func(s *manual.ImageSource) { s.Step = "opened 10.20.30.40" })), "sources.json"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := manual.Load(c.src, manual.Options{})
			if err == nil {
				t.Fatal("Load accepted it")
			}
			if !strings.Contains(err.Error(), c.want) {
				t.Fatalf("error %q does not mention %q", err, c.want)
			}
		})
	}
}

func TestTheTextAPictureShowsIsRecordedAndIsCheckedForRealLookingStrings(t *testing.T) {
	with := func(shows ...string) fstest.MapFS {
		s := okSource()
		s.Shows = shows
		return withImages(t, "![Shot](images/x.png)", map[string][]byte{"x.png": pngOf(t, 8, false)}, sidecar(t, map[string]manual.ImageSource{"x.png": s}))
	}
	if _, err := manual.Load(with("Total VMs 44", "Findings 112"), manual.Options{}); err != nil {
		t.Fatal(err)
	}
	if _, err := manual.Load(with("Node 10.20.30.40"), manual.Options{}); err == nil {
		t.Error("an address in the shown text was accepted")
	}
}

func TestLoadHoldsTheImagesToTheSizeBudget(t *testing.T) {
	big := pngOf(t, 120, true)
	small := pngOf(t, 8, false)
	two := func(a, b []byte) fstest.MapFS {
		return withImages(t, "![A](images/a.png)\n\n![B](images/b.png)",
			map[string][]byte{"a.png": a, "b.png": b},
			sidecar(t, map[string]manual.ImageSource{"a.png": okSource(), "b.png": okSource()}))
	}
	if _, err := manual.Load(two(small, small), manual.Options{MaxImageBytes: len(big) - 1, MaxImagesBytes: 10 * len(big)}); err != nil {
		t.Fatalf("two small images within budget were refused: %v", err)
	}
	_, err := manual.Load(two(big, small), manual.Options{MaxImageBytes: len(big) - 1, MaxImagesBytes: 10 * len(big)})
	if err == nil || !strings.Contains(err.Error(), "a.png") || !strings.Contains(err.Error(), "at most") {
		t.Errorf("one image over its budget: %v", err)
	}
	_, err = manual.Load(two(big, big), manual.Options{MaxImageBytes: len(big), MaxImagesBytes: 2*len(big) - 1})
	if err == nil || !strings.Contains(err.Error(), "together") {
		t.Errorf("images over the total budget: %v", err)
	}
	if _, err := manual.Load(two(big, big), manual.Options{MaxImageBytes: len(big), MaxImagesBytes: 2 * len(big)}); err != nil {
		t.Errorf("images exactly at the budget were refused: %v", err)
	}
	if manual.DefaultMaxImageBytes != 300<<10 || manual.DefaultMaxImagesBytes != 6<<20 {
		t.Error("the budget in the decision ledger is 300 KiB for one image and 6 MiB for all")
	}
}

func TestTheServedImageHasItsTypeAndIsServedByNoOtherName(t *testing.T) {
	file := pngOf(t, 8, false)
	m, err := manual.Load(withImages(t, "![Shot](images/x.png)", map[string][]byte{"x.png": file},
		sidecar(t, map[string]manual.ImageSource{"x.png": okSource()})), manual.Options{})
	if err != nil {
		t.Fatal(err)
	}
	h := m.Handler()
	rec, body := get(t, h, "GET", "/docs/images/x.png")
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "image/png" || rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("%d %v", rec.Code, rec.Header())
	}
	if body != string(file) {
		t.Error("the served bytes are not the embedded file")
	}
	for _, other := range []string{"/docs/images/", "/docs/images/sources.json", "/docs/images/y.png", "/docs/images/../index.md", "/docs/images/x.png/",
		"/docs/images/%2e%2e/contents.txt", "/docs/images/X.png", "/docs/images/x.png%00.png"} {
		if rec, _ := get(t, h, "GET", other); rec.Code != 404 {
			t.Errorf("%s: %d, want 404", other, rec.Code)
		}
	}
}
