package main

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestTheSnapshotMemoryFlagIsInTheHelpWithItsDefault(t *testing.T) {
	var out bytes.Buffer
	_ = run([]string{"serve", "--help"}, &out, &out)
	if !strings.Contains(out.String(), "-max-snapshot-memory") || !strings.Contains(out.String(), "(default 256)") {
		t.Errorf("help:\n%s", out.String())
	}
}

func TestASnapshotMemoryLimitOfZeroIsRefused(t *testing.T) {
	err := run([]string{"serve", "--login", "--max-snapshot-memory", "0"}, &bytes.Buffer{}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "--max-snapshot-memory") {
		t.Errorf("%v", err)
	}
}

func TestTheSnapshotMemoryLimitInMiBReachesTheServerInBytes(t *testing.T) {
	path := twoContexts(t, fakeCluster(t), fakeCluster(t), "east", "west")
	auth, list, err := clustersFor(context.Background(), serveOptions{bind: "127.0.0.1", kubeconfig: path, allContexts: true,
		loginRate: 10, maxSessions: 100, maxSessionsPerCluster: 50, maxSnapshotMemory: 64})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range list {
		c.Cache.Close()
	}
	if auth.MaxSnapshotBytes != 64<<20 {
		t.Errorf("limit %d, want 64 MiB in bytes", auth.MaxSnapshotBytes)
	}
}
