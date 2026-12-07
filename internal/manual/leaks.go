package manual

import (
	"crypto/sha256"
	"encoding/hex"
	"net/netip"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// A page of the manual is read by anyone, so it may hold no string from a real environment: an address, a
// token, a host name, an e-mail address or a customer's name. This is the manual's counterpart of the
// fixtures check. It cannot know every real name, so it refuses what looks real and lets the caller add words.

// The names to refuse that no pattern can recognise, such as a cluster or a customer, are passed in Options.Forbidden
// by whoever runs the check. The lab cluster's name is built in as a SHA-256 hash of the lower-case word, so the name is
// not in the code and the check still refuses it when nobody passes a list. A word is found as a whole word or inside a
// longer one.
var labHashes = map[string]int{"68aaf7c26a1440d7a1bb47a53b1d533b280727e46ec9f0bd939bf27e2adaba70": 7}

var (
	ipv4    = regexp.MustCompile(`\b(?:\d{1,3}\.){3}\d{1,3}\b`)
	ipv6    = regexp.MustCompile(`(?i)\b(?:[0-9a-f]{1,4}:){3,}[0-9a-f:]*`)
	opaque  = regexp.MustCompile(`[A-Za-z0-9_=-]{32,}`)
	bearer  = regexp.MustCompile(`(?i)\bbearer\s+[A-Za-z0-9._~+/=-]{8,}`)
	osToken = regexp.MustCompile(`sha256~[A-Za-z0-9_-]{8,}`)
	jwt     = regexp.MustCompile(`eyJ[A-Za-z0-9_-]{8,}\.`)
	email   = regexp.MustCompile(`[A-Za-z0-9._%+-]+@([A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)+)`)
	host    = regexp.MustCompile(`(?i)\b(?:[a-z0-9-]+\.)+(?:com|net|org|io|cloud|ibm|dev|local|internal|corp|lan)\b`)
)

// documentation ranges (RFC 5737 and RFC 3849) are for examples, and so is loopback, which names no machine.
var examplePrefixes = []netip.Prefix{
	netip.MustParsePrefix("192.0.2.0/24"), netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"), netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("127.0.0.0/8"), netip.MustParsePrefix("::1/128"),
}

// allowedHosts are the host names a page may write, with any subdomain: examples and the public homes of the
// products it names.
var allowedHosts = []string{"example.com", "example.org", "example.net", "kubevirt.io", "openshift.io", "k8s.io",
	"redhat.com", "openshift.com", "github.com", "ghcr.io", "cluster.local", "cloud.ibm.com", "draw.io", "drawio.com"}

// exactHosts are single host names a page may write and nothing under them: a domain that other people make hosts
// in (IBM Cloud's customer domain appdomain.cloud) or that a page needs only one name of. The Kubernetes label prefixes (app.kubernetes.io, node.kubernetes.io and the others) are
// listed one by one, rbd.csi.ceph.com and cephfs.csi.ceph.com are CSI driver names, virtlens.io is
// VirtLens's own label prefix, registry.redhat.io is Red Hat's image registry, and the S3 name is the endpoint a
// flag's help gives as an example.
var exactHosts = []string{"kubernetes.io", "app.kubernetes.io", "node.kubernetes.io", "feature.node.kubernetes.io", "topology.kubernetes.io",
	"node-role.kubernetes.io", "storageclass.kubernetes.io", "rbd.csi.ceph.com", "cephfs.csi.ceph.com", "virtlens.io", "registry.redhat.io",
	"s3.eu-de.cloud-object-storage.appdomain.cloud",
	// Resources of other products, written as <plural>.<group>, and two group or driver names. Each is exact:
	// acme.velero.io is refused although backups.velero.io is not.
	"kubemacpool.io", "topolvm.io", "clusteruserdefinednetworks.k8s.ovn.org", "userdefinednetworks.k8s.ovn.org", "k8s.v1.cni.cncf.io",
	"migrations.forklift.konveyor.io", "plans.forklift.konveyor.io", "providers.forklift.konveyor.io",
	"multi-networkpolicies.k8s.cni.cncf.io", "network-attachment-definitions.k8s.cni.cncf.io",
	"nodenetworkconfigurationenactments.nmstate.io", "nodenetworkconfigurationpolicies.nmstate.io", "nodenetworkstates.nmstate.io",
	"policies.config.kio.kasten.io", "restorepoints.apps.kio.kasten.io"}

// apiNames are API groups and kinds of other products that the administrator's pages name, each by its exact name.
// They are not allowed by domain: acme.velero.io would put a customer's name in the left-hand label.
var apiNames = map[string]bool{
	"apps.kio.kasten.io": true, "config.kio.kasten.io": true, "backups.velero.io": true, "velero.io": true,
	"cert-manager.io": true, "certificates.cert-manager.io": true, "forklift.konveyor.io": true, "k8s.cni.cncf.io": true,
	"k8s.ovn.org": true, "nmstate.io": true, "operators.coreos.com": true, "fence-agents-remediation.medik8s.io": true,
	"nodemaintenance.medik8s.io": true, "remediation.medik8s.io": true, "self-node-remediation.medik8s.io": true,
}

func hostAllowed(h string) bool {
	h = strings.ToLower(h)
	if slices.Contains(exactHosts, h) || apiNames[h] {
		return true
	}
	for _, a := range allowedHosts {
		if h == a || (a != "cloud.ibm.com" && strings.HasSuffix(h, "."+a)) {
			return true
		}
	}
	return false
}

type forbidden struct{ words []string }

func newForbidden(extra []string) *forbidden {
	f := &forbidden{}
	for _, w := range extra {
		if w = strings.ToLower(strings.TrimSpace(w)); w != "" {
			f.words = append(f.words, w)
		}
	}
	return f
}

// find returns a description of the first string in s that looks like it came from a real environment, or "".
func (f *forbidden) find(s string) string {
	if leak := f.findName(s); leak != "" {
		return leak
	}
	for _, m := range ipv4.FindAllString(s, -1) {
		if a, err := netip.ParseAddr(m); err == nil && !inExamples(a) {
			return "the IP address " + quote(m)
		}
	}
	for _, m := range ipv6.FindAllString(s, -1) {
		if a, err := netip.ParseAddr(strings.TrimRight(m, ":")); err == nil && !inExamples(a) {
			return "the IP address " + quote(m)
		}
	}
	for what, re := range map[string]*regexp.Regexp{"a token": osToken, "a JWT": jwt, "a bearer token": bearer} {
		if m := re.FindString(s); m != "" {
			return what + " " + quote(m)
		}
	}
	for _, m := range opaque.FindAllString(s, -1) {
		if hasLetter(m) && hasDigit(m) && !wordsJoinedByHyphens(m) {
			return "the long opaque string " + quote(m) + ", which looks like a key or a token"
		}
	}
	for _, m := range email.FindAllStringSubmatch(s, -1) {
		if !hostAllowed(m[1]) {
			return "the e-mail address " + quote(m[0])
		}
	}
	for _, m := range host.FindAllString(s, -1) {
		if !hostAllowed(m) {
			return "the host name " + quote(m)
		}
	}
	return ""
}

// findName returns a description of the first forbidden name in s, or "".
func (f *forbidden) findName(s string) string {
	low := strings.ToLower(s)
	if h := hashedName(low); h != "" {
		return h
	}
	for _, w := range f.words {
		if strings.Contains(low, w) {
			return "the name " + quote(w)
		}
	}
	return ""
}

// hashedName looks for a built-in name by hashing every run of the right length inside every word of s.
func hashedName(low string) string {
	for _, tok := range strings.FieldsFunc(low, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		for hash, n := range labHashes {
			for i := 0; i+n <= len(tok); i++ {
				sum := sha256.Sum256([]byte(tok[i : i+n]))
				if hex.EncodeToString(sum[:]) == hash {
					return "a name from the lab cluster"
				}
			}
		}
	}
	return ""
}

func inExamples(a netip.Addr) bool {
	for _, p := range examplePrefixes {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

func quote(s string) string { return `"` + s + `"` }

func hasLetter(s string) bool { return strings.IndexFunc(s, unicode.IsLetter) >= 0 }
func hasDigit(s string) bool  { return strings.IndexFunc(s, unicode.IsDigit) >= 0 }

// wordsJoinedByHyphens says a long string is a name made of words, such as an image name
// (vm-network-latency-checkup-rhel9): four or more parts, at least three in four of them plain lower-case words.
// A UUID or a token has parts of hex digits or of mixed characters, so it is not one.
func wordsJoinedByHyphens(s string) bool {
	parts := strings.Split(s, "-")
	if len(parts) < 4 {
		return false
	}
	words := 0
	for _, p := range parts {
		if len(p) >= 2 && strings.IndexFunc(p, func(r rune) bool { return r < 'a' || r > 'z' }) < 0 {
			words++
		}
	}
	return words*4 >= len(parts)*3
}
