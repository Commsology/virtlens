package tables

import (
	"net/netip"
	"regexp"
	"strings"
	"time"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// timeCell is an RFC 3339 time as UTC to the second, or not known.
func timeCell(s string) Cell {
	if t, ok := parseTime(s); ok {
		return t.UTC().Format(time.RFC3339)
	}
	return nil
}

func parseTime(s string) (time.Time, bool) {
	t, err := time.Parse(time.RFC3339Nano, s)
	return t, err == nil
}

var (
	ipv4Port = regexp.MustCompile(`\b[0-9]{1,3}(?:\.[0-9]{1,3}){3}:[0-9]{1,5}\b`)
	ipv6Port = regexp.MustCompile(`\[[0-9A-Fa-f:.]+\]:[0-9]{1,5}`)
)

// redactMessage is redactAddresses for free text that can also carry a port:
// "10.1.2.3:8443" and "[fd00::5]:9000" are one address each.
func redactMessage(msg string) string {
	msg = ipv6Port.ReplaceAllStringFunc(msg, func(t string) string {
		host, _, _ := strings.Cut(strings.TrimPrefix(t, "["), "]")
		if _, err := netip.ParseAddr(host); err == nil {
			return "[address]"
		}
		return t
	})
	msg = ipv4Port.ReplaceAllStringFunc(msg, func(t string) string {
		host, _, _ := strings.Cut(t, ":")
		if _, err := netip.ParseAddr(host); err == nil {
			return "[address]"
		}
		return t
	})
	return redactAddresses(msg)
}

// messageCell is a message with its addresses replaced, or not known when empty.
func messageCell(msg string) Cell { return nilIfEmpty(redactMessage(msg)) }

// conditionText lists an object's conditions as type=status, in order.
func conditionText(o snapshot.Object) Cell {
	var parts []string
	for _, c := range o.List("status", "conditions") {
		if t := c.Str("type"); t != "" {
			parts = append(parts, t+"="+c.Str("status"))
		}
	}
	return nilIfEmpty(strings.Join(parts, ", "))
}

// vmsReadable says whether every VM of the cluster was read, so a count of the
// VMs that use something is a count and not a lower bound. When KubeVirt is not
// installed nothing uses anything, so the count is known to be 0.
func vmsReadable(s *snapshot.Snapshot) (known bool) {
	if s.IsMissing(snapshot.ResVMs) {
		return true
	}
	return s.Scope.FullRead && !s.Refused(snapshot.ResVMs)
}

// countCell is a count when the VMs were all read, else not known.
func countCell(known bool, n int) Cell {
	if !known {
		return nil
	}
	return int64(n)
}
