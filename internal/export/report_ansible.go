package export

import (
	"fmt"
	"io"
	"net/netip"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/neil1taylor/virtlens/internal/tables"
)

// Group names the inventory itself defines. A name taken from the cluster never
// gets one of them.
const (
	groupNoAddress = "virtlens_address_not_known"
	groupNoOS      = "os_not_known"
)

var (
	notAliasChar = regexp.MustCompile(`[^A-Za-z0-9._-]`)
	notGroupChar = regexp.MustCompile(`[^a-z0-9]+`)
)

// quote is s as a YAML double-quoted scalar. Backslash, quote, every control and
// every character that is not printable is escaped, so the text can neither end
// the string nor start a line.
func quote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range strings.ToValidUTF8(s, "\uFFFD") {
		switch {
		case r == '\\' || r == '"':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case unicode.IsPrint(r):
			b.WriteRune(r)
		case r <= 0xFF:
			fmt.Fprintf(&b, `\x%02X`, r)
		case r <= 0xFFFF:
			fmt.Fprintf(&b, `\u%04X`, r)
		default:
			fmt.Fprintf(&b, `\U%08X`, r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// unsafeText is a string taken from the cluster. Ansible treats a variable that holds
// {{ ... }} as a template and runs it when the variable is used, so such text is
// tagged !unsafe, which makes Ansible read it as plain text.
func unsafeText(s string) string { return "!unsafe " + quote(s) }

func textOrNull(c tables.Cell) string {
	if s, ok := c.(string); ok {
		return unsafeText(s)
	}
	return "null"
}

func numberOrNull(c tables.Cell) string {
	if n, ok := c.(int64); ok {
		return strconv.FormatInt(n, 10)
	}
	return "null"
}

// alias is the host name the inventory gives a VM: its name and namespace with
// every character a host name should not hold replaced. The real name is kept in a variable.
func alias(name, ns string) string {
	a := notAliasChar.ReplaceAllString(name+"."+ns, "_")
	if a == "" || !isAlnum(a[0]) {
		a = "x" + a
	}
	return a
}

func isAlnum(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// freeName returns name, or name_2, name_3... the first not in used, and marks it used.
func freeName(name string, used map[string]bool) string {
	got := name
	for n := 2; used[got]; n++ {
		got = name + "_" + strconv.Itoa(n)
	}
	used[got] = true
	return got
}

// groupName names the group for a prefix and a raw value from the cluster: lower
// case letters, digits and underscores only.
func groupName(prefix, raw string) string {
	s := strings.Trim(notGroupChar.ReplaceAllString(strings.ToLower(raw), "_"), "_")
	if s == "" {
		s = "x"
	}
	return prefix + "_" + s
}

// groups maps raw values to unique group names, assigned in sorted order of raw
// value so the names are the same on every export of the same data.
type groups struct {
	used  map[string]bool
	names map[string]string // prefix+"\x00"+raw -> group name
	hosts map[string][]string
}

func newGroups() *groups {
	return &groups{used: map[string]bool{groupNoAddress: true, groupNoOS: true}, names: map[string]string{}, hosts: map[string][]string{}}
}

func (g *groups) assign(prefix string, raws []string) {
	sort.Strings(raws)
	for _, raw := range raws {
		key := prefix + "\x00" + raw
		if _, ok := g.names[key]; !ok {
			g.names[key] = freeName(groupName(prefix, raw), g.used)
		}
	}
}

func (g *groups) add(prefix, raw, host string) {
	name := g.names[prefix+"\x00"+raw]
	g.hosts[name] = append(g.hosts[name], host)
}

// WriteAnsible writes the chosen VMs as an Ansible YAML inventory: one host per
// VM, grouped by namespace, by label (key and value) and by guest OS. It holds
// only what the VMs table holds, as variables; nothing that grants access (no user
// name, password, key or token), and not the annotations, which can hold secrets.
// A VM with no address is in the group virtlens_address_not_known and has no
// ansible_host: an address is never made up. Every name from the cluster is a
// quoted, !unsafe scalar and every host and group name is reduced to safe characters.
func (r *Report) WriteAnsible(w io.Writer) error {
	b := &errw{w: w}
	b.puts("# VirtLens inventory: read-only, made from one snapshot of the cluster.\n")
	b.puts("# A host in the group virtlens_address_not_known has no address; Ansible would use the host\n")
	b.puts("# name, so run with --limit '!virtlens_address_not_known'.\n")
	b.f("# Hosts: %d. Issues: %d.\n", len(r.VMs), len(r.Issues))
	b.puts("all:\n  vars:\n")
	b.f("    virtlens_cluster: %s\n", unsafeText(r.Cluster.Name))
	b.f("    virtlens_cluster_uid: %s\n", orNull(r.Cluster.UID))
	b.f("    virtlens_exported_at: %s\n", quote(r.Info.At.UTC().Format(time.RFC3339)))
	b.f("    virtlens_scope: %s\n", unsafeText(scopeKind(r)))
	b.f("    virtlens_selection: %s\n", unsafeText(r.Selection.Describe()))
	if !readable(r.VMsState) {
		b.f("    virtlens_vms_not_known: %s\n", unsafeText(r.VMsState.Message))
	} else {
		b.f("    virtlens_vms_matched: %d\n", len(r.VMs))
		if r.NoVMMatched() {
			b.f("    virtlens_vms_note: %s\n", quote(NoVMMatchedMessage))
		}
	}
	if len(r.Issues) == 0 {
		b.puts("    virtlens_issues: []\n")
	} else {
		b.puts("    virtlens_issues:\n")
		for _, is := range r.Issues {
			b.f("      - %s\n", unsafeText(is.Where+": "+is.Problem+". "+is.Detail))
		}
	}

	// Aliases are given in the order of the rows, which is sorted by namespace and name.
	used := map[string]bool{}
	aliases := make([]string, len(r.VMs))
	var namespaces, oses, labelKeys []string
	for i, row := range r.VMs {
		aliases[i] = freeName(alias(str(row.Cells["name"]), str(row.Cells["namespace"])), used)
		namespaces = appendUnique(namespaces, str(row.Cells["namespace"]))
		if os := str(row.Cells["os"]); os != "" {
			oses = appendUnique(oses, os)
		}
		for k, v := range labelsOf(row.Cells["labels"]) {
			labelKeys = appendUnique(labelKeys, k+"="+v)
		}
	}
	g := newGroups()
	g.assign("namespace", namespaces)
	g.assign("os", oses)
	g.assign("label", labelKeys)

	b.puts("  hosts:")
	if len(r.VMs) == 0 {
		b.puts(" {}\n")
	} else {
		b.puts("\n")
	}
	var noAddress []string
	for i, row := range r.VMs {
		host := aliases[i]
		b.f("    %s:\n", quote(host))
		addr := str(row.Cells["ip"])
		known := false
		if usableAddress(addr) {
			known = true
			b.f("      ansible_host: %s\n", quote(addr))
		} else {
			noAddress = append(noAddress, host)
		}
		b.f("      virtlens_address_known: %t\n", known)
		b.f("      virtlens_id: %s\n", unsafeText(row.ID))
		b.f("      virtlens_vm: %s\n", textOrNull(row.Cells["name"]))
		b.f("      virtlens_namespace: %s\n", textOrNull(row.Cells["namespace"]))
		b.f("      virtlens_status: %s\n", textOrNull(row.Cells["status"]))
		b.f("      virtlens_node: %s\n", textOrNull(row.Cells["node"]))
		b.f("      virtlens_os: %s\n", textOrNull(row.Cells["os"]))
		b.f("      virtlens_vcpus: %s\n", numberOrNull(row.Cells["vcpus"]))
		b.f("      virtlens_memory_bytes: %s\n", numberOrNull(row.Cells["memory"]))
		b.f("      virtlens_uid: %s\n", textOrNull(row.Cells["uid"]))
		b.f("      virtlens_cluster: %s\n", unsafeText(r.Cluster.Name))
		b.f("      virtlens_cluster_uid: %s\n", orNull(r.Cluster.UID))
		labels := labelsOf(row.Cells["labels"])
		if len(labels) == 0 {
			b.puts("      virtlens_labels: {}\n")
		} else {
			b.puts("      virtlens_labels:\n")
			keys := make([]string, 0, len(labels))
			for k := range labels {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				b.f("        %s: %s\n", quote(k), unsafeText(labels[k]))
			}
		}
		g.add("namespace", str(row.Cells["namespace"]), host)
		if os := str(row.Cells["os"]); os != "" {
			g.add("os", os, host)
		} else {
			g.hosts[groupNoOS] = append(g.hosts[groupNoOS], host)
		}
		for k, v := range labels {
			g.add("label", k+"="+v, host)
		}
	}
	if len(noAddress) > 0 {
		g.hosts[groupNoAddress] = noAddress
	}

	names := make([]string, 0, len(g.hosts))
	for n := range g.hosts {
		names = append(names, n)
	}
	sort.Strings(names)
	if len(names) > 0 {
		b.puts("  children:\n")
	}
	for _, n := range names {
		b.f("    %s:\n      hosts:\n", n)
		for _, h := range g.hosts[n] {
			b.f("        %s: {}\n", quote(h))
		}
	}
	return b.err
}

// usableAddress says whether the guest-reported text is an address a person could
// connect to: a plain IPv4 or IPv6 address, written the way it prints back, with no
// zone, and not unspecified, multicast, loopback or link-local. The guest agent
// is the guest's own voice, so anything else is treated as no address.
func usableAddress(s string) bool {
	a, err := netip.ParseAddr(s)
	if err != nil {
		return false
	}
	return a.Zone() == "" && a.String() == s && !a.IsUnspecified() && !a.IsMulticast() && !a.IsLoopback() && !a.IsLinkLocalUnicast()
}

// errw writes to w and keeps the first error; after it, nothing more is written,
// so a capped writer that refuses a write ends the file at once.
type errw struct {
	w   io.Writer
	err error
}

func (e *errw) Write(p []byte) (int, error) {
	if e.err != nil {
		return 0, e.err
	}
	n, err := e.w.Write(p)
	e.err = err
	return n, err
}

// puts and put write without a result to check: the first error is kept in err.
func (e *errw) puts(s string)             { _, _ = e.Write([]byte(s)) }
func (e *errw) put(p []byte)              { _, _ = e.Write(p) }
func (e *errw) f(format string, a ...any) { _, _ = fmt.Fprintf(e, format, a...) }

func orNull(s string) string {
	if s == "" {
		return "null"
	}
	return unsafeText(s)
}

func appendUnique(list []string, s string) []string {
	for _, have := range list {
		if have == s {
			return list
		}
	}
	return append(list, s)
}
