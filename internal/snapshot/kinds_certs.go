package snapshot

// ResCertificates is the id of cert-manager's Certificate kind, which the certificates table and
// the CT001 check read. cert-manager keeps a certificate's dates in the object's status, so they are
// read without reading the Secret that holds the certificate and its key. No Secret is a registered
// kind, and none ever may be (spec D23).
const ResCertificates = "certificates.cert-manager.io"

// Like every registered kind, it is part of the full-read check: a user who may not list it reads a
// snapshot of their own. A cluster without cert-manager does not serve it, which makes it missing.
//
// Field names are cited from cert-manager's API types (pkg/apis/certmanager/v1, CertificateSpec and
// CertificateStatus), not seen on a cluster.
func init() {
	Register(Kind{Group: "cert-manager.io", Version: "v1", Resource: "certificates", Namespaced: true, Project: projectCertificate})
}

// projectCertificate keeps the name, the issuer it names, the dates and renewal settings, and the code
// of each condition. It drops what names the certificate's hosts, subject and addresses, the names of the
// Secrets that hold its key, labels, annotations and the free text of a condition.
func projectCertificate(o Object) Object {
	out := map[string]any{}
	keepMeta(out, o, "name", "namespace", "creationTimestamp")
	for _, k := range []string{"name", "kind", "group"} {
		keep(out, o, "spec", "issuerRef", k)
	}
	for _, k := range []string{"duration", "renewBefore"} {
		keep(out, o, "spec", k)
	}
	// cert-manager 1.21 and later: renewal.policy, Disabled or RenewBefore. Its renewal windows are not read.
	keep(out, o, "spec", "renewal", "policy")
	for _, k := range []string{"notBefore", "notAfter", "renewalTime"} {
		keep(out, o, "status", k)
	}
	if c := conditionList(o.List("status", "conditions"), "type", "status", "reason"); c != nil {
		setPath(out, c, "status", "conditions")
	}
	return Object(out)
}
