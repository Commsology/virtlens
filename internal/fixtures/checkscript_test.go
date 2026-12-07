package fixtures_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

const script = "../../tools/check-fixture.sh"

func runCheck(t *testing.T, bundle, list string) (string, int) {
	t.Helper()
	if _, err := exec.LookPath("tar"); err != nil {
		t.Skip("no tar")
	}
	out, err := exec.Command("bash", script, bundle, list).CombinedOutput()
	if err == nil {
		return string(out), 0
	}
	if ee, ok := err.(*exec.ExitError); ok {
		return string(out), ee.ExitCode()
	}
	t.Fatal(err)
	return "", -1
}

func TestCheckFixtureFailsWhenAForbiddenStringIsAnywhereInTheBundle(t *testing.T) {
	dir := t.TempDir()
	bundle := filepath.Join(dir, "b.tar.gz")
	if err := fixtures.WriteFile(bundle, seededBundle()); err != nil { // unsanitised: real strings in contents and paths
		t.Fatal(err)
	}
	for _, s := range []string{"payroll-db-01", "ACMECORP.COM", "s3cr3t-T0ken-value", "10.240.64.7"} {
		list := filepath.Join(dir, "list")
		_ = os.WriteFile(list, []byte("# comment\n\nzzz-not-there\n"+s+"\n"), 0o600)
		out, code := runCheck(t, bundle, list)
		if code != 1 || !strings.Contains(strings.ToLower(out), strings.ToLower(s)) {
			t.Errorf("%q: exit %d, output %q", s, code, out)
		}
	}
}

func TestCheckFixturePassesASanitisedBundleAndNamesWhatItChecked(t *testing.T) {
	dir := t.TempDir()
	bundle := filepath.Join(dir, "b.tar.gz")
	san, err := fixtures.Sanitise(seededBundle(), identity())
	if err != nil {
		t.Fatal(err)
	}
	if err := fixtures.WriteFile(bundle, san); err != nil {
		t.Fatal(err)
	}
	list := filepath.Join(dir, "list")
	_ = os.WriteFile(list, []byte(strings.Join(seeded, "\n")+"\n"), 0o600)
	out, code := runCheck(t, bundle, list)
	if code != 0 || !strings.Contains(out, "checked") {
		t.Fatalf("exit %d: %s", code, out)
	}
}

func TestCheckFixtureRefusesAnEmptyListBecauseThatWouldPassEverything(t *testing.T) {
	dir := t.TempDir()
	bundle := filepath.Join(dir, "b.tar.gz")
	if err := fixtures.WriteFile(bundle, seededBundle()); err != nil {
		t.Fatal(err)
	}
	list := filepath.Join(dir, "list")
	_ = os.WriteFile(list, []byte("# nothing\n\n"), 0o600)
	if _, code := runCheck(t, bundle, list); code != 2 {
		t.Fatalf("exit %d", code)
	}
	if _, code := runCheck(t, bundle, filepath.Join(dir, "missing")); code != 2 {
		t.Fatalf("missing list: exit %d", code)
	}
	if _, code := runCheck(t, filepath.Join(dir, "missing.tar.gz"), list); code != 2 {
		t.Fatalf("missing bundle: exit %d", code)
	}
}

// The lab bundle held "example-dpa" although the list held "example-cluster": the list named the
// cluster whole and not the word "example", and the script looks for strings, not for the words in them.
// The script cannot add the words itself (a list holds addresses and e-mails too), so it says which
// words of a name the list does not hold, and the list must.
func nameBundle(t *testing.T) string {
	t.Helper()
	b := seededBundle()
	b.Lists = append(b.Lists, fixtures.List{Group: "oadp.openshift.io", Version: "v1alpha1", Resource: "dataprotectionapplications",
		Items: []snapshot.Object{{"metadata": map[string]any{"name": "zorblat-dpa", "namespace": "openshift-adp"}}}})
	bundle := filepath.Join(t.TempDir(), "b.tar.gz")
	if err := fixtures.WriteFile(bundle, b); err != nil {
		t.Fatal(err)
	}
	return bundle
}

func TestCheckFixtureSaysWhichWordsOfAListedNameTheListDoesNotHold(t *testing.T) {
	bundle := nameBundle(t)
	list := filepath.Join(t.TempDir(), "list")
	_ = os.WriteFile(list, []byte("zorblat-prod-eude\n10.1.2.3\njane.smith@acmecorp.com\n"), 0o600)
	out, _ := runCheck(t, bundle, list)
	for _, want := range []string{"zorblat", "prod", "eude", "smith", "acmecorp"} {
		if !strings.Contains(out, "does not hold the word \""+want+"\"") {
			t.Errorf("no note for %q: %s", want, out)
		}
	}
	if strings.Contains(out, "does not hold the word \"10\"") {
		t.Errorf("a number was reported as a word: %s", out)
	}
}

func TestCheckFixtureFindsTheWordOnceTheListHoldsIt(t *testing.T) {
	bundle := nameBundle(t)
	list := filepath.Join(t.TempDir(), "list")
	_ = os.WriteFile(list, []byte("zorblat-prod-eude\nzorblat\n"), 0o600)
	out, code := runCheck(t, bundle, list)
	if code != 1 || !strings.Contains(out, "zorblat-dpa") && !strings.Contains(out, "dataprotectionapplications") {
		t.Fatalf("exit %d: %s", code, out)
	}
	if strings.Contains(out, "does not hold the word \"zorblat\"") {
		t.Errorf("the word is in the list but was reported: %s", out)
	}
}
