package health

import "testing"

func TestAboutGivesTheFindingsOfOneObjectByItsKindNamespaceAndName(t *testing.T) {
	vm := ObjectRef{Kind: "VirtualMachine", Namespace: "prod", Name: "web"}
	node := ObjectRef{Kind: "Node", Name: "web"}
	res := Result{Findings: []Finding{
		{CheckID: "VM001", Object: vm},
		{CheckID: "ND003", Object: node},
		{CheckID: "VM011", Object: ObjectRef{Kind: "VirtualMachine", Namespace: "prod"}, Related: []ObjectRef{{Kind: "VirtualMachine", Namespace: "prod", Name: "web"}, {Kind: "VirtualMachine", Namespace: "prod", Name: "db"}}},
		{CheckID: "VM001", Object: ObjectRef{Kind: "VirtualMachine", Namespace: "dev", Name: "web"}},
	}}
	ids := func(fs []Finding) string {
		s := ""
		for _, f := range fs {
			s += f.CheckID + " "
		}
		return s
	}
	if got := ids(res.About("VirtualMachine", "prod", "web")); got != "VM001 VM011 " {
		t.Errorf("the VM prod/web has %q: its own finding and the line that lists it, not the node of the same name or another namespace's VM", got)
	}
	if got := ids(res.About("Node", "", "web")); got != "ND003 " {
		t.Errorf("the node web has %q", got)
	}
	if got := res.About("VirtualMachine", "prod", ""); len(got) != 0 {
		t.Errorf("an object with no name has findings %v: a finding about a set has no name, so it would match every one", got)
	}
}
