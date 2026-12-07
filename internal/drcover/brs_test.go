package drcover_test

import (
	"testing"

	"github.com/neil1taylor/virtlens/internal/drcover"
)

func TestIBMCloudBackupAndRecoveryIsFoundByTheNamespacesOfItsConnectorAndAgentAndNeverYieldsACoverage(t *testing.T) {
	for name, ns := range map[string]string{"the connector": "ibm-brs-data-source-connector", "the agent": "brs-backup-agent-0a1b2c3d"} {
		w := newWorld(vm("prod", "web", "")).add(idPods, podIn(ns, "p-0"), podIn("prod", "other"))
		a := w.assess(t)
		if a.BRS.State != drcover.ProdFound || len(a.BRS.Found) != 1 || a.BRS.Found[0] != ns {
			t.Errorf("%s: %+v", name, a.BRS)
		}
		has(t, "why", a.BRS.Why, "IBM", "not visible from the cluster")
		if got := w.of(t, "prod", "web").BRS; got != drcover.BRSNotVisible {
			t.Errorf("%s: VM %q", name, got)
		}
	}
}

func TestWithNoSuchPodTheComponentIsNotFoundAndTheAnswerSaysWhereItLooked(t *testing.T) {
	w := newWorld(vm("prod", "web", "")).add(idPods, podIn("prod", "other"))
	a := w.assess(t)
	if a.BRS.State != drcover.ProdNotInstalled {
		t.Errorf("%+v", a.BRS)
	}
	has(t, "why", a.BRS.Why, "ibm-brs-data-source-connector", "brs-backup-agent-")
	if got := w.of(t, "prod", "web").BRS; got != drcover.BRSNotFound {
		t.Errorf("VM %q", got)
	}
}

func TestPodsThatCannotBeReadOrBelongToALimitedUserLeaveItNotKnown(t *testing.T) {
	for name, edit := range map[string]func(*world){
		"never captured": func(w *world) { w.unread = []string{idPods} },
		"refused":        func(w *world) { refuse(w, idPods) },
		"limited":        func(w *world) { w.scope.FullRead, w.scope.Namespaces = false, []string{"prod"} },
	} {
		w := newWorld(vm("prod", "web", "")).add(idPods, podIn("prod", "other"))
		edit(w)
		if a := w.assess(t); a.BRS.State != drcover.ProdNotKnown || a.BRS.Why == "" {
			t.Errorf("%s: %+v", name, a.BRS)
		}
		if got := w.of(t, "prod", "web").BRS; got != drcover.BRSUnknown {
			t.Errorf("%s: VM %q", name, got)
		}
	}
}

func TestALimitedUserWhoSeesAComponentInTheirOwnNamespaceKnowsItIsThere(t *testing.T) {
	w := newWorld(vm("prod", "web", "")).add(idPods, podIn("brs-backup-agent-x", "p"))
	w.scope.FullRead, w.scope.Namespaces = false, []string{"prod", "brs-backup-agent-x"}
	if a := w.assess(t); a.BRS.State != drcover.ProdFound {
		t.Errorf("%+v", a.BRS)
	}
}

func TestOADPIsTheBackupCoverageReportsAnswer(t *testing.T) {
	w := newWorld(vm("prod", "web", "")).add(idDPA, `{"metadata":{"namespace":"openshift-adp","name":"d"}}`)
	r := w.of(t, "prod", "web")
	if r.OADP.Coverage != "No recent backup VirtLens can see" {
		t.Errorf("%q", r.OADP.Coverage)
	}
}

func TestOnlyTheNamesIBMsInstallUsesAreComponents(t *testing.T) {
	w := newWorld(vm("prod", "web", "")).add(idPods, podIn("brs-other", "p"), podIn("brs-backup-agent-", "p"), podIn("ibm-brs", "p"))
	if a := w.assess(t); a.BRS.State != drcover.ProdNotInstalled {
		t.Errorf("%+v", a.BRS)
	}
}
