package fixtures

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// IdentityLeakError is returned by Sanitise when what it was about to return still holds a
// fragment of the cluster's identity: the name the capture knows the cluster by, the
// infrastructure name, the cluster ID, or a distinctive word of those names. Each fragment is
// listed with the files it is in. The caller must not write the bundle.
type IdentityLeakError struct {
	Found map[string][]string // fragment -> files
}

func (e *IdentityLeakError) Error() string {
	var parts []string
	for _, f := range sortedKeys(e.Found) {
		parts = append(parts, fmt.Sprintf("%q in %s", f, strings.Join(e.Found[f], ", ")))
	}
	return "the sanitised bundle still holds part of the cluster's identity, so it was not written: " + strings.Join(parts, "; ") +
		". Find the object that holds it, add a rule for the field that names it, and capture again"
}

// IdentityFragments lists what must not survive in the sanitised copy of raw, lower-cased: the
// cluster's name as the caller and the capture know it, the infrastructure name, the cluster ID,
// and each distinctive word of those names. A name of several words ("zorblat-prod-eude") is not
// enough alone: the lab's DataProtectionApplication, "zorblat-dpa", held only its first word.
func IdentityFragments(raw *Bundle, id Identity) []string {
	var whole []string
	whole = append(whole, id.ClusterName, raw.Meta.ClusterName)
	for _, l := range raw.Lists {
		for _, o := range l.Items {
			switch l.Resource {
			case "infrastructures":
				whole = append(whole, o.Str("status", "infrastructureName"))
			case "clusterversions":
				whole = append(whole, o.Str("spec", "clusterID"))
			}
		}
	}
	seen := map[string]bool{}
	var out []string
	add := func(v string) {
		if v = strings.ToLower(strings.TrimSpace(v)); v != "" && !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	for _, w := range whole {
		if w = strings.ToLower(strings.TrimSpace(w)); len(w) >= minFragmentWord && !genericWords[w] {
			add(w)
		}
		for _, word := range wordRE.FindAllString(strings.ToLower(w), -1) {
			if len(word) >= minFragmentWord && !genericWords[word] && strings.IndexFunc(word, isLetter) >= 0 {
				add(word)
			}
		}
	}
	sort.Strings(out)
	return out
}

// minFragmentWord is the shortest name, or word of a name, that is checked. Shorter ones ("lab",
// "prod", "eude", a region code) turn up in too many public names ("labels") to refuse a bundle for;
// tools/check-fixture.sh, whose list the owner writes, is the check for those.
const minFragmentWord = 5

var wordRE = regexp.MustCompile(`[a-z0-9]+`)

func isLetter(r rune) bool { return r >= 'a' && r <= 'z' }

// genericWords are long enough to be checked but say nothing about one cluster, and appear in
// the sanitiser's own fakes or in public names: "cluster-1", "example.test", csi.vsphere.vmware.com.
var genericWords = setOf(`cluster clusters production staging testing development example openshift kubernetes redhat vmware vsphere ` +
	`https cloud global region default system public private internal`)

// checkIdentity looks in every file name and body of out for each fragment. A fragment is looked for as
// written, ignoring case, so a word inside a longer name is found too.
func checkIdentity(out *Bundle, fragments []string) error {
	entries, err := bundleEntries(out)
	if err != nil {
		return err
	}
	found := map[string][]string{}
	for _, e := range entries {
		text := strings.ToLower(e.name + "\n" + string(e.body))
		for _, f := range fragments {
			if strings.Contains(text, f) {
				found[f] = append(found[f], e.name)
			}
		}
	}
	if len(found) > 0 {
		return &IdentityLeakError{Found: found}
	}
	return nil
}
