package reports_test

import (
	"testing"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// When the user may not list VMs, or the cluster does not serve them, no VM was
// counted: a card that says 0 would read as "there are none". Every card that
// counts VMs says not known, with the reason the page note gives.
func TestWhenVMsCannotBeListedTheCardsThatCountThemAreNotKnownAndNeverZero(t *testing.T) {
	refused := snapshot.Scope{Namespaces: []string{"a"}, Refusals: []snapshot.Refusal{{Resource: snapshot.ResVMs, Verb: "list"}}}
	cases := map[string]func(w *world){
		"refused": func(w *world) { w.scope = refused; w.vms = nil },
		"missing": func(w *world) { w.missing = []string{snapshot.ResVMs}; w.vms = nil },
	}
	reports := map[string][]string{
		"licence":   {"windows-vms", "windows-vcpus", "rhel-vms"},
		"showback":  {"namespaces", "vms", "vcpus", "memory", "storage"},
		"rightsize": {"fewer-vcpus", "less-memory", "stopped-long", "never-started", "not-assessed"},
	}
	worlds := map[string]func(*testing.T) world{"licence": licenceWorld, "showback": showbackWorld, "rightsize": rightsizeWorld}
	for how, apply := range cases {
		for id, cards := range reports {
			w := worlds[id](t)
			apply(&w)
			r := w.report(t, id)
			for _, card := range cards {
				c := cardOf(t, r, card)
				if c.Value != nil {
					t.Errorf("%s/%s/%s: value %d, want not known", how, id, card, *c.Value)
				}
				if c.Reason == "" {
					t.Errorf("%s/%s/%s: no reason", how, id, card)
				}
			}
		}
	}
}
