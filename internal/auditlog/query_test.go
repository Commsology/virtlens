package auditlog_test

import (
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/auditlog"
)

func TestTheQueryIsBoundedByNamespaceResourceAndNames(t *testing.T) {
	q, err := auditlog.Scope{Namespace: "shop", VM: "web.1", Migrations: []string{"web-mig-x"}, Snapshots: []string{"snap-1"}}.LogQL()
	if err != nil {
		t.Fatal(err)
	}
	want := `{log_type="audit"} | json | stage="ResponseComplete" | objectRef_namespace="shop"` +
		` | objectRef_resource=~"virtualmachines|virtualmachineinstances|virtualmachineinstancemigrations|virtualmachinesnapshots"` +
		` | objectRef_subresource!="status" | verb=~"create|update|patch|delete"` +
		` | objectRef_name=~"web\\.1|web-mig-x|snap-1"`
	if q != want {
		t.Fatalf("query\n got %s\nwant %s", q, want)
	}
}

func TestANameThatIsNotAKubernetesNameCannotReachTheQuery(t *testing.T) {
	for _, bad := range []string{`a"b`, `a|b`, `a b`, `a\`, `A`, `a.*`, "a\nb", ``, strings.Repeat("a", 254)} {
		if _, err := (auditlog.Scope{Namespace: "shop", VM: bad}).LogQL(); err == nil {
			t.Errorf("VM name %q was accepted", bad)
		}
		if _, err := (auditlog.Scope{Namespace: "shop", VM: "web", Snapshots: []string{bad}}).LogQL(); err == nil {
			t.Errorf("snapshot name %q was accepted", bad)
		}
		if _, err := (auditlog.Scope{Namespace: bad, VM: "web"}).LogQL(); err == nil {
			t.Errorf("namespace %q was accepted", bad)
		}
	}
}

func TestOnlyTheVMsOwnObjectsAreWanted(t *testing.T) {
	s := auditlog.Scope{Namespace: "shop", VM: "web", Migrations: []string{"mig-1"}, Snapshots: []string{"snap-1"}}
	for _, c := range []struct {
		e    auditlog.Entry
		want bool
	}{
		{auditlog.Entry{Namespace: "shop", Resource: "virtualmachines", Name: "web"}, true},
		{auditlog.Entry{Namespace: "shop", Resource: "virtualmachineinstances", Name: "web"}, true},
		{auditlog.Entry{Namespace: "shop", Resource: "virtualmachineinstancemigrations", Name: "mig-1"}, true},
		{auditlog.Entry{Namespace: "shop", Resource: "virtualmachinesnapshots", Name: "snap-1"}, true},
		{auditlog.Entry{Namespace: "shop", Resource: "virtualmachinesnapshots", Name: "web"}, false},
		{auditlog.Entry{Namespace: "shop", Resource: "virtualmachines", Name: "mig-1"}, false},
		{auditlog.Entry{Namespace: "other", Resource: "virtualmachines", Name: "web"}, false},
		{auditlog.Entry{Namespace: "shop", Resource: "pods", Name: "web"}, false},
	} {
		if got := s.Wants(c.e); got != c.want {
			t.Errorf("%+v: got %v want %v", c.e, got, c.want)
		}
	}
}
