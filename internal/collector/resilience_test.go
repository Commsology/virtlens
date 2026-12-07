package collector_test

import (
	"context"
	"fmt"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/collector"
)

func TestAListWhoseContinueTokenExpiredIsRestartedOnceFromTheBeginning(t *testing.T) {
	c := newCluster(t)
	c.AddVMs("a", "vm", 1200)
	c.ExpireContinue(1)
	snap, err := collector.New(collector.Options{}).Collect(context.Background(), cfgFor(t, c, "tok-admin"), true)
	if err != nil {
		t.Fatalf("a 410 on a continue token must not fail the refresh: %v", err)
	}
	if len(snap.VMs()) != 1200 {
		t.Fatalf("%d VMs after the restart, want 1200 (none lost, none doubled)", len(snap.VMs()))
	}
	fresh := 0
	for _, call := range c.Calls() {
		// the expiry hits whichever kind pages first; count the starts of both lists
		if (strings.HasSuffix(call.Path, "/virtualmachines") || strings.HasSuffix(call.Path, "/virtualmachineinstances")) && !strings.Contains(call.Query, "continue=") {
			fresh++
		}
	}
	if fresh != 3 {
		t.Fatalf("lists were started %d times without a token, want 3 (two firsts and one restart)", fresh)
	}
}

func TestAListIsRestartedAtMostOncePerRefresh(t *testing.T) {
	c := newCluster(t)
	for i := range 1200 { // no instances, so only one list pages and both expiries hit it
		c.AddVM("a", fmt.Sprintf("vm-%04d", i), "")
	}
	c.ExpireContinue(2)
	if _, err := collector.New(collector.Options{}).Collect(context.Background(), cfgFor(t, c, "tok-admin"), true); err == nil {
		t.Fatal("a second 410 on the same list was retried again instead of failing the refresh")
	}
}

func TestADiscoveryCallStopsWhenTheRefreshContextEnds(t *testing.T) {
	c := newCluster(t)
	c.Blackhole()
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := collector.New(collector.Options{RequestTimeout: time.Minute}).Collect(ctx, cfgFor(t, c, "tok-admin"), true)
	if err == nil || time.Since(start) > 3*time.Second {
		t.Fatalf("err %v after %v: discovery ignored the context", err, time.Since(start))
	}
}

func TestEveryRequestHasATimeoutSoABlackHoledAPIFailsAndLeavesNothingBehind(t *testing.T) {
	c := newCluster(t)
	c.Blackhole()
	read := func() error {
		start := time.Now()
		_, err := collector.New(collector.Options{RequestTimeout: 150 * time.Millisecond}).Collect(context.Background(), cfgFor(t, c, "tok-admin"), true)
		if time.Since(start) > 5*time.Second {
			t.Fatalf("a read of an API that never answers took %v", time.Since(start))
		}
		return err
	}
	if err := read(); err == nil {
		t.Fatal("a read of an API that never answers succeeded")
	}
	settle := func() int {
		var n int
		for range 40 {
			runtime.GC()
			time.Sleep(25 * time.Millisecond)
			n = runtime.NumGoroutine()
		}
		return n
	}
	baseline := settle()
	for range 5 {
		_ = read()
	}
	if after := settle(); after > baseline+3 {
		t.Fatalf("goroutines grew from %d to %d over five reads of a black-holed API", baseline, after)
	}
}

func TestTheDefaultRequestTimeoutIsSixtySeconds(t *testing.T) {
	if got := collector.Defaults().RequestTimeout; got != 60*time.Second {
		t.Fatalf("%v", got)
	}
}
