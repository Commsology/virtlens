package checkups

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// The state of a run. Succeeded and Failed are said only when the checkup itself wrote a completion time and a
// succeeded value of true or false. Everything else is worked out from the Job, and is never Succeeded.
const (
	StateSucceeded   = "Succeeded"
	StateFailed      = "Failed"
	StateRunning     = "Running"
	StateStarting    = "Starting"
	StateNotStarted  = "Not started"
	StateTimedOut    = "Timed out"
	StateFailedToRun = "Failed to run"
	StateNoResult    = "Ended without a result"
	StateNotKnown    = "Not known"
)

// StartGrace is how long a Job may take to have its checkup report that it started before the run is called Not
// started. The checkup reports its start time first thing (kiagnose's launcher writes it before setup), so a pod that
// cannot pull its image, a Job that cannot make a pod (quota, a missing service account) and a pod that cannot be
// scheduled all stay without one.
const StartGrace = 3 * time.Minute

// Run is one checkup result, with the state worked out from it and its Job.
type Run struct {
	ID, Namespace, Name string
	Type                string // "network-latency", "storage", or the label's own value for another checkup
	State, Reason       string
	Succeeded           string // status.succeeded as written; empty when absent
	FailureReason       string
	Started, Completed  time.Time
	HasStarted          bool
	HasCompleted        bool
	Image               string // empty when not known
	Summary             string // empty when the checkup wrote no result
	Managed             bool   // made by VirtLens
	RunID               string // VirtLens's run id; empty when Managed is false
}

// Assess lists every checkup result in the snapshot, in namespace and name order, with the state of each.
func Assess(s *snapshot.Snapshot) []Run {
	if s == nil {
		return nil
	}
	jobs := map[string]snapshot.Object{}
	for _, j := range s.Of(snapshot.ResJobs) {
		for _, c := range j.List("spec", "template", "spec", "containers") {
			ns, name := "", ""
			for _, e := range c.List("env") {
				switch e.Str("name") {
				case "CONFIGMAP_NAME":
					name = e.Str("value")
				case "CONFIGMAP_NAMESPACE":
					ns = e.Str("value")
				}
			}
			if name != "" && ns == j.Str("metadata", "namespace") {
				jobs[ns+"/"+name] = j
			}
		}
	}
	var runs []Run
	for _, cm := range s.Of(snapshot.ResConfigMaps) {
		if _, marker := snapshot.CheckupHiddenRuns(cm); marker {
			continue
		}
		runs = append(runs, assessOne(s, cm, jobs[cm.Str("metadata", "namespace")+"/"+cm.Str("metadata", "name")]))
	}
	sort.SliceStable(runs, func(i, j int) bool { return runs[i].ID < runs[j].ID })
	return runs
}

func parseTime(v string) (time.Time, bool) {
	t, err := time.Parse(time.RFC3339, v)
	return t, err == nil
}

func assessOne(s *snapshot.Snapshot, cm, job snapshot.Object) Run {
	ns, name := cm.Str("metadata", "namespace"), cm.Str("metadata", "name")
	data := cm.Map("data")
	str := func(k string) string { v, _ := data[k].(string); return v }
	r := Run{ID: ns + "/" + name, Namespace: ns, Name: name, Succeeded: str("status.succeeded"), FailureReason: str("status.failureReason")}
	label := cm.Str("metadata", "labels", TypeLabel)
	if i, ok := infoForLabel(label); ok {
		r.Type = string(i.kind)
	} else {
		r.Type = label
	}
	if cm.Str("metadata", "labels", ManagedByLabel) == ManagedByValue && cm.Str("metadata", "labels", RunLabel) != "" {
		r.Managed, r.RunID = true, cm.Str("metadata", "labels", RunLabel)
	}
	r.Started, r.HasStarted = parseTime(str("status.startTimestamp"))
	r.Completed, r.HasCompleted = parseTime(str("status.completionTimestamp"))
	r.Image = cm.Str("metadata", "annotations", ImageAnnotation)
	if job != nil && r.Image == "" {
		for _, c := range job.List("spec", "template", "spec", "containers") {
			if img := c.Str("image"); img != "" {
				r.Image = img
				break
			}
		}
	}
	r.Summary = summarise(r.Type, data)
	r.State, r.Reason = stateOf(s, cm, job, data, r)
	return r
}

func stateOf(s *snapshot.Snapshot, cm, job snapshot.Object, data map[string]any, r Run) (string, string) {
	if _, done := data["status.completionTimestamp"].(string); done && data["status.completionTimestamp"] != "" {
		switch r.Succeeded {
		case "true":
			return StateSucceeded, ""
		case "false":
			return StateFailed, ""
		}
		return StateNotKnown, "The checkup wrote a completion time but a succeeded value of " + quoteOrAbsent(r.Succeeded) + ", which is neither true nor false."
	}
	if job == nil {
		switch {
		case s.Refused(snapshot.ResJobs):
			return StateNotKnown, "The checkup has not written a result and " + s.NotListedBecause(snapshot.ResJobs, "your rights do not allow listing Jobs") + ", so VirtLens cannot tell whether it is still running."
		case s.IsUnread(snapshot.ResJobs):
			return StateNotKnown, "The checkup has not written a result and this recording never listed Jobs, so VirtLens cannot tell whether it was running."
		}
		return StateNotKnown, "The checkup has not written a result and its Job is not there (cleaned up, or it was never made), so VirtLens cannot tell what happened."
	}
	for _, c := range job.List("status", "conditions") {
		if c.Str("status") != "True" {
			continue
		}
		switch c.Str("type") {
		case "Failed":
			if c.Str("reason") == "DeadlineExceeded" {
				return StateTimedOut, "Job failed: DeadlineExceeded. The Job ran past its deadline before the checkup wrote a result."
			}
			return StateFailedToRun, "Job failed: " + nonEmpty(c.Str("reason"), "no reason given") + ". The checkup wrote no result."
		case "Complete":
			return StateNoResult, "The Job finished but the checkup wrote no completion time to its ConfigMap."
		}
	}
	if r.HasStarted {
		return StateRunning, ""
	}
	created, ok := parseTime(job.Str("metadata", "creationTimestamp"))
	if ok && s.TakenAt.Sub(created) < StartGrace {
		return StateStarting, ""
	}
	return StateNotStarted, fmt.Sprintf("The Job has not reported that the checkup started after %s. Look at the Job's pod for an image that cannot be pulled or a pod that cannot be scheduled, and at the namespace's events for a quota or a missing service account.", StartGrace)
}

func quoteOrAbsent(v string) string {
	if v == "" {
		return "none"
	}
	return strconv.Quote(v)
}

func nonEmpty(v, otherwise string) string {
	if v == "" {
		return otherwise
	}
	return v
}

// summarise says the checkup's result in a line: the latency in milliseconds for the network latency checkup, else
// every result key as the checkup wrote it.
func summarise(typ string, data map[string]any) string {
	results := map[string]string{}
	var keys []string
	for k, v := range data {
		if rest, ok := strings.CutPrefix(k, "status.result."); ok {
			if s, ok := v.(string); ok {
				results[rest] = s
				keys = append(keys, rest)
			}
		}
	}
	if len(keys) == 0 {
		return ""
	}
	if typ == string(NetworkLatency) {
		ms := func(key string) (string, bool) {
			n, err := strconv.ParseInt(results[key], 10, 64)
			if err != nil {
				return "", false
			}
			return strconv.FormatFloat(float64(n)/1e6, 'f', -1, 64) + " ms", true
		}
		lo, ok1 := ms("minLatencyNanoSec")
		avg, ok2 := ms("avgLatencyNanoSec")
		hi, ok3 := ms("maxLatencyNanoSec")
		if ok1 && ok2 && ok3 {
			out := fmt.Sprintf("min %s, avg %s, max %s", lo, avg, hi)
			if d := results["measurementDurationSec"]; d != "" {
				out += " over " + d + " s"
			}
			if results["sourceNode"] != "" && results["targetNode"] != "" {
				out += ", " + results["sourceNode"] + " to " + results["targetNode"]
			}
			return out
		}
	}
	sort.Strings(keys)
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = k + ": " + strings.Join(strings.Fields(results[k]), " ")
	}
	return strings.Join(parts, "; ")
}

// HiddenRuns is how many older results the snapshot left out, and in how many namespaces.
func HiddenRuns(s *snapshot.Snapshot) (results, namespaces int) {
	for _, o := range s.Of(snapshot.ResConfigMaps) {
		if n, marker := snapshot.CheckupHiddenRuns(o); marker && n > 0 {
			results += n
			namespaces++
		}
	}
	return results, namespaces
}
