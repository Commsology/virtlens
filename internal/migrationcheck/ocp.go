package migrationcheck

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

// clusterVM is one VM in the snapshot with what the comparison reads. The
// numbers come from the same tables the screen shows, so the check and the
// tables cannot disagree about a VM's size.
type clusterVM struct {
	ref    Ref
	status string
	source string

	// uuids maps a normalised UUID to the field it was read from.
	uuids map[string]string
	macs  []string

	vcpus, sockets, cores int64 // Unknown when the cluster does not say
	memoryMiB             int64
	disks                 []int64 // capacity of each disk in MiB; Unknown when not known
	nics                  int
	ips                   []string
	ipsKnown              bool
	os                    string
}

// configVolumes are the volumes that are not disks. The RVTools workbook leaves
// the same ones out of vDisk (internal/export/rvtools.go, configVolumes).
var configVolumes = map[string]bool{"cloudInitNoCloud": true, "cloudInitConfigDrive": true, "configMap": true, "secret": true, "serviceAccount": true, "sysprep": true, "downwardMetrics": true}

func rowsOf(id string, s *snapshot.Snapshot) []tables.Row {
	t, ok := tables.Get(id)
	if !ok {
		return nil
	}
	return t.Rows(s)
}

func str(r tables.Row, key string) string {
	s, _ := r.Cells[key].(string)
	return s
}

func num(r tables.Row, key string) int64 {
	if n, ok := r.Cells[key].(int64); ok {
		return n
	}
	return Unknown
}

func mib(bytes int64) int64 {
	if bytes < 0 {
		return Unknown
	}
	return (bytes + (1 << 19)) >> 20
}

// clusterVMs reads every VM in the snapshot, which holds only what the signed-in
// user may read.
func clusterVMs(s *snapshot.Snapshot) []*clusterVM {
	byKey := map[string]*clusterVM{}
	var out []*clusterVM
	for _, r := range rowsOf("vms", s) {
		ns, name := str(r, "namespace"), str(r, "name")
		c := &clusterVM{
			ref: Ref{ns, name}, status: str(r, "status"), source: str(r, "source"), uuids: map[string]string{},
			vcpus: num(r, "vcpus"), sockets: Unknown, cores: Unknown, memoryMiB: mib(num(r, "memory")), os: firstNonEmpty(str(r, "os"), str(r, "osConfigured")),
		}
		if ips := str(r, "ips"); ips != "" {
			c.ips, c.ipsKnown = splitList(ips), true
		}
		byKey[ns+"/"+name] = c
		out = append(out, c)
	}
	for _, o := range s.VMs() {
		c := byKey[o.Str("metadata", "namespace")+"/"+o.Str("metadata", "name")]
		if c == nil {
			continue
		}
		for _, fw := range []struct {
			path  string
			where snapshot.Object
		}{
			{"spec.template.spec.domain.firmware", o.Map("spec", "template", "spec", "domain", "firmware")},
			{"the running instance's spec.domain.firmware", s.VMI(c.ref.Namespace, c.ref.Name).Map("spec", "domain", "firmware")},
		} {
			for _, field := range []string{"serial", "uuid"} {
				if u := normaliseUUID(fw.where.Str(field)); u != "" {
					if _, seen := c.uuids[u]; !seen {
						c.uuids[u] = "domain.firmware." + field
					}
				}
			}
		}
	}
	for _, r := range rowsOf("cpu", s) {
		if c := byKey[str(r, "namespace")+"/"+str(r, "vm")]; c != nil {
			c.sockets, c.cores = num(r, "sockets"), num(r, "cores")
		}
	}
	for _, r := range rowsOf("nics", s) {
		c := byKey[str(r, "namespace")+"/"+str(r, "vm")]
		if c == nil {
			continue
		}
		c.nics++
		if m := normaliseMAC(str(r, "mac")); m != "" {
			c.macs = append(c.macs, m)
		}
		if !c.ipsKnown {
			continue
		}
		for _, ip := range splitList(str(r, "ipv4") + "," + str(r, "ipv6")) {
			if !containsString(c.ips, ip) {
				c.ips = append(c.ips, ip)
			}
		}
	}
	for _, r := range rowsOf("disks", s) {
		c := byKey[str(r, "namespace")+"/"+str(r, "vm")]
		if c == nil {
			continue
		}
		if d := str(r, "device"); d != "Disk" && d != "LUN" || configVolumes[str(r, "volumeType")] {
			continue
		}
		c.disks = append(c.disks, mib(num(r, "capacity")))
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].ref.Namespace != out[j].ref.Namespace {
			return out[i].ref.Namespace < out[j].ref.Namespace
		}
		return out[i].ref.Name < out[j].ref.Name
	})
	return out
}

func firstNonEmpty(l ...string) string {
	for _, s := range l {
		if s != "" {
			return s
		}
	}
	return ""
}

func splitList(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ';' || r == ' ' })
}

var (
	hex32      = regexp.MustCompile(`^[0-9a-f]{32}$`)
	vmwareForm = regexp.MustCompile(`^vmware-([0-9a-f]{2}(?: [0-9a-f]{2}){7})-([0-9a-f]{2}(?: [0-9a-f]{2}){7})$`)
)

// normaliseUUID lower-cases a UUID, puts the dashes in a bare 32-digit one, and
// reads the "VMware-42 2c ..." serial form Forklift writes when asked to
// (pkg/controller/plan/adapter/vsphere/uuid_to_vmware_serial.go). Anything else
// that is not a UUID gives "".
func normaliseUUID(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if m := vmwareForm.FindStringSubmatch(s); m != nil {
		s = strings.ReplaceAll(m[1]+m[2], " ", "")
	}
	s = strings.NewReplacer("{", "", "}", "").Replace(s)
	if hex32.MatchString(strings.ReplaceAll(s, "-", "")) {
		h := strings.ReplaceAll(s, "-", "")
		return fmt.Sprintf("%s-%s-%s-%s-%s", h[0:8], h[8:12], h[12:16], h[16:20], h[20:])
	}
	return ""
}

// normaliseMAC lower-cases a MAC address and uses colons; anything else gives "".
func normaliseMAC(s string) string {
	s = strings.ToLower(strings.TrimSpace(strings.ReplaceAll(s, "-", ":")))
	if len(s) != 17 {
		return ""
	}
	for i, r := range s {
		if i%3 == 2 {
			if r != ':' {
				return ""
			}
		} else if !strings.ContainsRune("0123456789abcdef", r) {
			return ""
		}
	}
	return s
}
