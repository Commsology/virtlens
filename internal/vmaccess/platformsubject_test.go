package vmaccess_test

import (
	"testing"

	"github.com/neil1taylor/virtlens/internal/vmaccess"
)

// A service account is the platform's only if its namespace is exactly one the platform creates. A customer can make
// a namespace called kube-x or openshift-x, and a service account there with broad rights is a finding.
func TestPlatformSubjectIsAServiceAccountOfAnExactPlatformNamespaceOnly(t *testing.T) {
	sa := func(ns string) vmaccess.Entry {
		return vmaccess.Entry{SubjectKind: "ServiceAccount", Subject: "robot", SubjectNamespace: ns}
	}
	for ns, want := range map[string]bool{
		"kube-x": false, "openshift-x": false, "ibm-vpc-file-foo": false, "default": false, "acme": false,
		"kube-system": true, "openshift-cnv": true, "openshift": true, "kubevirt": true, "ibm-system": true,
	} {
		if got := vmaccess.PlatformSubject(sa(ns)); got != want {
			t.Errorf("service account in %q: platform %v, want %v", ns, got, want)
		}
	}
}
