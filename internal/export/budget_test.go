package export_test

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/export"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// A budget test runs only when asked for by name: go test -run Budget.
func budgetOnly(t *testing.T) {
	t.Helper()
	if run := flag.Lookup("test.run"); run == nil || !strings.Contains(run.Value.String(), "Budget") {
		t.Skip("budget test: run with go test -run Budget")
	}
}

// scaled copies the demo's VMs and instances until there are n of each.
func scaled(t *testing.T, n int) *snapshot.Snapshot {
	t.Helper()
	snap := demo.Snapshot()
	clone := func(o snapshot.Object, i int) snapshot.Object {
		raw, err := json.Marshal(o)
		if err != nil {
			t.Fatal(err)
		}
		var c snapshot.Object
		if err := json.Unmarshal(raw, &c); err != nil {
			t.Fatal(err)
		}
		meta := c["metadata"].(map[string]any)
		meta["name"] = fmt.Sprintf("%v-%d", meta["name"], i)
		meta["uid"] = fmt.Sprintf("%v-%d", meta["uid"], i)
		return c
	}
	for _, id := range []string{snapshot.ResVMs, snapshot.ResVMIs} {
		base := snap.Of(id)
		out := append([]snapshot.Object(nil), base...)
		for i := 0; len(out) < n; i++ {
			out = append(out, clone(base[i%len(base)], i))
		}
		snap.Objects[id] = out
	}
	return snap
}

func TestBudgetWorkbookOf2000VMsBuildsInUnderTenSeconds(t *testing.T) {
	budgetOnly(t)
	snap := scaled(t, 2000)
	if got := len(snap.VMs()); got != 2000 {
		t.Fatalf("%d VMs", got)
	}
	start := time.Now()
	if err := export.Workbook(io.Discard, snap, export.Info{User: "u", Version: "v", At: time.Now()}); err != nil {
		t.Fatal(err)
	}
	took := time.Since(start)
	t.Logf("2000 VMs: workbook built in %v", took)
	if took > 10*time.Second {
		t.Fatalf("took %v, the budget is 10 s", took)
	}
}
