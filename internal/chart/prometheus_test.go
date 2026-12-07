package chart_test

import (
	"strings"
	"testing"
)

// The monitoring service's certificate is signed by the cluster's service CA,
// not by the CA that signs the API server, so the back end needs that CA to
// verify the Thanos querier it sends the user's token to. OpenShift publishes it
// in every namespace as the ConfigMap openshift-service-ca.crt.
func TestTheBackEndTrustsTheMonitoringServiceThroughTheServiceCAConfigMap(t *testing.T) {
	for name := range valueSets {
		d := one(t, render(t, name), "Deployment")
		found := false
		for _, v := range list(get(d, "spec", "template", "spec", "volumes")) {
			if str(get(v, "configMap", "name")) == "openshift-service-ca.crt" {
				found = true
			}
		}
		if !found || !strings.Contains(argsOf(t, render(t, name), "virtlens"), "--prometheus-ca-file=/etc/virtlens/service-ca/service-ca.crt") {
			t.Errorf("%s: the back end does not read the service CA from openshift-service-ca.crt", name)
		}
	}
}
