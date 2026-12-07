package metrics

import (
	"math"
	"strconv"
	"strings"
	"time"
)

// PersistentStorageDocs is Red Hat's page on giving the platform Prometheus a
// persistent volume claim, which is what lets its history survive a restart.
// Checked on 21 November 2026 (HTTP 200, the section exists and shows a
// volumeClaimTemplate).
const PersistentStorageDocs = "https://docs.redhat.com/en/documentation/monitoring_stack_for_red_hat_openshift/5.0/html/configuring_core_platform_monitoring/storing-and-recording-data#configuring-a-persistent-volume-claim_storing-and-recording-data"

// Need is one report that needs a number of days of history.
type Need struct {
	Days int
	For  string
}

// ShortHistory says how much history Prometheus holds against what each report
// needs, in one sentence. The caller adds what the monitoring configuration shows
// (Snapshot.HistoryAdvice), which this package cannot read.
func ShortHistory(held time.Duration, unmet ...Need) string {
	parts := make([]string, len(unmet))
	for i, n := range unmet {
		parts[i] = "the " + strconv.Itoa(n.Days) + " needed for " + n.For
	}
	return "Prometheus keeps " + FormatDays(held) + " days of data, fewer than " + strings.Join(parts, " and ") + "."
}

// FormatDays writes a duration as days with at most one decimal: 7, 2.5.
func FormatDays(d time.Duration) string {
	v := math.Round(d.Hours()/24*10) / 10
	return strconv.FormatFloat(v, 'f', -1, 64)
}
