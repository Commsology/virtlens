package demo

import (
	"fmt"
	"time"
)

// certificates adds what cert-manager keeps on the demo cluster, the rotation settings of KubeVirt's own
// certificates, and (in prometheus) the kubelet and API server figures. It draws no random numbers. The days
// are from the moment the inventory was taken:
//
//	prod/web-tls     62 days left, renewal in 32 days                      Valid
//	prod/api-tls     18 days left, renewal in 6 days                       Renewal scheduled
//	data/reports-tls 12 days left, renewal was due 30 hours ago: Renewing  CT001 warning (overdue)
//	dev/legacy-tls   5 days left, renewal was due 3 days ago: Renewing     CT001 error (overdue)
//	edge/new-tls     not issued: Ready False, DoesNotExist                 Not known, and a CT001 notice
//
// and the kubelet client certificate of node-3 has 2 days left, the usual sign of a certificate signing
// request nobody approved (CT001 information: the platform rotates it); every other kubelet figure is 20 days or more. A renewal that is
// due is shown as Ready False with the reason Renewing, as cert-manager sets it.
func (g *gen) certificates() {
	at := func(d time.Duration) string { return base.Add(d).Format(time.RFC3339) }
	const day = 24 * time.Hour
	cert := func(ns, name, issuerKind, issuer string, notAfter, renewal *time.Duration, ready, reason string) {
		status := map[string]any{"conditions": []any{map[string]any{"type": "Ready", "status": ready, "reason": reason, "lastTransitionTime": at(-40 * day)}}}
		if notAfter != nil {
			status["notBefore"] = at(*notAfter - 90*day)
			status["notAfter"] = at(*notAfter)
		}
		if renewal != nil {
			status["renewalTime"] = at(*renewal)
		}
		g.add("cert-manager.io", "v1", "certificates", map[string]any{
			"metadata": map[string]any{"name": name, "namespace": ns, "creationTimestamp": at(-200 * day)},
			"spec":     map[string]any{"issuerRef": map[string]any{"name": issuer, "kind": issuerKind, "group": "cert-manager.io"}, "duration": "2160h0m0s", "renewBefore": "720h0m0s"},
			"status":   status,
		})
	}
	d := func(v time.Duration) *time.Duration { return &v }
	cert("prod", "web-tls", "ClusterIssuer", "letsencrypt-prod", d(62*day), d(32*day), "True", "Ready")
	cert("prod", "api-tls", "ClusterIssuer", "letsencrypt-prod", d(18*day), d(6*day), "True", "Ready")
	cert("data", "reports-tls", "Issuer", "internal-ca", d(12*day), d(-30*time.Hour), "False", "Renewing")
	cert("dev", "legacy-tls", "Issuer", "internal-ca", d(5*day), d(-3*day), "False", "Renewing")
	cert("edge", "new-tls", "Issuer", "internal-ca", nil, nil, "False", "DoesNotExist")

	// The rotation settings are the defaults HCO's CRD sets (kubevirt/hyperconverged-cluster-operator, api/v1).
	hco := g.find("hco.kubevirt.io", "hyperconvergeds", "openshift-cnv", "kubevirt-hyperconverged")
	sub(hco, "spec")["certConfig"] = map[string]any{
		"ca":     map[string]any{"duration": "48h0m0s", "renewBefore": "24h0m0s"},
		"server": map[string]any{"duration": "24h0m0s", "renewBefore": "12h0m0s"},
	}
}

// kubeletCertificates are the demo's seconds until each kubelet certificate expires.
func kubeletCertificates(kind string) [][]string {
	var rows [][]string
	for i := 1; i <= 6; i++ {
		days := 20 + i // 21 to 26 days: the platform renews at 70 to 90 percent of a certificate's life
		if kind == "client" && i == 3 {
			days = 2
		}
		rows = append(rows, []string{"node", fmt.Sprintf("node-%d", i), fmt.Sprint(days * 86400)})
	}
	return rows
}
