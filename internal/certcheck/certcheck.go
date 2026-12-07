// Package certcheck works out, for every certificate VirtLens can say something about, when it
// expires and whether that is a problem. The certificates table and the CT001 check both call
// Assess, so the Health view and the table cannot give two answers.
//
// VirtLens never reads a Secret (spec D23): reading one would give it private keys. Every date
// here comes from an object that carries one without a key (a cert-manager Certificate's status)
// or from a metric Prometheus holds. A certificate whose date lives only in a Secret is listed as
// Not known with that reason; it is never judged fine for want of a date.
package certcheck

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// Level is what a certificate's expiry makes of it.
type Level int

// The levels, as the health check turns them into findings.
const (
	// OK: judged, and no finding.
	OK Level = iota
	Warning
	Error
	// Info: close to its end, but only information: the platform rotates it.
	Info
	// Unknown: the expiry could not be read, and the reason says why.
	Unknown
)

// The thresholds. A certificate cert-manager has no renewal scheduled for is judged at the ticket's
// 30 and 7 days. The kubelet's and the API server's client certificates are rotated by the platform,
// at 70 to 90 percent of their life, and VirtLens does not read their lifetime, so how close one is to its
// end says little: they are information at most, never a warning or an error, below PlatformInfoWithin. That
// is 3 days, the most a 30-day certificate can have left when it is rotated at 90 percent of its life.
const (
	WarnWithin         = 30 * 24 * time.Hour
	ErrorWithin        = 7 * 24 * time.Hour
	PlatformInfoWithin = 3 * 24 * time.Hour
)

const platformReason = "The platform renews it at 70 to 90 percent of its life and its lifetime is not read, so being close to its end is information, not a warning."

// RenewalGrace is how long after its renewal time a certificate may still be renewed without it
// being overdue. cert-manager starts renewing at the renewal time and takes a moment to finish; after a
// failed issuance it waits an hour before the first retry (cert-manager's CertificateStatus.LastFailureTime
// says one hour times two to the power of the failed attempts less one), so a certificate still not
// renewed an hour on has failed at least once.
const RenewalGrace = time.Hour

// Statuses, the words of the table's badge.
const (
	StatusValid     = "Valid"
	StatusScheduled = "Renewal scheduled"
	StatusExpired   = "Expired"
	StatusUnknown   = "Not known"
)

// Kinds of row.
const (
	KindCertManager     = "cert-manager Certificate"
	KindKubeletClient   = "Kubelet client certificate"
	KindKubeletServing  = "Kubelet serving certificate"
	KindAPIServerClient = "API server client certificates"
)

// SecretReason is said of every certificate whose expiry is held only in a Secret.
const SecretReason = "Not read: expiry is held in Secrets, which VirtLens does not read, so VirtLens cannot tell whether it is close to expiry."

// Cert is one row.
type Cert struct {
	// ID is stable between refreshes.
	ID                    string
	Name, Kind, Namespace string
	Issuer                string
	Source                string
	NotAfter              time.Time // UTC
	HasNotAfter           bool
	DaysLeft              int64 // whole days, rounded down; negative once expired
	HasDays               bool
	Estimate              bool   // DaysLeft is read from a percentile, not from a date
	AutoRenews            string // Yes, No or Not known
	Level                 Level
	Status                string
	Reason                string
}

// Assess lists the certificates in the snapshot's view, platform ones first, then the kubelets' by node,
// then cert-manager's by namespace and name.
func Assess(s *snapshot.Snapshot) []Cert {
	if s == nil {
		return nil
	}
	var out []Cert
	out = append(out, secretHeld(s)...)
	out = append(out, apiServerClient(s))
	out = append(out, kubelets(s)...)
	out = append(out, certManager(s)...)
	return out
}

func unknown(c Cert, why string) Cert {
	c.Level, c.Status, c.Reason = Unknown, StatusUnknown, why
	return c
}

func days(d time.Duration) int64 { return int64(math.Floor(d.Hours() / 24)) }

// judge sets the level and status of a certificate with this much life left, at the two thresholds.
func judge(c Cert, left, warn, errAt time.Duration) Cert {
	c.HasDays, c.DaysLeft = true, days(left)
	switch {
	case left <= 0:
		c.Level, c.Status = Error, StatusExpired
	case left < errAt:
		c.Level, c.Status = Error, "Expires within "+within(errAt)
	case left < warn:
		c.Level, c.Status = Warning, "Expires within "+within(warn)
	default:
		c.Level, c.Status = OK, StatusValid
	}
	return c
}

// judgePlatform sets the level and status of a platform-rotated certificate: information below
// PlatformInfoWithin, and never worse.
func judgePlatform(c Cert, left time.Duration) Cert {
	c.HasDays, c.DaysLeft = true, days(left)
	switch {
	case left <= 0:
		c.Level, c.Status, c.Reason = Info, StatusExpired, platformReason
	case left < PlatformInfoWithin:
		c.Level, c.Status, c.Reason = Info, "Expires within "+within(PlatformInfoWithin), platformReason
	default:
		c.Level, c.Status = OK, StatusValid
	}
	return c
}

func within(d time.Duration) string {
	n := int(d / (24 * time.Hour))
	if n == 1 {
		return "1 day"
	}
	return fmt.Sprintf("%d days", n)
}

// secretHeld are the certificates VirtLens knows exist but whose expiry is in a Secret.
func secretHeld(s *snapshot.Snapshot) []Cert {
	kv := unknown(Cert{ID: "kubevirt", Name: "KubeVirt's own certificates", Kind: "KubeVirt certificates", Source: "Secrets in openshift-cnv (not read)", AutoRenews: "Yes"},
		SecretReason+" KubeVirt renews them itself."+rotation(s))
	return []Cert{
		unknown(Cert{ID: "apiserver-serving", Name: "API server serving certificate", Kind: "API server serving certificate", Source: "Secrets (not read)", AutoRenews: "Not known"}, SecretReason),
		unknown(Cert{ID: "ingress-default", Name: "Ingress default certificate", Kind: "Ingress default certificate", Source: "Secret (not read)", AutoRenews: "Not known"}, SecretReason),
		kv,
	}
}

// rotation quotes the HyperConverged object's rotation settings, when it has them.
func rotation(s *snapshot.Snapshot) string {
	for _, h := range s.Of(snapshot.ResHyperConverged) {
		var parts []string
		for _, who := range []string{"ca", "server"} {
			// v1beta1, the version VirtLens reads, has them at spec.certConfig; v1 has them at spec.security.certConfig.
			d, r := h.Str("spec", "certConfig", who, "duration"), h.Str("spec", "certConfig", who, "renewBefore")
			if d == "" || r == "" {
				d, r = h.Str("spec", "security", "certConfig", who, "duration"), h.Str("spec", "security", "certConfig", who, "renewBefore")
			}
			if d != "" && r != "" {
				parts = append(parts, fmt.Sprintf("%s certificates last %s and are renewed %s before they expire", who, d, r))
			}
		}
		if len(parts) > 0 {
			return " The HyperConverged object sets: " + strings.Join(parts, "; ") + "."
		}
	}
	return ""
}

func apiServerClient(s *snapshot.Snapshot) Cert {
	c := Cert{ID: "apiserver-client", Name: "Client certificates shown to the API server", Kind: KindAPIServerClient, Estimate: true,
		Source: "Prometheus apiserver_client_certificate_expiration_seconds", AutoRenews: "Not known"}
	const id = "m22-apiserver-client-cert"
	ttl, ok := s.Metrics.APIServerClientCertTTL()
	if !ok {
		return unknown(c, notFigure(s, id, "Prometheus holds no apiserver_client_certificate_expiration_seconds"))
	}
	c = judgePlatform(c, secondsOf(ttl))
	c.Status += " (estimate)"
	c.Reason = strings.TrimSpace(c.Reason + " An estimate: the first percentile of the remaining life of the client certificates shown to the API server in the last five minutes, interpolated by Prometheus from a histogram. It does not say whose certificate it is.")
	return c
}

func kubelets(s *snapshot.Snapshot) []Cert {
	if s.Refused(snapshot.ResNodes) {
		return []Cert{unknown(Cert{ID: "kubelet", Name: "Kubelet certificates", Kind: KindKubeletClient, Source: "Prometheus kubelet_certificate_manager_*_ttl_seconds", AutoRenews: "Yes"},
			s.NotListedBecause(snapshot.ResNodes, "you may not list nodes")+", so the kubelets' certificates cannot be matched to them")}
	}
	var out []Cert
	for _, n := range s.Nodes() {
		node := n.Str("metadata", "name")
		for _, k := range []struct{ id, label, query, metric string }{
			{"kubelet-client", KindKubeletClient, "m20-kubelet-client-cert", "kubelet_certificate_manager_client_ttl_seconds"},
			{"kubelet-serving", KindKubeletServing, "m21-kubelet-serving-cert", "kubelet_certificate_manager_server_ttl_seconds"},
		} {
			c := Cert{ID: k.id + "/" + node, Name: k.label + ", " + node, Kind: k.label, Source: "Prometheus " + k.metric, AutoRenews: "Yes"}
			var ttl float64
			var ok bool
			if k.id == "kubelet-client" {
				ttl, ok = s.Metrics.KubeletClientCertTTL(node)
			} else {
				ttl, ok = s.Metrics.KubeletServingCertTTL(node)
			}
			if !ok {
				out = append(out, unknown(c, notFigure(s, k.query, "Prometheus holds no "+k.metric+" for this node")))
				continue
			}
			left := secondsOf(ttl)
			c = judgePlatform(c, left)
			c.NotAfter, c.HasNotAfter = s.Metrics.TakenAt.Add(left).UTC(), !s.Metrics.TakenAt.IsZero()
			out = append(out, c)
		}
	}
	return out
}

func secondsOf(v float64) time.Duration { return time.Duration(v * float64(time.Second)) }

// notFigure is the reason a metric figure is not known: the sample's, or Prometheus's.
func notFigure(s *snapshot.Snapshot, id, holds string) string {
	if why := s.Metrics.WhyNotRead(id); why != "" {
		return why
	}
	return holds
}

func certManager(s *snapshot.Snapshot) []Cert {
	base := Cert{ID: "cert-manager", Name: "cert-manager Certificates", Kind: KindCertManager, Source: "cert-manager Certificate objects", AutoRenews: "Not known"}
	switch {
	case s.IsMissing(snapshot.ResCertificates):
		return nil
	case s.Refused(snapshot.ResCertificates):
		return []Cert{unknown(base, s.NotListedBecause(snapshot.ResCertificates, "you may not list cert-manager Certificates"))}
	case s.IsUnread(snapshot.ResCertificates):
		return []Cert{unknown(base, "this inventory was captured before VirtLens read cert-manager Certificates, so it does not say whether there are any")}
	}
	var out []Cert
	for _, o := range s.Of(snapshot.ResCertificates) {
		out = append(out, oneCertificate(s.TakenAt, o))
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func oneCertificate(now time.Time, o snapshot.Object) Cert {
	ns, name := o.Str("metadata", "namespace"), o.Str("metadata", "name")
	c := Cert{ID: "cert-manager/" + ns + "/" + name, Name: name, Namespace: ns, Kind: KindCertManager, Source: "cert-manager Certificate status", AutoRenews: "Not known"}
	if n := o.Str("spec", "issuerRef", "name"); n != "" {
		kind := o.Str("spec", "issuerRef", "kind")
		if kind == "" {
			kind = "Issuer" // cert-manager's default
		}
		c.Issuer = kind + "/" + n
	}
	raw := o.Str("status", "notAfter")
	if raw == "" {
		why := "cert-manager has not issued it yet (status.notAfter is not set)"
		for _, cond := range o.List("status", "conditions") {
			if cond.Str("type") == "Ready" && cond.Str("reason") != "" {
				why += "; its Ready condition says " + cond.Str("reason")
			}
		}
		return unknown(c, why)
	}
	notAfter, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return unknown(c, fmt.Sprintf("its status.notAfter (%q) is not a time", raw))
	}
	c.NotAfter, c.HasNotAfter = notAfter.UTC(), true
	left := notAfter.Sub(now)
	disabled := o.Str("spec", "renewal", "policy") == "Disabled"
	renewal, renewalErr := time.Parse(time.RFC3339, o.Str("status", "renewalTime"))
	scheduled := o.Str("status", "renewalTime") != "" && renewalErr == nil && !disabled
	c.AutoRenews = "No"
	if scheduled {
		c.AutoRenews = "Yes"
	}
	c = judge(c, left, WarnWithin, ErrorWithin)
	switch {
	case c.Status == StatusExpired:
	case scheduled && now.Before(renewal.Add(RenewalGrace)):
		c.Level = OK
		if left < WarnWithin {
			c.Status = StatusScheduled
		} else {
			c.Status = StatusValid
		}
		c.Reason = "cert-manager will renew it at " + renewal.UTC().Format(time.RFC3339) + "."
		if !now.Before(renewal) {
			c.Reason = "cert-manager is renewing it: its renewal time was " + renewal.UTC().Format(time.RFC3339) + "."
		}
	case scheduled:
		if c.Level != OK {
			c.Reason = "Its renewal is overdue: cert-manager was to renew it at " + renewal.UTC().Format(time.RFC3339) + "."
		}
	case disabled:
		if c.Level != OK {
			c.Reason = "Its renewal is disabled (spec.renewal.policy is Disabled)."
		}
	default:
		if c.Level != OK {
			c.Reason = "cert-manager has no renewal scheduled for it."
		}
	}
	return c
}
