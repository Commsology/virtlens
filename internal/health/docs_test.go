package health

import (
	"net/url"
	"os"
	"strings"
	"testing"
)

var allowedHosts = map[string]bool{"kubevirt.io": true, "docs.ceph.com": true, "kubernetes.io": true, "docs.redhat.com": true}

func lines(t *testing.T, name string) map[string]bool {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]bool{}
	for _, l := range strings.Fields(string(b)) {
		out[l] = true
	}
	if len(out) == 0 {
		t.Fatalf("%s is empty", name)
	}
	return out
}

func TestEveryCheckVM001ToVM019IsRegisteredWithItsFields(t *testing.T) {
	have := map[string]Check{}
	for _, c := range Checks() {
		have[c.ID] = c
	}
	for i := 1; i <= 19; i++ {
		id := "VM0" + string(rune('0'+i/10)) + string(rune('0'+i%10))
		c, ok := have[id]
		switch {
		case !ok:
			t.Errorf("%s is not registered", id)
		case c.Title == "" || c.Kind != KindVM || c.Run == nil || len(c.Needs) == 0:
			t.Errorf("%s is missing a title, kind, needs or function: %+v", id, c)
		case docURL(id) == "":
			t.Errorf("%s has no documentation link", id)
		}
	}
}

func TestEveryLinkIsOnAllowedHostAndNamesAFileThatWasChecked(t *testing.T) {
	runbooks := lines(t, "kubevirt-monitoring-runbooks.txt")
	pages := lines(t, "kubevirt-user-guide-pages.txt")
	cephPages := lines(t, "ceph-docs-pages.txt")
	kubernetesPages := lines(t, "kubernetes-docs-pages.txt")
	redhatPages := lines(t, "redhat-docs-pages.txt")
	for id, d := range docs {
		u, err := url.Parse(d.url)
		if err != nil || u.Scheme != "https" || !allowedHosts[u.Host] {
			t.Errorf("%s: %q is not an https link on an allowed host", id, d.url)
		}
		repo, file, _ := strings.Cut(d.file, ":")
		switch repo {
		case "monitoring":
			if !runbooks[file] {
				t.Errorf("%s: the runbook %s is not in kubevirt/monitoring docs/runbooks (testdata/kubevirt-monitoring-runbooks.txt)", id, file)
			}
			if !strings.HasSuffix(d.url, "/runbooks/"+strings.TrimSuffix(file, ".md")+".html") {
				t.Errorf("%s: %q is not the page of runbook %s", id, d.url, file)
			}
		case "user-guide":
			if !pages[file] {
				t.Errorf("%s: the page %s is not in kubevirt/user-guide docs (testdata/kubevirt-user-guide-pages.txt)", id, file)
			}
			if d.url != "https://kubevirt.io/user-guide/"+strings.TrimSuffix(file, ".md")+"/" {
				t.Errorf("%s: %q is not the page of %s", id, d.url, file)
			}
		case "ceph":
			if !cephPages[file] {
				t.Errorf("%s: the page %s is not in ceph/ceph doc (testdata/ceph-docs-pages.txt)", id, file)
			}
			if d.url != "https://docs.ceph.com/en/latest/"+strings.TrimSuffix(file, ".rst")+"/" {
				t.Errorf("%s: %q is not the page of %s", id, d.url, file)
			}
		case "kubernetes":
			if !kubernetesPages[file] {
				t.Errorf("%s: the page %s is not in kubernetes/website content/en/docs (testdata/kubernetes-docs-pages.txt)", id, file)
			}
			if d.url != "https://kubernetes.io/docs/"+strings.TrimSuffix(file, ".md")+"/" {
				t.Errorf("%s: %q is not the page of %s", id, d.url, file)
			}
		case "redhat":
			if !redhatPages[file] {
				t.Errorf("%s: the page %s is not in testdata/redhat-docs-pages.txt (the pages that were fetched and held the section)", id, file)
			}
			if d.url != "https://docs.redhat.com/en/documentation/"+file {
				t.Errorf("%s: %q is not the page of %s", id, d.url, file)
			}
		default:
			t.Errorf("%s: unknown source %q", id, d.file)
		}
	}
}

func TestEveryFindingLinksAPageOfTheRegistry(t *testing.T) {
	known := map[string]bool{}
	for _, d := range docs {
		known[d.url] = true
	}
	for _, c := range append(append([]tcase(nil), cases...), moreCases...) {
		w := healthy()
		c.edit(w)
		for _, f := range Run(w.snap()).Findings {
			if !known[f.DocURL] {
				t.Errorf("%s links %q, which is not in the registry", f.CheckID, f.DocURL)
			}
		}
	}
}
