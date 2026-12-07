package diagnostics

import (
	"testing"

	"github.com/neil1taylor/virtlens/internal/health"
)

func TestHideTakesOtherObjectsOutOfATextAndKeepsThePunctuation(t *testing.T) {
	subject := health.ObjectRef{Kind: "VirtualMachine", Namespace: "a", Name: "web"}
	others := []health.ObjectRef{{Kind: "VirtualMachine", Namespace: "a", Name: "web-2"}, {Kind: "VirtualMachine", Namespace: "b", Name: "other"}, {Kind: "VirtualMachine", Namespace: "b", Name: "web"}}
	for in, want := range map[string]string{
		"3 VMs: a/web, a/web-2 and b/other. Done.": "3 VMs: a/web, [another object] and [another object]. Done.",
		"web-2 and other, web-2.":                  "[another object] and [another object], [another object].",
		"others and mother and other-x stay":       "others and mother and other-x stay",
		"web stays, b/web goes":                    "web stays, [another object] goes",
		"other":                                    "[another object]",
	} {
		if got := hide(in, others, subject); got != want {
			t.Errorf("hide(%q) = %q, want %q", in, got, want)
		}
	}
}
