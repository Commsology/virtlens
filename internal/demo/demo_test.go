package demo_test

import (
	"testing"

	"github.com/neil1taylor/virtlens/internal/demo"
)

func TestClusterNameIsFixedAndNotEmpty(t *testing.T) {
	a, b := demo.Cluster(), demo.Cluster()
	if a.Name == "" {
		t.Fatal("demo cluster has no name")
	}
	if a != b {
		t.Fatalf("demo cluster is not deterministic: %+v vs %+v", a, b)
	}
}
