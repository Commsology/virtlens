package health

import (
	"fmt"
	"strings"
	"time"

	"github.com/neil1taylor/virtlens/internal/certcheck"
)

func init() {
	register(Check{
		ID: "CT001", Title: "Certificate close to expiry", Kind: KindPlatform,
		Run:        checkCT001,
		What:       "Reads when each certificate expires. For cert-manager it reads status.notAfter, status.renewalTime and spec.renewal.policy of each Certificate. For each node's kubelet it reads the metrics kubelet_certificate_manager_client_ttl_seconds and kubelet_certificate_manager_server_ttl_seconds, and for the API server's client certificates it reads apiserver_client_certificate_expiration_seconds. A cert-manager Certificate with no renewal scheduled, with renewal disabled, or with renewal more than an hour overdue is a warning when under 30 days are left, and an error when under 7 days are left or it has expired. A Certificate whose renewal is scheduled and on time raises nothing. The kubelet and API server client certificates are renewed by the platform, so they raise an information finding only, when under 3 days are left or the certificate has expired. There is one finding per certificate.",
		Severities: []Severity{SevError, SevWarning, SevInfo},
		Unknown:    "A certificate whose date cannot be read is not judged. This happens when cert-manager has not issued it (no status.notAfter), when the date is not a valid time, when you may not list Certificates, when Prometheus holds no figure for a node, or when you may not list nodes. The result then carries a notice that names the certificates and gives the reason. On every cluster a standing notice also says that the API server serving certificate, the ingress default certificate and KubeVirt's own certificates are not checked, because their expiry is held in Secrets, which VirtLens does not read.",
		Fix:        "For a cert-manager Certificate, describe the Certificate and its issuer to find why it is not renewed. For a kubelet certificate, list the pending CertificateSigningRequests and read the kubelet log on the node. For the API server client certificates, read the API server log and check the cluster's certificate rotation.",
	})
}

const ct001Impact = "API, console or VM access fails at expiry."

// StandingCT001Notice is given on every run, on every cluster: the certificates whose expiry is held only in
// Secrets are never read, so the check cannot say whether they are close to expiry, and a cluster must not be
// able to show no findings and no notices because of it. The table lists them as Not known.
const StandingCT001Notice = "CT001 (certificate expiry) did not read the API server serving certificate, the ingress default certificate and KubeVirt's own certificates: their expiry is held in Secrets, which VirtLens does not read, so it cannot tell whether any is close to expiry."

// checkCT001 judges every certificate certcheck lists, so the Health view and the certificates table give one
// answer. A certificate whose date could not be read is a notice, with the reason, and never a pass. The
// certificates whose expiry is only in a Secret are left out of the notice: VirtLens never reads those, which is
// a fact about VirtLens and is in the table as Not known on every cluster, not something this run failed to do.
func checkCT001(in Input) (out Output) {
	type group struct {
		why   string
		names []string
	}
	var groups []*group
	count := 0
	for _, c := range certcheck.Assess(in.Snap) {
		switch c.Level {
		case certcheck.Warning, certcheck.Error, certcheck.Info:
			out.Findings = append(out.Findings, certFinding(in, c))
		case certcheck.Unknown:
			if strings.HasPrefix(c.Reason, certcheck.SecretReason) {
				continue
			}
			count++
			name := c.Name
			if c.Namespace != "" {
				name = c.Namespace + "/" + name
			}
			var g *group
			for _, have := range groups {
				if have.why == c.Reason {
					g = have
				}
			}
			if g == nil {
				g = &group{why: c.Reason}
				groups = append(groups, g)
			}
			g.names = append(g.names, name)
		}
	}
	out.Notices = append(out.Notices, StandingCT001Notice)
	if count > 0 {
		parts := make([]string, len(groups))
		for i, g := range groups {
			parts[i] = fmt.Sprintf("%s (%s)", g.why, listNames(g.names))
		}
		out.Notices = append(out.Notices, fmt.Sprintf("CT001 (certificate expiry) could not tell for %s: %s.", plural(count, "certificate", "certificates"), strings.Join(parts, "; ")))
	}
	return out
}

func listNames(names []string) string {
	if len(names) > 3 {
		return strings.Join(names[:3], ", ") + fmt.Sprintf(" and %d more", len(names)-3)
	}
	return strings.Join(names, ", ")
}

func certFinding(in Input, c certcheck.Cert) Finding {
	sev := SevWarning
	switch c.Level {
	case certcheck.Error:
		sev = SevError
	case certcheck.Info:
		sev = SevInfo
	}
	name := c.Name
	if c.Namespace != "" {
		name = c.Namespace + "/" + name
	}
	subject := c.Kind + " " + name
	if strings.HasPrefix(name, c.Kind) {
		subject = name // a kubelet's row is already named "Kubelet client certificate, node-1"
	}
	msg := fmt.Sprintf("%s %s.", subject, expiry(in, c))
	if c.Reason != "" {
		msg += " " + c.Reason
	}
	return Finding{CheckID: "CT001", Severity: sev, Kind: KindPlatform, Object: ObjectRef{Kind: "Certificate", Namespace: c.Namespace, Name: c.Name},
		Message: msg, Impact: ct001Impact, Fix: ct001Fix(c), DocURL: docURL("CT001")}
}

func expiry(in Input, c certcheck.Cert) string {
	when := ""
	if c.HasNotAfter {
		when = " (" + c.NotAfter.UTC().Format(time.RFC3339) + ")"
	}
	switch {
	case c.Status == certcheck.StatusExpired && c.HasNotAfter:
		return "has expired " + elapsed(in.Snap.TakenAt.Sub(c.NotAfter)) + " ago" + when
	case c.Status == certcheck.StatusExpired:
		return "has expired"
	case c.Estimate:
		return "is shown at an estimated " + plural(int(c.DaysLeft), "day", "days") + " left"
	case c.DaysLeft < 1:
		return "expires in less than a day" + when
	}
	return "expires in " + plural(int(c.DaysLeft), "day", "days") + when
}

func elapsed(d time.Duration) string {
	if d < 24*time.Hour {
		return "less than a day"
	}
	return plural(int(d/(24*time.Hour)), "day", "days")
}

func ct001Fix(c certcheck.Cert) string {
	switch c.Kind {
	case certcheck.KindCertManager:
		return "Describe the Certificate and its issuer for the reason it is not renewed; cert-manager renews a certificate by itself once its issuer can sign. VirtLens reads the dates from the Certificate's status, never from the Secret that holds the certificate."
	case certcheck.KindAPIServerClient:
		return "The metric does not say whose certificate it is. The API server's own log and the cluster's certificate rotation show which client is behind; the page linked explains how rotation works."
	}
	return "The kubelet asks for a new certificate by itself. List the pending CertificateSigningRequests (oc get csr) and read the kubelet's log on the node; a request nobody approved is the usual cause."
}
