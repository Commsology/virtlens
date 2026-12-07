package nodefailure_test

import (
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/nodefailure"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

func mhc(expected any) snapshot.Object {
	o := snapshot.Object{"metadata": M{"name": "m", "namespace": "openshift-machine-api"}, "spec": M{"selector": M{}}, "status": M{}}
	if expected != nil {
		o["status"].(M)["expectedMachines"] = expected
	}
	return o
}

// A MachineHealthCheck's status counts the Machines it selects. One that selects none cannot cover a worker,
// so it does not make a worker that nothing else covers "not known".
func TestAMachineHealthCheckThatSelectsNoMachineCoversNothingAndSaysSo(t *testing.T) {
	c := base()
	c.nhc = []snapshot.Object{nhc("blue-nhc", "Enabled", M{"matchLabels": M{"pool": "blue"}})}
	c.mhc = []snapshot.Object{mhc(int64(0))}
	w := workerByName(t, nodefailure.Assess(c.snap()), "c")
	if w.Coverage != nodefailure.NotCovered || !strings.Contains(w.Reason, "no MachineHealthCheck selects a Machine") {
		t.Errorf("c: %+v", w)
	}
}

func TestAMachineHealthCheckThatSelectsMachinesOrDoesNotSayHowManyLeavesTheWorkerNotKnown(t *testing.T) {
	for name, expected := range map[string]any{"three machines": int64(3), "no count in its status": nil} {
		c := base()
		c.nhc = []snapshot.Object{nhc("blue-nhc", "Enabled", M{"matchLabels": M{"pool": "blue"}})}
		c.mhc = []snapshot.Object{mhc(expected)}
		if w := workerByName(t, nodefailure.Assess(c.snap()), "c"); w.Coverage != nodefailure.NotKnown {
			t.Errorf("%s: %+v", name, w)
		}
	}
}

func TestOneMachineHealthCheckThatSelectsMachinesDecidesEvenWhenAnotherSelectsNone(t *testing.T) {
	c := base()
	c.mhc = []snapshot.Object{mhc(int64(0)), mhc(int64(2))}
	c.mhc[1]["metadata"].(M)["name"] = "n"
	if w := workerByName(t, nodefailure.Assess(c.snap()), "c"); w.Coverage != nodefailure.NotKnown {
		t.Errorf("c: %+v", w)
	}
}
