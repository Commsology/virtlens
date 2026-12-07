package access

import (
	"fmt"
	"net"
	"strconv"
	"strings"
)

// AllowedHosts is the list of API addresses (host and port) a plain --login server signs people in to. A nil
// list restricts nothing. It exists because a sign-in page that connects to any address a person types lets that
// person make the VirtLens server connect to hosts it can reach and they cannot.
type AllowedHosts struct{ set map[string]bool }

// ParseAllowedHosts reads the --allowed-api-hosts value: host or host:port entries separated by commas. An
// entry with no port means port 443. Schemes, paths, wildcards and empty entries are refused.
func ParseAllowedHosts(list string) (*AllowedHosts, error) {
	out := &AllowedHosts{set: map[string]bool{}}
	for _, entry := range strings.Split(list, ",") {
		entry = strings.TrimSpace(entry)
		key, ok := hostKey(entry)
		if !ok {
			return nil, fmt.Errorf("--allowed-api-hosts: %q is not a host or host:port (for example api.east.example.com:6443)", entry)
		}
		out.set[key] = true
	}
	return out, nil
}

// Allows says whether the address, as host:port or host (port 443), is on the list. A nil list allows everything.
func (a *AllowedHosts) Allows(hostport string) bool {
	if a == nil {
		return true
	}
	key, ok := hostKey(hostport)
	return ok && a.set[key]
}

// hostKey is the canonical form of a host[:port]: lower case, with port 443 when none is given.
func hostKey(s string) (string, bool) {
	if s == "" || strings.ContainsAny(s, "/*@ \t?#\\") {
		return "", false
	}
	host, port := s, "443"
	if strings.HasPrefix(s, "[") || strings.Count(s, ":") == 1 {
		h, p, err := net.SplitHostPort(s)
		if err != nil {
			return "", false
		}
		host, port = h, p
	} else if strings.Contains(s, ":") {
		return "", false // an IPv6 address needs its brackets to take a port
	}
	if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 || host == "" {
		return "", false
	}
	return net.JoinHostPort(strings.ToLower(host), port), true
}
