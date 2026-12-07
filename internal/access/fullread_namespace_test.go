package access_test

import (
	"context"
	"testing"

	"github.com/neil1taylor/virtlens/internal/access"
	"github.com/neil1taylor/virtlens/internal/testcluster"
)

// A fixed-namespace kind (the virt-handler pods in openshift-cnv) is asked about
// in that namespace, never cluster-wide: asking for every pod in the cluster
// would refuse users who may read the one namespace VirtLens needs.
func TestTheFullReadCheckAsksAboutAKindInItsNamespace(t *testing.T) {
	c := testcluster.New(t)
	c.AddUser("tok", testcluster.User{Name: "u", Namespaces: []string{"openshift-cnv"}})
	cfg, _, err := access.TokenConfig(c.URL, "tok", pemOf(c))
	if err != nil {
		t.Fatal(err)
	}
	ok, err := access.CanListEverything(context.Background(), cfg, []access.Resource{{Name: "pods", Namespace: "openshift-cnv"}})
	if err != nil || !ok {
		t.Fatalf("a user who may list pods in openshift-cnv was not full-read for that kind: ok %v err %v", ok, err)
	}
	ok, err = access.CanListEverything(context.Background(), cfg, []access.Resource{{Name: "pods", Namespace: "other"}})
	if err != nil || ok {
		t.Fatalf("a user who may not list pods in another namespace passed: ok %v err %v", ok, err)
	}
}
