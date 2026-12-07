package manual_test

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/neil1taylor/virtlens/internal/manual"
)

// source builds a manual from a manifest and pages. Every page ends with a newline, as an editor leaves it.
func source(manifest string, pages map[string]string) fstest.MapFS {
	fsys := fstest.MapFS{"contents.txt": {Data: []byte(manifest)}}
	for name, body := range pages {
		fsys[name] = &fstest.MapFile{Data: []byte(body + "\n")}
	}
	return fsys
}

const goodIndex = "# What VirtLens is\n\nIt reads a cluster.\n\n## Where to start\n\nSee [sign in](getting-started.md#sign-in).\n"
const goodStart = "# Sign in\n\nText.\n\n## Sign in\n\nBack to the [start](index.md).\n"

func goodSource() fstest.MapFS {
	return source("# Start here\nindex\ngetting-started\n", map[string]string{"index.md": goodIndex, "getting-started.md": goodStart})
}

func TestAManualWhoseLinksAndPagesAreSoundLoadsWithItsTitlesInOrder(t *testing.T) {
	m, err := manual.Load(goodSource(), manual.Options{Version: "v1"})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, p := range m.Pages() {
		got = append(got, p.Slug+"="+p.Title+"/"+p.Section)
	}
	want := "index=What VirtLens is/Start here getting-started=Sign in/Start here"
	if strings.Join(got, " ") != want {
		t.Fatalf("pages %v, want %s", got, want)
	}
}

func TestLoadRefusesAManualThatBreaksARule(t *testing.T) {
	page := func(body string) fstest.MapFS {
		return source("# S\nindex\n", map[string]string{"index.md": "# Title\n\n" + body})
	}
	cases := []struct {
		name string
		src  fstest.MapFS
		want string // a piece of the error: it must name the page and the problem
	}{
		{"a page in the manifest has no source file", source("# S\nindex\nghost\n", map[string]string{"index.md": "# I\n"}), "ghost.md"},
		{"a source file is not in the manifest", source("# S\nindex\n", map[string]string{"index.md": "# I\n", "extra.md": "# E\n"}), "extra.md is not listed"},
		{"the manifest has no index page", source("# S\nother\n", map[string]string{"other.md": "# O\n"}), "index"},
		{"a slug climbs out of the folder", source("# S\nindex\n../secret\n", map[string]string{"index.md": "# I\n"}), "../secret"},
		{"a slug is listed twice", source("# S\nindex\nindex\n", map[string]string{"index.md": "# I\n"}), "twice"},
		{"a page is listed before any section", source("index\n", map[string]string{"index.md": "# I\n"}), "section"},
		{"a page has no title", source("# S\nindex\n", map[string]string{"index.md": "Just text.\n"}), "no title"},
		{"a page has two titles", source("# S\nindex\n", map[string]string{"index.md": "# A\n\n# B\n"}), "more than one title"},
		{"a link names a page that is not in the manual", page("[x](nope.md)"), "nope.md"},
		{"a link names a heading that is not on the page", page("[x](index.md#nowhere)"), "#nowhere"},
		{"a link names a heading that is not on this page", page("[x](#nowhere)"), "#nowhere"},
		{"a link is an absolute path", page("[x](/docs/other)"), "/docs/other"},
		{"a link climbs out of the folder", page("[x](../x.md)"), "../x.md"},
		{"a link runs a script", page("[x](javascript:alert(1))"), "javascript:"},
		{"a link opens a mail program", page("[x](mailto:someone@example.com)"), "mailto:"},
		{"an image comes from the network", page("![x](https://example.com/a.png)"), "image"},
		{"an image is a local file the manual does not serve yet", page("![x](a.png)"), "image"},
		{"a page holds raw HTML", page("<script>alert(1)</script>"), "raw HTML"},
		{"a page holds an inline raw HTML tag", page("text <img src=x> text"), "raw HTML"},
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

func TestLoadRefusesAPageThatHoldsAStringFromARealEnvironment(t *testing.T) {
	leaks := map[string]string{
		"an IPv4 address":                              "The node is 10.240.64.7 on the network.",
		"a private IPv4 address":                       "Open 192.168.1.20 in a browser.",
		"an IPv6 address":                              "The node is fd00:10:128:0:1:2:3:4.",
		"an OpenShift token":                           "Use sha256~abcdEFGH1234567890abcdEFGH1234567890abcdEFG as the token.",
		"a JWT":                                        "Send eyJhbGciOiJSUzI1NiIsImtpZCI6IjEifQ.payload.sig.",
		"a bearer token":                               "Authorization: Bearer abc123def456ghi789jkl",
		"a long opaque string":                         "The key is 3f9a8c7d6e5b4a39281706f5e4d3c2b1a0f9e8d7.",
		"a customer's IBM Cloud ingress host":          "Open acme.eu-de.containers.appdomain.cloud in a browser.",
		"a host under a registry domain":               "Pull from other.redhat.io.",
		"a host under a Ceph domain":                   "Open dashboard.ceph.com.",
		"a customer name under a project's API group":  "Open acme.velero.io in a browser.",
		"a customer name under the IBM ingress domain": "Open x.eu-de.containers.appdomain.cloud in a browser.",
		"a UUID":                   "The VM is 6f1c2d3e-4a5b-4c6d-8e7f-9a0b1c2d3e4f here.",
		"a long mixed token":       "The secret is Zx9-Qw8-Er7-Ty6-Ui5-Op4-As3-Df2-Gh1.",
		"an e-mail address":        "Ask jane.doe@acmecorp.com for access.",
		"a real-looking host name": "Open https://console.payroll.acmecorp.com in a browser.",
		"a cluster API host":       "The API is api.eu-de.containers.cloud.ibm.com.",
		"a listed cluster name":    "On example-cluster the panel reads zero.",
		"a listed customer name":   "The customer is Zebra Holdings.",
		"a leak in a heading":      "## Notes on 10.1.2.3\n\ntext",
		"a leak in a code block":   "```\noc login --server=10.9.9.9\n```",
		"a leak in a link target":  "[x](https://app.acmecorp.com/page)",
	}
	for name, body := range leaks {
		t.Run(name, func(t *testing.T) {
			src := source("# S\nindex\n", map[string]string{"index.md": "# Title\n\n" + body})
			_, err := manual.Load(src, manual.Options{Forbidden: []string{"Zebra Holdings", "example-cluster"}})
			if err == nil {
				t.Fatalf("Load accepted %q", body)
			}
			if !strings.Contains(err.Error(), "index.md") {
				t.Fatalf("the error does not name the page: %v", err)
			}
		})
	}
}

func TestLoadRefusesTheLabClusterNameWithNoForbiddenListGiven(t *testing.T) {
	lab := "rovs" + "lab"
	for name, body := range map[string]string{
		"the bare word":        "On " + lab + " the panel reads zero.",
		"the cluster name":     "On " + lab + "-prod-eude the panel reads zero.",
		"in capitals":          "On " + strings.ToUpper(lab) + " the panel reads zero.",
		"inside a longer word": "On " + lab + "x the panel reads zero.",
	} {
		t.Run(name, func(t *testing.T) {
			src := source("# S\nindex\n", map[string]string{"index.md": "# Title\n\n" + body})
			if _, err := manual.Load(src, manual.Options{}); err == nil {
				t.Fatalf("Load accepted %q with no forbidden list", body)
			}
		})
	}
}

func TestLoadAcceptsTheExamplesADocumentationPageIsAllowedToUse(t *testing.T) {
	body := "Use 192.0.2.10, 198.51.100.7 or 203.0.113.9, or 2001:db8::1, or listen on 127.0.0.1. " +
		"Write alice@example.com or https://console.example.com or api.kubevirt.io. Labels such as kubemacpool.io/ and the group k8s.cni.cncf.io are product names. " +
		"Run `oc get vm -n my-namespace` on version 4.22.1 of the cluster. The image is vm-network-latency-checkup-rhel9 from registry.redhat.io. A driver is rbd.csi.ceph.com and the label is app.kubernetes.io. The example endpoint is s3.eu-de.cloud-object-storage.appdomain.cloud.\n\n" +
		"```\nghcr.io/neil1taylor/virtlens:v1\n```\n\nSee [the docs](https://github.com/neil1taylor/virtlens)."
	src := source("# S\nindex\n", map[string]string{"index.md": "# Title\n\n" + body})
	if _, err := manual.Load(src, manual.Options{}); err != nil {
		t.Fatal(err)
	}
}

// The administrator's pages name API groups and kinds of the products VirtLens reads. Each is allowed by its exact
// name, never by its domain: a name in the left-hand label (acme.velero.io) is where a customer's name could sit.
func TestLoadAcceptsTheExactAPINamesThePagesUseAndRefusesAnythingElseAroundThem(t *testing.T) {
	for _, name := range []string{"apps.kio.kasten.io", "config.kio.kasten.io", "backups.velero.io", "velero.io", "cert-manager.io",
		"certificates.cert-manager.io", "forklift.konveyor.io", "k8s.cni.cncf.io", "k8s.ovn.org", "nmstate.io", "operators.coreos.com",
		"fence-agents-remediation.medik8s.io", "nodemaintenance.medik8s.io", "remediation.medik8s.io", "self-node-remediation.medik8s.io"} {
		src := source("# S\nindex\n", map[string]string{"index.md": "# Title\n\nThe kind is `" + name + "`."})
		if _, err := manual.Load(src, manual.Options{}); err != nil {
			t.Errorf("Load refused %s: %v", name, err)
		}
	}
	for _, other := range []string{"acme.velero.io", "velero.io.acmecorp.com", "acmecorp-velero.io", "acme.kio.kasten.io", "acme.coreos.com",
		"portal.cncf.io", "acme.ovn.org", "acme.cert-manager.io", "acme.nmstate.io", "acme.konveyor.io", "kasten.io", "coreos.com", "acme.medik8s.io"} {
		src := source("# S\nindex\n", map[string]string{"index.md": "# Title\n\nOpen " + other + " now."})
		if _, err := manual.Load(src, manual.Options{}); err == nil {
			t.Errorf("Load accepted the host %s", other)
		}
	}
}

func TestLoadRefusesEveryFormOfALinkThatRunsCodeOrCarriesData(t *testing.T) {
	for _, link := range []string{
		"<javascript:alert(1)>", "<JavaScript:alert(1)>", "<data:text/html;base64,PHNjcmlwdD4=>", "<vbscript:msgbox(1)>", "<ftp://example.com/a>",
		"[x](JaVaScRiPt:alert(1))", "[x](data:text/html,hi)", "[x](vbscript:msgbox(1))", "[x](&#106;avascript:alert(1))", "[x](&#x6A;avascript:alert(1))",
		"[x](java&#9;script:alert(1))", "[x](  javascript:alert(1))",
	} {
		t.Run(link, func(t *testing.T) {
			src := source("# S\nindex\n", map[string]string{"index.md": "# Title\n\n" + link})
			m, err := manual.Load(src, manual.Options{})
			if err == nil {
				for _, p := range m.Pages() {
					if strings.Contains(strings.ToLower(string(p.Body)), "script:") && strings.Contains(string(p.Body), "href=") {
						t.Fatalf("Load accepted %s and rendered %s", link, p.Body)
					}
				}
			}
		})
	}
}

// The notices page is made from the licence texts of the program's modules, which hold the authors' e-mail
// addresses and web sites. Those are public and not from an environment, so that one page skips the pattern
// scan; it still may not hold a forbidden name, and no other page gets the same treatment.
func TestOnlyTheGeneratedNoticesPageMayHoldTheAddressesOfLicenceTexts(t *testing.T) {
	text := "# Notices\n\nCopyright jane@acmecorp.com, see https://www.acmecorp.com/licence and 10.1.2.3."
	src := source("# S\nindex\nnotices\n", map[string]string{"index.md": "# What VirtLens is\n\nIt reads a cluster.\n", "notices.md": text})
	if _, err := manual.Load(src, manual.Options{}); err != nil {
		t.Fatalf("the notices page was refused: %v", err)
	}
	if _, err := manual.Load(src, manual.Options{Forbidden: []string{"acmecorp"}}); err == nil {
		t.Error("the notices page may hold a forbidden name")
	}
	if _, err := manual.Load(src, manual.Options{Forbidden: []string{"zebra"}}); err != nil {
		t.Errorf("a name that is not on the list refused the notices page: %v", err)
	}
	other := source("# S\nindex\n", map[string]string{"index.md": text})
	if _, err := manual.Load(other, manual.Options{}); err == nil {
		t.Error("an ordinary page with the same text was accepted")
	}
	lab := source("# S\nindex\nnotices\n", map[string]string{"index.md": "# What VirtLens is\n\nIt reads a cluster.\n", "notices.md": "# Notices\n\nexample-cluster"})
	if _, err := manual.Load(lab, manual.Options{Forbidden: []string{"example-cluster"}}); err == nil {
		t.Error("a forbidden cluster name was accepted on the notices page")
	}
}
