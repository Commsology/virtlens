package collector_test

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/collector"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/testcluster"
)

// Spec D6: a user shares the cluster snapshot only if they can read everything
// it contains. Whatever is registered is read into it, so whatever is
// registered is part of the full-read check. This runs the real check against a
// cluster that serves every registered kind: a user refused any one of them is
// not full-read, and a user refused none is.
func TestNoRegisteredKindIsLeftOutOfTheFullReadCheck(t *testing.T) {
	// Kinds registered with no thought for the check, as a later ticket might.
	register(t, snapshot.Kind{Group: "example.com", Version: "v1", Resource: "forgotten", Namespaced: true})
	register(t, snapshot.Kind{Group: "example.com", Version: "v1", Resource: "cluster-forgotten"})
	register(t, snapshot.Kind{Version: "v1", Resource: "pinned", Namespaced: true, Namespace: "openshift-cnv"})

	c := newCluster(t)
	for _, k := range snapshot.Kinds() {
		if k.Group != "kubevirt.io" || (k.Resource != "virtualmachines" && k.Resource != "virtualmachineinstances") { // the fake serves those two itself
			c.Define(k.Group, k.Version, k.Resource, "Kind", k.Namespaced)
		}
	}
	c.AddUser("tok-all", testcluster.User{Name: "all", All: true})
	reader := collector.New(collector.Options{})
	if ok, err := reader.CanReadEverything(context.Background(), cfgFor(t, c, "tok-all")); err != nil || !ok {
		t.Fatalf("a user who may list every registered kind is not full-read: %v %v", ok, err)
	}
	for i, k := range snapshot.Kinds() {
		token := "tok-no-" + strconv.Itoa(i)
		c.AddUser(token, testcluster.User{Name: token, All: true, Forbidden: []string{k.Resource}})
		ok, err := reader.CanReadEverything(context.Background(), cfgFor(t, c, token))
		if k.Optional {
			// An optional kind is checked on its own (CanReadOptional), and a user refused it stays full-read.
			if opt, oerr := reader.CanReadOptional(context.Background(), cfgFor(t, c, token)); err != nil || !ok || oerr != nil || opt {
				t.Errorf("a user refused the optional %s: full-read %v (%v), optional %v (%v)", k.ID(), ok, err, opt, oerr)
			}
			continue
		}
		if err != nil || ok {
			t.Errorf("a user refused %s is full-read (%v, %v): the kind is left out of the check", k.ID(), ok, err)
		}
	}
}

// A check that cannot be made is an error, never "yes".
func TestTheFullReadCheckFailsClosedWhenTheClusterCannotBeAsked(t *testing.T) {
	c := newCluster(t)
	cfg := cfgFor(t, c, "tok-admin")
	c.Blackhole()
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	ok, err := collector.New(collector.Options{}).CanReadEverything(ctx, cfg)
	if ok || err == nil {
		t.Fatalf("got %v, %v", ok, err)
	}
}
