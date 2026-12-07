package checkups_test

import (
	"slices"
	"testing"

	"github.com/neil1taylor/virtlens/internal/checkups"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

func named(ns, name string) snapshot.Object {
	md := map[string]any{"name": name}
	if ns != "" {
		md["namespace"] = ns
	}
	return snapshot.Object{"metadata": md}
}

func TestWhatAUserMayCheckAgainstIsWhatTheirSnapshotHoldsAndAKindTheyCannotReadIsNotKnown(t *testing.T) {
	full := &snapshot.Snapshot{Scope: snapshot.Scope{FullRead: true}, Objects: map[string][]snapshot.Object{
		snapshot.ResNodes:          {named("", "node-1"), named("", "node-2")},
		snapshot.ResStorageClasses: {named("", "ceph")},
		snapshot.ResNADs:           {named("team-a", "blue")},
	}}
	in := checkups.InputsFrom(full)
	if !in.Namespaces.All || !in.Namespaces.Read {
		t.Errorf("a full-read user may name any namespace: %+v", in.Namespaces)
	}
	if !in.Nodes.Read || !slices.Equal(in.Nodes.Names, []string{"node-1", "node-2"}) || !in.StorageClasses.Read || !in.NADs.Read || !slices.Equal(in.NADs.Names, []string{"team-a/blue"}) {
		t.Errorf("%+v", in)
	}

	limited := &snapshot.Snapshot{Scope: snapshot.Scope{Namespaces: []string{"team-a"}, Refusals: []snapshot.Refusal{
		{Resource: snapshot.ResNodes, Verb: "list"}, {Resource: snapshot.ResStorageClasses, Verb: "list"}}},
		Missing: []string{snapshot.ResNADs}, Objects: map[string][]snapshot.Object{}}
	in = checkups.InputsFrom(limited)
	if in.Namespaces.All || !in.Namespaces.Read || !slices.Equal(in.Namespaces.Names, []string{"team-a"}) {
		t.Errorf("a limited user may name their own namespaces: %+v", in.Namespaces)
	}
	for name, n := range map[string]checkups.Names{"nodes": in.Nodes, "classes": in.StorageClasses, "NADs": in.NADs} {
		if n.Read || n.Reason == "" || len(n.Names) != 0 {
			t.Errorf("%s of a user who cannot read them: %+v", name, n)
		}
	}
	unread := checkups.InputsFrom(&snapshot.Snapshot{Scope: snapshot.Scope{FullRead: true}, Unread: []string{snapshot.ResNodes}})
	if unread.Nodes.Read {
		t.Errorf("a kind the recording never listed is not an empty list: %+v", unread.Nodes)
	}
	if got := checkups.InputsFrom(nil); got.Nodes.Read || got.Namespaces.Read {
		t.Errorf("no snapshot, nothing known: %+v", got)
	}
}
