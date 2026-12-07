package metrics

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"net/netip"
	"sort"
	"strconv"
	"strings"
	"time"
)

// State is the answer to "can VirtLens read live metrics".
type State string

// The three states of the indicator in the page header.
const (
	// Connected: Prometheus answered and holds the series the check looks for.
	Connected State = "connected"
	// NoData: Prometheus answered, but the series that say virtual machines or
	// nodes are monitored are missing.
	NoData State = "no_data"
	// Unreachable: Prometheus could not be asked, or refused the user's token.
	Unreachable State = "unreachable"
)

// Sample is one reading of the metrics, taken at the same time as an inventory
// snapshot. Values that were not read are absent: a lookup says so, and is never
// answered with zero.
type Sample struct {
	TakenAt time.Time
	State   State
	// Reason says, in a sentence, why the state is not Connected.
	Reason string
	// Loading says the read has not finished: the sample knows nothing yet.
	Loading bool
	// LeftOut counts the namespaces not asked about because a user's namespaces
	// ran past the cap on one read.
	LeftOut int
	// ClusterWide says the sample was read with the right to read cluster-wide
	// metrics (port 9091). Such a sample may be shown only to a user who holds
	// that right too.
	ClusterWide bool
	// WindowDays is, for a usage sample, how many days its figures look back.
	WindowDays int
	// Failed names the queries that got no answer when the others did, with a
	// reason for each.
	Failed map[string]string

	// alerts are the virtualization alerts Alertmanager holds; alertsRead says it
	// was asked and answered, and alertsWhy says why not when it was not.
	alerts     []alertInstance
	alertsRead bool
	alertsWhy  string

	series map[string][]series
	index  map[string]map[string]float64
	raw    map[string]json.RawMessage
}

type series struct {
	labels map[string]string
	value  float64
}

// NewConnected is a sample with no series whose state is Connected.
func NewConnected() *Sample { return &Sample{State: Connected} }

// NewNoData is a sample with no series that says Prometheus has no data.
func NewNoData(reason string) *Sample { return &Sample{State: NoData, Reason: reason} }

// NewLoading is a sample with nothing in it that says the read is still running.
func NewLoading() *Sample { return &Sample{State: NoData, Loading: true, Reason: "metrics loading"} }

// NewUnreachable is a sample with no series that says why Prometheus could not be read.
func NewUnreachable(reason string) *Sample { return &Sample{State: Unreachable, Reason: reason} }

type answer struct {
	Status string `json:"status"`
	Error  string `json:"error"`
	Data   struct {
		ResultType string `json:"resultType"`
		Result     []struct {
			Metric map[string]string `json:"metric"`
			Value  [2]any            `json:"value"`
		} `json:"result"`
	} `json:"data"`
}

// parseAnswer reads a Prometheus instant-query answer. A series whose value is
// not a finite number (0/0 is NaN) is dropped: it is not known.
func parseAnswer(raw json.RawMessage) ([]series, error) {
	var a answer
	dec := json.NewDecoder(bytes.NewReader(raw))
	if err := dec.Decode(&a); err != nil {
		return nil, fmt.Errorf("not a Prometheus answer: %w", err)
	}
	if a.Status != "success" {
		return nil, fmt.Errorf("prometheus said %q: %s", a.Status, a.Error)
	}
	var out []series
	for _, r := range a.Data.Result {
		str, ok := r.Value[1].(string)
		if !ok {
			continue
		}
		v, err := strconv.ParseFloat(str, 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			continue
		}
		out = append(out, series{labels: r.Metric, value: v})
	}
	return out, nil
}

// FromRecorded builds a sample from the responses of a fixture bundle, by query
// id. An answer that cannot be read is left out. The state is decided as it is
// for a live read.
func FromRecorded(raw map[string]json.RawMessage, takenAt time.Time) *Sample {
	s := &Sample{TakenAt: takenAt, State: Connected, series: map[string][]series{}, raw: raw}
	for id, r := range raw {
		if id == AlertsID {
			if kept, err := parseRecordedAlerts(r); err == nil {
				s.alerts, s.alertsRead = kept, true
			}
			continue
		}
		if ser, err := parseAnswer(r); err == nil {
			s.series[id] = ser
		}
	}
	s.buildIndex()
	s.decide()
	return s
}

// Raw returns the answers the sample was built from, by query id, when it was
// asked to keep them (capture does); nil otherwise.
func (s *Sample) Raw() map[string]json.RawMessage {
	if s == nil {
		return nil
	}
	return s.raw
}

func keyOf(by []string, labels map[string]string) (string, bool) {
	parts := make([]string, len(by))
	for i, l := range by {
		v, ok := labels[l]
		if !ok {
			return "", false
		}
		parts[i] = v
	}
	return strings.Join(parts, "\x00"), true
}

func (s *Sample) buildIndex() {
	s.index = map[string]map[string]float64{}
	w, _ := NewWindow(1)
	for _, q := range append(Templates(Selector{}), UsageTemplates(Selector{}, w)...) {
		ser, ok := s.series[q.ID]
		if !ok || len(q.By) == 0 {
			continue
		}
		m := make(map[string]float64, len(ser))
		for _, x := range ser {
			by := q.By
			labels := x.labels
			if q.ID == "m11-node-cpu" || q.ID == "m12-node-mem" {
				labels = map[string]string{"instance": normaliseHost(hostOf(labels["instance"]))}
			}
			if k, ok := keyOf(by, labels); ok {
				m[k] = x.value
			}
		}
		s.index[q.ID] = m
	}
}

// normaliseHost spells an IP address one way, so "2001:0db8::1", "2001:DB8::1"
// and an IPv4-mapped "::ffff:10.0.0.7" match the same node address; anything
// else is a name, compared in lower case.
func normaliseHost(h string) string {
	if a, err := netip.ParseAddr(strings.Trim(h, "[]")); err == nil {
		return a.WithZone("").Unmap().String()
	}
	return strings.ToLower(h)
}

// hostOf strips the port from an instance label: "10.0.0.7:9100" is "10.0.0.7".
func hostOf(instance string) string {
	if strings.HasPrefix(instance, "[") {
		if i := strings.Index(instance, "]"); i > 0 {
			return instance[1:i]
		}
	}
	if i := strings.LastIndex(instance, ":"); i > 0 && strings.Count(instance, ":") == 1 {
		if _, err := strconv.Atoi(instance[i+1:]); err == nil {
			return instance[:i]
		}
	}
	return instance
}

// decide sets the state from the two check queries. A check that was not asked
// does not decide: a user of one namespace cannot read the node series.
func (s *Sample) decide() {
	var missing []string
	for _, c := range []struct{ id, what string }{
		{"vmi-info", "kubevirt_vmi_info (the series that says a virtual machine is running)"},
		{"node-cpu-present", "node_cpu_seconds_total (the series that says a node is monitored)"},
	} {
		ser, asked := s.series[c.id]
		if !asked {
			continue
		}
		found := false
		for _, x := range ser {
			found = found || x.value > 0
		}
		if !found {
			missing = append(missing, c.what)
		}
	}
	if len(missing) > 0 {
		s.State = NoData
		s.Reason = "Prometheus answered but has no " + strings.Join(missing, " and no ") + "."
	}
}

func (s *Sample) lookup(id string, key ...string) (float64, bool) {
	if s == nil || s.State == Unreachable {
		return 0, false
	}
	v, ok := s.index[id][strings.Join(key, "\x00")]
	return v, ok
}

// VM is the value of a VM-keyed query (M1, M2, M3).
func (s *Sample) VM(id, namespace, name string) (float64, bool) {
	return s.lookup(id, namespace, name)
}

// SumOver adds a VM's figure over the drives or interfaces named (keyLabel is
// "drive" or "interface"). It is not known if any of them has no series: a total
// that leaves one out would read as the whole. With none named nothing can be
// checked, so it is not known either.
func (s *Sample) SumOver(id, keyLabel, namespace, vm string, names []string) (float64, bool) {
	if len(names) == 0 {
		return 0, false
	}
	total := 0.0
	for _, n := range names {
		v, ok := s.lookup(id, namespace, vm, n)
		if !ok {
			return 0, false
		}
		total += v
	}
	return total, true
}

// Drive is the value of a per-drive query (M6, M7, M8).
func (s *Sample) Drive(id, namespace, vm, drive string) (float64, bool) {
	return s.lookup(id, namespace, vm, drive)
}

// Interface is the value of a per-interface query (M4, M5).
func (s *Sample) Interface(id, namespace, vm, iface string) (float64, bool) {
	return s.lookup(id, namespace, vm, iface)
}

// PVC is the value of a per-claim query (M16).
func (s *Sample) PVC(id, namespace, claim string) (float64, bool) {
	return s.lookup(id, namespace, claim)
}

// Node is the value of a per-node query (M11, M12), found by the node's name or
// else by any of its addresses.
func (s *Sample) Node(id, name string, addresses ...string) (float64, bool) {
	for _, k := range append([]string{name}, addresses...) {
		if k == "" {
			continue
		}
		if v, ok := s.lookup(id, normaliseHost(k)); ok {
			return v, true
		}
	}
	return 0, false
}

// Direction picks the read or the write side of a drive's figures.
type Direction int

// The two directions.
const (
	Read Direction = iota
	Write
)

// Latency is a drive's average latency in milliseconds. It is not known when
// the drive did fewer than one operation a second in that direction: dividing
// time by almost nothing is noise.
func (s *Sample) Latency(d Direction, namespace, vm, drive string) (float64, bool) {
	iopsID, latID := "m6-iops-read", "m7-latency-read"
	if d == Write {
		iopsID, latID = "m6-iops-write", "m7-latency-write"
	}
	iops, ok := s.Drive(iopsID, namespace, vm, drive)
	if !ok || iops < 1 {
		return 0, false
	}
	return s.Drive(latID, namespace, vm, drive)
}

// MemoryUsed is the guest's own memory in use: its total memory minus its
// MemAvailable, which needs balloon statistics. It is not known without them;
// the host process's size is a different quantity and is MemoryResident.
func (s *Sample) MemoryUsed(namespace, name string) (float64, bool) {
	return s.VM("m3-mem-used", namespace, name)
}

// MemoryResident is the resident size of the VM's process on the host. It
// includes the hypervisor's own overhead and the guest's caches, so it can be
// above the memory the guest has and is never the guest's memory in use.
func (s *Sample) MemoryResident(namespace, name string) (float64, bool) {
	return s.VM("m3-mem-resident", namespace, name)
}

// CephPool is a pool's stored bytes and the bytes still available to it, found
// by the pool's name in the metadata series.
func (s *Sample) CephPool(name string) (stored, available float64, ok bool) {
	if s == nil || s.State == Unreachable {
		return 0, 0, false
	}
	for _, m := range s.series["m15-ceph-metadata"] {
		if m.labels["name"] != name {
			continue
		}
		id := m.labels["pool_id"]
		st, okS := s.lookup("m15-ceph-stored", id)
		av, okA := s.lookup("m15-ceph-max-avail", id)
		if okS && okA {
			return st, av, true
		}
	}
	return 0, 0, false
}

// LoadingProblem is the sentence Problem gives while the first reading is still running.
const LoadingProblem = "Metrics are loading, so the metric columns show – for now."

// Problem is a sentence for a table that has metric columns: why they may show
// a dash, or "" when nothing is wrong with the reading as a whole.
func (s *Sample) Problem() string {
	if s == nil {
		return ""
	}
	if s.Loading {
		return LoadingProblem
	}
	left := ""
	if s.LeftOut > 0 {
		left = fmt.Sprintf(" Metrics were read for the first namespaces only; the metric cells of the other %d show –.", s.LeftOut)
	}
	switch s.State {
	case Unreachable:
		return "Prometheus could not be read, so the metric columns show –: " + s.Reason + left
	case NoData:
		return "Prometheus has no data to show, so the metric columns show –: " + s.Reason + left
	}
	if len(s.Failed) > 0 {
		ids := make([]string, 0, len(s.Failed))
		for id := range s.Failed {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		parts := make([]string, len(ids))
		for i, id := range ids {
			parts[i] = id + " (" + s.Failed[id] + ")"
		}
		return "Prometheus did not answer some queries, so some metric columns show –: " + strings.Join(parts, ", ") + "." + left
	}
	return strings.TrimSpace(left)
}

// QueryFailed says the query got no answer, for the namespace's read when the
// read was made one namespace at a time. Its series are then absent for that
// reason, not because the cluster holds none.
func (s *Sample) QueryFailed(id, namespace string) bool {
	if s == nil {
		return false
	}
	_, all := s.Failed[id]
	_, one := s.Failed[namespace+"/"+id]
	return all || one
}

// DeprecatedMachineType says whether libvirt on the node marks the machine type
// as deprecated (kubevirt_node_deprecated_machine_types). With no node, any node
// counts. known is false when the figure was not read: this sample was not
// asked, or Prometheus could not be read.
func (s *Sample) DeprecatedMachineType(machineType, node string) (deprecated, known bool) {
	if s == nil || s.State != Connected {
		return false, false
	}
	ser, asked := s.series["m17-deprecated-machine-types"]
	if !asked {
		return false, false
	}
	for _, x := range ser {
		if x.value > 0 && x.labels["machine_type"] == machineType && (node == "" || x.labels["node"] == node) {
			return true, true
		}
	}
	return false, true
}
