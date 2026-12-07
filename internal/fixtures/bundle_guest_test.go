package fixtures_test

import (
	"encoding/json"
	"testing"

	"github.com/neil1taylor/virtlens/internal/fixtures"
)

func TestABundleWithGuestAnswersLoadsThemOntoTheSnapshot(t *testing.T) {
	b := &fixtures.Bundle{Subresources: map[string]json.RawMessage{
		"team/web/filesystemlist": json.RawMessage(`{"items":[{"diskName":"vda1","mountPoint":"/","fileSystemType":"xfs","usedBytes":1,"totalBytes":2}]}`),
	}}
	snap := b.Snapshot()
	vm := snap.Guest.Of("team", "web")
	if vm == nil || vm.FileSystems == nil || len(vm.FileSystems.Value) != 1 {
		t.Fatalf("guest of team/web = %+v", vm)
	}
}

func TestABundleWithNoGuestAnswersHasNoGuestSet(t *testing.T) {
	if g := (&fixtures.Bundle{}).Snapshot().Guest; g != nil {
		t.Errorf("Guest = %+v, want nil: nothing was read, which is not the same as nothing found", g)
	}
}
