package health_test

import (
	"fmt"
	"testing"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/health"
)

func TestEveryVMCheckFiresAtLeastOnceOnTheDemoCluster(t *testing.T) {
	res := health.Run(demo.Snapshot())
	got := map[string]int{}
	for _, f := range res.Findings {
		got[f.CheckID]++
	}
	for i := 1; i <= 19; i++ {
		id := fmt.Sprintf("VM%03d", i)
		if got[id] == 0 {
			t.Errorf("%s never fires on the demo cluster", id)
		}
	}
}
