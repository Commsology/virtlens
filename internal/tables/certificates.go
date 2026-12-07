package tables

import (
	"time"

	"github.com/neil1taylor/virtlens/internal/certcheck"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// certificatesTable is "certificates" in data-model.md. Its rows are certcheck's, the same the CT001
// check judges, so the table and the Health view give one answer.
func certificatesTable() Table {
	return Table{
		ID:    "certificates",
		Title: "Certificates",
		About: "One row per certificate VirtLens can say something about: cert-manager Certificates, the kubelet certificates of each node, the client certificates shown to the API server, and platform certificates whose expiry VirtLens cannot read. It shows when each one expires and whether that is a problem.",
		Columns: []Column{
			{Key: "name", Search: SearchText, Label: "Name", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "The certificate: a cert-manager Certificate's name, or what the row is about (a kubelet's certificate and its node, the API server's client certificates, KubeVirt's own).",
				Source:  "For a cert-manager Certificate, metadata.name. For the other rows, a fixed text that names the certificate, with the node's name added for a kubelet certificate.",
				Unknown: "Never. Every row has a name."},
			{Key: "kind", Label: "Kind", Type: TypeString, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "What sort of certificate the row is.",
				Source:  "A fixed word for each sort of row: cert-manager Certificate, Kubelet client certificate, Kubelet serving certificate, API server client certificates, and three platform kinds whose expiry is not read.",
				Unknown: "Never. Every row is one of those kinds."},
			{Key: "namespace", Search: SearchText, Label: "Namespace", Type: TypeString, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "A cert-manager Certificate's namespace. Empty for the platform's certificates.",
				Source:  "cert-manager Certificate metadata.namespace.",
				Unknown: "Always for rows that are not a cert-manager Certificate."},
			{Key: "issuer", Label: "Issuer", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "The issuer a cert-manager Certificate names, as kind/name. Empty where VirtLens does not read one.",
				Source:  "cert-manager Certificate spec.issuerRef, as kind/name. The kind is Issuer when the Certificate gives none.",
				Unknown: "For every row that is not a cert-manager Certificate, and for a Certificate whose issuerRef has no name."},
			{Key: "notAfter", Label: "Not after", Type: TypeTime, Default: true, Filter: FilterNone, Sort: true,
				Help:    "When the certificate expires, in UTC. For a kubelet's certificate it is worked out from the seconds Prometheus says are left, at the time the metrics were read. Empty when VirtLens could not tell.",
				Source:  "For a cert-manager Certificate, status.notAfter. For a kubelet certificate, the time the metrics were read plus the seconds left that Prometheus gives (query templates m20-kubelet-client-cert and m21-kubelet-serving-cert, series kubelet_certificate_manager_client_ttl_seconds and kubelet_certificate_manager_server_ttl_seconds for the node).",
				Unknown: "When the date cannot be read: the certificate is not issued yet, status.notAfter is not a time, the metric has no series for the node, or the expiry is held only in a Secret, which VirtLens never reads. Always for the API server's client certificates, for which only an estimate of the days left exists."},
			{Key: "daysLeft", Label: "Days left", Type: TypeInt, Unit: "days", Default: true, Filter: FilterRange, Sort: true,
				Help:    "Whole days until it expires, rounded down; negative once it has. For the API server's client certificates it is an estimate (see the reason). Empty when VirtLens could not tell: never 0.",
				Source:  "The time to the expiry in whole days, rounded down. For a cert-manager Certificate, status.notAfter minus the time the snapshot was taken. For a kubelet certificate, the seconds left that Prometheus gives. For the API server's client certificates, the first percentile of apiserver_client_certificate_expiration_seconds (query template m22-apiserver-client-cert), which is an estimate.",
				Unknown: "When the date cannot be read, for the same reasons as Not after. The cell is never 0 for a missing figure."},
			{Key: "source", Label: "Source", Type: TypeString, Filter: FilterText, Sort: true,
				Help:    "Where the figure was read: a cert-manager Certificate's status, or a Prometheus metric. Never a Secret: VirtLens does not read them.",
				Source:  "A fixed text for each sort of row: the cert-manager Certificate status, the name of the Prometheus metric, or the words that say the expiry is held in Secrets that are not read.",
				Unknown: "Never. Every row says where its figure is read, or that it is not read."},
			{Key: "autoRenews", Label: "Renews itself", Type: TypeBadge, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "Yes when cert-manager has a renewal scheduled (and the policy does not disable it), or the kubelet or KubeVirt renews its own certificate. No when cert-manager has none. Not known when VirtLens cannot tell.",
				Source:  "For a cert-manager Certificate, a rule: Yes when status.renewalTime is a valid time and spec.renewal.policy is not Disabled, and No otherwise; Not known when it has not been issued, or its notAfter cannot be read. Kubelet certificates and KubeVirt's own certificates are fixed as Yes, because the platform renews them. The other platform rows are fixed as Not known.",
				Unknown: "The cell is never empty. When VirtLens cannot tell, it shows the words Not known: the certificate has not been issued, its notAfter time cannot be read, or the row is a platform certificate whose renewal is not known."},
			{Key: "status", Label: "Status", Type: TypeBadge, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "A cert-manager certificate with no renewal due: Expires within 30 days when fewer than 30 days remain, Expires within 7 days when fewer than 7 remain, Expired at its expiry. One that cert-manager will renew by its renewal time is Renewal scheduled, not a problem; one past that time is judged by the rules for a certificate with no renewal due. A kubelet's or the API server's client certificate is renewed by the platform at 70 to 90 percent of its life and VirtLens does not read its lifetime, so it is only ever information: Expires within 3 days when fewer than 3 days remain, Expired at its end. The API server's figure is an estimate and its status says so. Not known when the date could not be read: that is never Valid.",
				Source:  "A judgement VirtLens makes from the days left, the renewal time and the renewal policy, with the thresholds named in the Help text. The Health view check CT001 uses the same judgement.",
				Unknown: "The cell is never empty. When the expiry date cannot be read, it shows the words Not known."},
			{Key: "reason", Label: "Reason", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "Why the status is what it is when that is not obvious: why the date is not known, an overdue or disabled renewal, or that the figure is an estimate.",
				Source:  "A sentence VirtLens writes: why the date is not known, that a renewal is scheduled, overdue or disabled, or that the figure is an estimate.",
				Unknown: "When the status needs no explanation, for example a valid certificate with no renewal time to report."},
		},
		Rows: certificateRows,
		Note: certificatesNote,
	}
}

func certificatesNote(s *snapshot.Snapshot) string {
	note := "VirtLens does not read Secrets, because they hold private keys, so a certificate whose expiry is held only in one is shown as Not known."
	if !s.Scope.FullRead {
		note += " You see cert-manager Certificates in your own namespaces only, and the kubelet and API server figures need the right to read cluster-wide metrics."
	}
	return note
}

func certificateRows(s *snapshot.Snapshot) []Row {
	var rows []Row
	for _, c := range certcheck.Assess(s) {
		cells := map[string]Cell{
			"name": c.Name, "kind": c.Kind, "namespace": nilIfEmpty(c.Namespace), "issuer": nilIfEmpty(c.Issuer),
			"notAfter": nil, "daysLeft": nil, "source": nilIfEmpty(c.Source), "autoRenews": nilIfEmpty(c.AutoRenews),
			"status": c.Status, "reason": nilIfEmpty(c.Reason),
		}
		if c.HasNotAfter {
			cells["notAfter"] = c.NotAfter.UTC().Format(time.RFC3339)
		}
		if c.HasDays {
			cells["daysLeft"] = c.DaysLeft
		}
		rows = append(rows, Row{ID: c.ID, Cells: cells})
	}
	return rows
}
