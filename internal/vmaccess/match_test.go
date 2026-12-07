package vmaccess_test

import (
	"testing"

	"github.com/neil1taylor/virtlens/internal/vmaccess"
)

const (
	yes   = vmaccess.Yes
	named = vmaccess.Named
	no    = vmaccess.No
)

func TestEveryActionIsAColumnWithAKeyAndALabel(t *testing.T) {
	var keys []string
	for _, a := range vmaccess.Actions() {
		if a.Key == "" || a.Label == "" || a.Help == "" {
			t.Errorf("incomplete action %+v", a)
		}
		keys = append(keys, a.Key)
	}
	wantKeys := []string{"view", "create", "change", "delete", "start", "stop", "restart", "migrate", "pause", "console", "vnc", "portforward", "dataVolumes", "snapshots"}
	if len(keys) != len(wantKeys) {
		t.Fatalf("actions %v, want %v", keys, wantKeys)
	}
	for i := range keys {
		if keys[i] != wantKeys[i] {
			t.Fatalf("actions %v, want %v", keys, wantKeys)
		}
	}
}

func TestAStarVerbGivesEveryVerbOnTheResourcesItNames(t *testing.T) {
	e := rightsOf(t, `[{"apiGroups":["kubevirt.io"],"resources":["virtualmachines"],"verbs":["*"]}]`)
	want(t, e, map[string]string{"view": yes, "create": yes, "change": yes, "delete": yes, "start": no, "console": no, "dataVolumes": no})
}

func TestAStarResourceInTheGroupGivesAllItsResourcesAndSubresources(t *testing.T) {
	e := rightsOf(t, `[{"apiGroups":["subresources.kubevirt.io"],"resources":["*"],"verbs":["get","update"]}]`)
	want(t, e, map[string]string{"start": yes, "stop": yes, "restart": yes, "pause": yes, "console": yes, "vnc": yes, "portforward": yes, "view": no, "delete": no})
}

func TestAStarGroupWithStarResourceAndVerbIsEverythingAndIsFlaggedClusterAdmin(t *testing.T) {
	e := rightsOf(t, `[{"apiGroups":["*"],"resources":["*"],"verbs":["*"]}]`)
	for _, a := range vmaccess.Actions() {
		if e.Rights[a.Key] != yes {
			t.Errorf("%s: %q", a.Key, e.Rights[a.Key])
		}
	}
	if !e.ClusterAdmin || !e.Wildcard {
		t.Errorf("not flagged: %+v", e)
	}
}

func TestAResourceNamedForOneGroupDoesNotGiveTheRightInAnotherGroup(t *testing.T) {
	e := rightsOf(t, `[{"apiGroups":["other.example"],"resources":["virtualmachines"],"verbs":["*"]},{"apiGroups":[""],"resources":["virtualmachines"],"verbs":["*"]},{"verbs":["*"],"resources":["virtualmachines"]}]`)
	want(t, e, map[string]string{"view": no, "create": no, "delete": no})
}

func TestAResourceDoesNotMatchItsSubresourcesButStarSlashSubresourceDoes(t *testing.T) {
	plain := rightsOf(t, `[{"apiGroups":["subresources.kubevirt.io"],"resources":["virtualmachines"],"verbs":["update"]}]`)
	want(t, plain, map[string]string{"start": no, "stop": no, "restart": no})
	both := rightsOf(t, `[{"apiGroups":["subresources.kubevirt.io"],"resources":["*/start"],"verbs":["update"]}]`)
	want(t, both, map[string]string{"start": yes, "stop": no, "restart": no})
}

func TestResourceSlashStarIsNotAWildcardOfSubresources(t *testing.T) {
	// Kubernetes RBAC reads only "*" and "*/<subresource>"; "virtualmachines/*" matches nothing.
	e := rightsOf(t, `[{"apiGroups":["subresources.kubevirt.io"],"resources":["virtualmachines/*"],"verbs":["update"]}]`)
	want(t, e, map[string]string{"start": no, "stop": no, "restart": no})
}

func TestTheSubresourceVerbsAreGetForConsoleVNCAndPortForwardAndUpdateForTheRest(t *testing.T) {
	get := rightsOf(t, `[{"apiGroups":["subresources.kubevirt.io"],"resources":["virtualmachineinstances/console","virtualmachineinstances/vnc","virtualmachineinstances/portforward"],"verbs":["get"]}]`)
	want(t, get, map[string]string{"console": yes, "vnc": yes, "portforward": yes, "pause": no, "start": no})
	wrong := rightsOf(t, `[{"apiGroups":["subresources.kubevirt.io"],"resources":["virtualmachineinstances/console","virtualmachines/start"],"verbs":["create","delete"]}]`)
	want(t, wrong, map[string]string{"console": no, "start": no})
	upd := rightsOf(t, `[{"apiGroups":["subresources.kubevirt.io"],"resources":["virtualmachines/start","virtualmachines/stop","virtualmachines/restart","virtualmachineinstances/pause"],"verbs":["update"]}]`)
	want(t, upd, map[string]string{"start": yes, "stop": yes, "restart": yes, "pause": yes, "console": no})
}

func TestPortForwardIsGivenByTheVMOrTheInstanceSubresource(t *testing.T) {
	e := rightsOf(t, `[{"apiGroups":["subresources.kubevirt.io"],"resources":["virtualmachines/portforward"],"verbs":["get"]}]`)
	want(t, e, map[string]string{"portforward": yes, "console": no})
}

func TestViewNeedsBothGetAndList(t *testing.T) {
	want(t, rightsOf(t, `[{"apiGroups":["kubevirt.io"],"resources":["virtualmachines"],"verbs":["get"]}]`), map[string]string{"view": no})
	want(t, rightsOf(t, `[{"apiGroups":["kubevirt.io"],"resources":["virtualmachines"],"verbs":["list"]}]`), map[string]string{"view": no})
	want(t, rightsOf(t, `[{"apiGroups":["kubevirt.io"],"resources":["virtualmachines"],"verbs":["get"]},{"apiGroups":["kubevirt.io"],"resources":["virtualmachines"],"verbs":["list"]}]`), map[string]string{"view": yes})
}

func TestChangeIsUpdateOrPatchAndDeleteIsDeleteOrDeletecollection(t *testing.T) {
	want(t, rightsOf(t, `[{"apiGroups":["kubevirt.io"],"resources":["virtualmachines"],"verbs":["patch"]}]`), map[string]string{"change": yes, "create": no, "delete": no})
	want(t, rightsOf(t, `[{"apiGroups":["kubevirt.io"],"resources":["virtualmachines"],"verbs":["update"]}]`), map[string]string{"change": yes})
	want(t, rightsOf(t, `[{"apiGroups":["kubevirt.io"],"resources":["virtualmachines"],"verbs":["deletecollection"]}]`), map[string]string{"delete": yes, "change": no})
	want(t, rightsOf(t, `[{"apiGroups":["kubevirt.io"],"resources":["virtualmachines"],"verbs":["delete"]}]`), map[string]string{"delete": yes})
}

func TestMigrateIsTheSubresourceOrCreatingAMigrationObject(t *testing.T) {
	want(t, rightsOf(t, `[{"apiGroups":["subresources.kubevirt.io"],"resources":["virtualmachines/migrate"],"verbs":["update"]}]`), map[string]string{"migrate": yes})
	want(t, rightsOf(t, `[{"apiGroups":["kubevirt.io"],"resources":["virtualmachineinstancemigrations"],"verbs":["create"]}]`), map[string]string{"migrate": yes})
	want(t, rightsOf(t, `[{"apiGroups":["kubevirt.io"],"resources":["virtualmachineinstancemigrations"],"verbs":["get","list","watch"]}]`), map[string]string{"migrate": no})
}

func TestDataVolumesAndSnapshotsAreInTheirOwnGroups(t *testing.T) {
	e := rightsOf(t, `[{"apiGroups":["cdi.kubevirt.io"],"resources":["datavolumes"],"verbs":["create"]},{"apiGroups":["snapshot.kubevirt.io"],"resources":["virtualmachinesnapshots"],"verbs":["create"]}]`)
	want(t, e, map[string]string{"dataVolumes": yes, "snapshots": yes, "create": no})
	other := rightsOf(t, `[{"apiGroups":["cdi.kubevirt.io"],"resources":["datavolumes"],"verbs":["get","list"]},{"apiGroups":["snapshot.kubevirt.io"],"resources":["virtualmachinesnapshots"],"verbs":["get"]}]`)
	want(t, other, map[string]string{"dataVolumes": no, "snapshots": no})
}

func TestResourceNamesGiveNamedVMsOnlyAndNeverCreate(t *testing.T) {
	e := rightsOf(t, `[{"apiGroups":["kubevirt.io"],"resources":["virtualmachines"],"resourceNames":["web-01"],"verbs":["get","list","update","delete","create"]}]`)
	want(t, e, map[string]string{"view": named, "change": named, "delete": named, "create": no})
	// A rule without names beside it gives the right for every VM.
	both := rightsOf(t, `[{"apiGroups":["kubevirt.io"],"resources":["virtualmachines"],"resourceNames":["web-01"],"verbs":["delete"]},{"apiGroups":["kubevirt.io"],"resources":["virtualmachines"],"verbs":["delete"]}]`)
	want(t, both, map[string]string{"delete": yes})
}

func TestResourceNamesOnASubresourceRuleGiveNamedVMsOnly(t *testing.T) {
	e := rightsOf(t, `[{"apiGroups":["subresources.kubevirt.io"],"resources":["virtualmachineinstances/console"],"resourceNames":["web-01"],"verbs":["get"]}]`)
	want(t, e, map[string]string{"console": named})
}

func TestNonResourceURLRulesGiveNothing(t *testing.T) {
	e := rightsOf(t, `[{"nonResourceURLs":["*"],"verbs":["*"]}]`)
	want(t, e, map[string]string{"view": no, "create": no, "delete": no, "console": no})
	if e.Wildcard || e.ClusterAdmin {
		t.Errorf("a non-resource rule was flagged: %+v", e)
	}
}

func TestAWildcardOnKubeVirtIsFlaggedAndAnOrdinaryRuleIsNot(t *testing.T) {
	if e := rightsOf(t, `[{"apiGroups":["kubevirt.io"],"resources":["*"],"verbs":["get"]}]`); !e.Wildcard || e.ClusterAdmin {
		t.Errorf("a star resource on kubevirt.io: %+v", e)
	}
	if e := rightsOf(t, `[{"apiGroups":["subresources.kubevirt.io"],"resources":["virtualmachines/start"],"verbs":["*"]}]`); !e.Wildcard {
		t.Errorf("a star verb on the subresources: %+v", e)
	}
	if e := rightsOf(t, `[{"apiGroups":["kubevirt.io"],"resources":["virtualmachines"],"verbs":["get","list","delete"]}]`); e.Wildcard || e.ClusterAdmin {
		t.Errorf("an ordinary rule: %+v", e)
	}
	if e := rightsOf(t, `[{"apiGroups":["apps"],"resources":["*"],"verbs":["*"]}]`); e.Wildcard {
		t.Errorf("a wildcard on another group is not on kubevirt.io: %+v", e)
	}
}
