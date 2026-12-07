package export_test

import (
	"bytes"
	"regexp"
	"sort"
	"strings"
	"testing"

	"sigs.k8s.io/yaml"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/export"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

type inventory struct {
	All struct {
		Hosts    map[string]map[string]any `json:"hosts"`
		Vars     map[string]any            `json:"vars"`
		Children map[string]struct {
			Hosts map[string]any `json:"hosts"`
			Vars  map[string]any `json:"vars"`
		} `json:"children"`
	} `json:"all"`
}

func ansibleOf(t *testing.T, r *export.Report) (inventory, string) {
	t.Helper()
	var buf bytes.Buffer
	if err := r.WriteAnsible(&buf); err != nil {
		t.Fatal(err)
	}
	var inv inventory
	// Strict: a duplicate key anywhere would be an error here and in Ansible.
	if err := yaml.UnmarshalStrict(buf.Bytes(), &inv); err != nil {
		t.Fatalf("the inventory is not valid YAML: %v\n%s", err, buf.String())
	}
	return inv, buf.String()
}

var safeName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

func TestTheInventoryHasOneHostPerSelectedVMAndGroupsByNamespaceLabelAndOS(t *testing.T) {
	r := report(t, demo.Snapshot(), "namespace=prod,data")
	inv, _ := ansibleOf(t, r)
	if len(inv.All.Hosts) != len(r.VMs) {
		t.Fatalf("%d hosts for %d VMs", len(inv.All.Hosts), len(r.VMs))
	}
	got := map[string]bool{}
	for alias, vars := range inv.All.Hosts {
		if !safeName.MatchString(alias) {
			t.Errorf("host alias %q is not a safe name", alias)
		}
		got[vars["virtlens_id"].(string)] = true
	}
	for _, row := range r.VMs {
		if !got[row.ID] {
			t.Errorf("VM %s is not in the inventory", row.ID)
		}
	}
	groups := map[string]bool{}
	for g := range inv.All.Children {
		groups[g] = true
		if !regexp.MustCompile(`^(namespace|label|os)_[a-z0-9_]+$|^virtlens_address_not_known$|^os_not_known$`).MatchString(g) {
			t.Errorf("unexpected group %q", g)
		}
	}
	for _, want := range []string{"namespace_prod", "namespace_data", "label_app_etl_01", "os_red_hat_enterprise_linux_9_6", "os_not_known"} {
		if !groups[want] {
			t.Errorf("no group %q in %v", want, sortedKeys(groups))
		}
	}
	// Every host sits in exactly one namespace group.
	count := map[string]int{}
	for g, c := range inv.All.Children {
		if strings.HasPrefix(g, "namespace_") {
			for h := range c.Hosts {
				count[h]++
			}
		}
	}
	for alias := range inv.All.Hosts {
		if count[alias] != 1 {
			t.Errorf("host %s is in %d namespace groups", alias, count[alias])
		}
	}
}

func sortedKeys(m map[string]bool) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func TestAHostWithNoAddressIsSaidToHaveNoneAndIsNeverGivenOne(t *testing.T) {
	r := report(t, demo.Snapshot(), "")
	inv, _ := ansibleOf(t, r)
	withIP, without := 0, 0
	byID := map[string]tables.Row{}
	for _, row := range r.VMs {
		byID[row.ID] = row
	}
	for alias, vars := range inv.All.Hosts {
		row := byID[vars["virtlens_id"].(string)]
		ip, known := row.Cells["ip"].(string)
		_, hasAddr := vars["ansible_host"]
		inGroup := false
		if g, ok := inv.All.Children["virtlens_address_not_known"]; ok {
			_, inGroup = g.Hosts[alias]
		}
		if known {
			withIP++
			if vars["ansible_host"] != ip || vars["virtlens_address_known"] != true || inGroup {
				t.Errorf("%s: address %v known %v in group %v, want %s", alias, vars["ansible_host"], vars["virtlens_address_known"], inGroup, ip)
			}
		} else {
			without++
			if hasAddr || vars["virtlens_address_known"] != false || !inGroup {
				t.Errorf("%s has no address but ansible_host=%v known=%v inGroup=%v", alias, vars["ansible_host"], vars["virtlens_address_known"], inGroup)
			}
		}
	}
	if withIP == 0 || without == 0 {
		t.Fatalf("the demo must have VMs with and without an address (%d, %d)", withIP, without)
	}
}

func TestAHostCarriesOnlyTheseVariablesSoNoSecretOrGuestUserCanAppear(t *testing.T) {
	snap := demo.Snapshot()
	meta := snap.VMs()[0]["metadata"].(map[string]any)
	meta["annotations"] = map[string]any{"example.com/credentials": "annotation-secret-value"}
	r := report(t, snap, "")
	inv, text := ansibleOf(t, r)
	allowed := map[string]bool{"ansible_host": true, "virtlens_id": true, "virtlens_vm": true, "virtlens_namespace": true, "virtlens_status": true,
		"virtlens_node": true, "virtlens_os": true, "virtlens_vcpus": true, "virtlens_memory_bytes": true, "virtlens_uid": true,
		"virtlens_labels": true, "virtlens_address_known": true, "virtlens_cluster": true, "virtlens_cluster_uid": true}
	for alias, vars := range inv.All.Hosts {
		for k := range vars {
			if !allowed[k] {
				t.Errorf("host %s has variable %q", alias, k)
			}
		}
	}
	lower := strings.ToLower(text)
	for _, banned := range []string{"annotation-secret-value", "password", "token", "ansible_user", "ansible_ssh", "become", "private_key", "ansible_connection"} {
		if strings.Contains(lower, banned) {
			t.Errorf("the inventory contains %q", banned)
		}
	}
}

func TestEveryHostCarriesTheClusterNameAndUID(t *testing.T) {
	r := report(t, demo.Snapshot(), "")
	inv, _ := ansibleOf(t, r)
	for alias, vars := range inv.All.Hosts {
		if vars["virtlens_cluster"] != r.Cluster.Name {
			t.Errorf("%s: cluster %v", alias, vars["virtlens_cluster"])
		}
		if uid, ok := vars["virtlens_cluster_uid"]; r.Cluster.UID != "" && (!ok || uid != r.Cluster.UID) {
			t.Errorf("%s: cluster UID %v", alias, uid)
		}
	}
}

func TestAHostileNameCannotInjectAHostAGroupAKeyOrAComment(t *testing.T) {
	snap := demo.Snapshot()
	vms := snap.VMs()
	hostile := []string{"x\n  evil: {ansible_host: 6.6.6.6}", "a: b", "- c", "\"q\"", "web 1", "web_1", "#c\nmore", "{{ lookup('pipe','id') }}", "é世界", "x\r\ny"}
	for i, name := range hostile {
		meta := vms[i]["metadata"].(map[string]any)
		meta["name"] = name
		meta["namespace"] = "ns\n  evil2: 1"
		meta["labels"] = map[string]any{"k\nevil3: 1": "v: [\nx", "app": "web\n  evil4: y"}
	}
	r := report(t, snap, "")
	inv, text := ansibleOf(t, r)
	if len(inv.All.Hosts) != len(r.VMs) {
		t.Fatalf("%d hosts for %d VMs: two names became one host", len(inv.All.Hosts), len(r.VMs))
	}
	for alias := range inv.All.Hosts {
		if !safeName.MatchString(alias) {
			t.Errorf("host alias %q", alias)
		}
	}
	for g := range inv.All.Children {
		if !regexp.MustCompile(`^[a-z][a-z0-9_]*$`).MatchString(g) {
			t.Errorf("group name %q", g)
		}
	}
	for _, line := range strings.Split(text, "\n") {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "evil") || strings.HasPrefix(trim, "more") || strings.HasPrefix(trim, "- c") {
			t.Errorf("an injected line: %q", line)
		}
		if strings.HasPrefix(trim, "#") && strings.ContainsAny(trim, "{}\"") {
			t.Errorf("a comment carries data: %q", line)
		}
	}
	for _, key := range []string{"evil", "evil2", "evil3", "evil4"} {
		if _, ok := inv.All.Vars[key]; ok {
			t.Errorf("injected key %q in all.vars", key)
		}
		for alias, vars := range inv.All.Hosts {
			if _, ok := vars[key]; ok {
				t.Errorf("injected key %q on %s", key, alias)
			}
		}
	}
	// The real name is kept, as a string.
	seen := false
	for _, vars := range inv.All.Hosts {
		if vars["virtlens_vm"] == hostile[0] {
			seen = true
		}
	}
	if !seen {
		t.Error("the name was changed instead of quoted")
	}
}

func TestTwoNamesThatReduceToOneAliasStayTwoHostsDeterministically(t *testing.T) {
	snap := demo.Snapshot()
	for i, name := range []string{"web 1", "web_1", "web/1"} {
		meta := snap.VMs()[i]["metadata"].(map[string]any)
		meta["name"], meta["namespace"] = name, "same"
	}
	a, _ := ansibleOf(t, report(t, snap, ""))
	b, _ := ansibleOf(t, report(t, snap, ""))
	if len(a.All.Hosts) != 50 {
		t.Fatalf("%d hosts", len(a.All.Hosts))
	}
	var one, two []string
	for k := range a.All.Hosts {
		one = append(one, k)
	}
	for k := range b.All.Hosts {
		two = append(two, k)
	}
	sort.Strings(one)
	sort.Strings(two)
	if strings.Join(one, ",") != strings.Join(two, ",") {
		t.Error("aliases differ between two exports of the same data")
	}
}

func TestTheIssuesAreInTheInventoryAsDataAndAVMListThatCouldNotBeReadIsSaidNotEmpty(t *testing.T) {
	snap := demo.Snapshot()
	vt, _ := tables.Get("vms")
	snap.Missing = []string{vt.Needs}
	inv, text := ansibleOf(t, report(t, snap, ""))
	if len(inv.All.Hosts) != 0 {
		t.Fatalf("%d hosts", len(inv.All.Hosts))
	}
	if _, ok := inv.All.Vars["virtlens_vms_not_known"]; !ok {
		t.Errorf("an empty inventory does not say the VMs could not be read:\n%s", text)
	}
	issues, ok := inv.All.Vars["virtlens_issues"].([]any)
	if !ok || len(issues) == 0 {
		t.Errorf("no issues in all.vars: %v", inv.All.Vars["virtlens_issues"])
	}
	lim := demo.Snapshot()
	lim.Scope = snapshot.Scope{Namespaces: []string{"prod"}, Refusals: []snapshot.Refusal{{Resource: "nodes", Verb: "list", Role: "cluster-reader"}}}
	inv, _ = ansibleOf(t, report(t, lim, ""))
	found := false
	refused, _ := inv.All.Vars["virtlens_issues"].([]any)
	for _, is := range refused {
		found = found || strings.Contains(is.(string), "nodes")
	}
	if !found {
		t.Error("a refused read is not in the issues")
	}
}

// Ansible runs a variable that holds {{ ... }} as a template when the variable is
// used, so every name from the cluster must be tagged !unsafe.
func TestNamesFromTheClusterAreTaggedUnsafeSoAnsibleNeverRunsThem(t *testing.T) {
	snap := demo.Snapshot()
	snap.VMs()[0]["metadata"].(map[string]any)["name"] = "{{ lookup('pipe','id') }}"
	_, text := ansibleOf(t, report(t, snap, ""))
	if !strings.Contains(text, `virtlens_vm: !unsafe "{{ lookup('pipe','id') }}"`) {
		t.Error("the VM name is not an !unsafe scalar")
	}
	for _, line := range strings.Split(text, "\n") {
		if strings.Contains(line, "{{") && !strings.Contains(line, "!unsafe") {
			t.Errorf("template text outside an !unsafe scalar: %q", line)
		}
	}
}
