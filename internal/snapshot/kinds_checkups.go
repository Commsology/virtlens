package snapshot

import (
	"sort"
	"strconv"
	"strings"
	"time"
)

// Kind ids of what a checkup leaves behind: the ConfigMap that holds its input and its result, and the Job that ran
// it. Both are read only where they carry the label kiagnose/checkup-type, which the OpenShift console puts on the
// ones it makes and VirtLens puts on the ones it makes, so no other ConfigMap or Job is listed into a snapshot.
const (
	ResConfigMaps = "configmaps"
	ResJobs       = "jobs.batch"
)

// The labels and the note VirtLens and the console put on a checkup's objects. VirtLens deletes an object only when it
// bears the managed-by value and the run id it was asked to delete (spec D11).
const (
	CheckupTypeLabel       = "kiagnose/checkup-type"
	CheckupManagedByLabel  = "app.kubernetes.io/managed-by"
	CheckupManagedByValue  = "virtlens-checkup"
	CheckupRunLabel        = "virtlens.io/checkup-run"
	CheckupImageAnnotation = "virtlens.io/checkup-image"
	CheckupHiddenLabel     = "virtlens.io/hidden"
	// MaxCheckupRuns is the most checkup results of one namespace a snapshot keeps; the newest are kept and the rest counted.
	MaxCheckupRuns = 50
	// MaxCheckupJobs is the most checkup Jobs of one namespace a snapshot keeps.
	MaxCheckupJobs          = 100
	checkupMaxResultKeys    = 40
	checkupMaxValueBytes    = 4096
	checkupMaxParamBytes    = 253
	checkupTruncationSuffix = "..."
)

// checkupParamKeys are the input parameters of the checkups VirtLens can name (kiagnose's network latency and
// storage checkups), cited from their documentation. Any other spec.param is dropped: it could hold anything.
var checkupParamKeys = map[string]bool{
	"networkAttachmentDefinitionNamespace": true, "networkAttachmentDefinitionName": true, "sampleDurationSeconds": true,
	"maxDesiredLatencyMilliseconds": true, "sourceNode": true, "targetNode": true,
	"storageClass": true, "vmiTimeout": true, "numOfVMs": true, "numOfDataVolumes": true, "skipTeardown": true,
}

var checkupStatusKeys = map[string]bool{
	"status.succeeded": true, "status.failureReason": true, "status.startTimestamp": true, "status.completionTimestamp": true,
}

func init() {
	Register(Kind{Version: "v1", Resource: "configmaps", Namespaced: true, LabelSelector: CheckupTypeLabel, Project: projectCheckupConfigMap, Optional: true, Select: selectCheckupRuns})
	Register(Kind{Group: "batch", Version: "v1", Resource: "jobs", Namespaced: true, LabelSelector: CheckupTypeLabel, Project: projectCheckupJob, Optional: true, Select: selectCheckupJobs})
}

// CheckupDataKeyKept says whether a ConfigMap data key is one a checkup's ConfigMap keeps. The projection and the
// sanitiser share it, so a bundle never holds a key the table does not read.
func CheckupDataKeyKept(k string) bool {
	switch {
	case k == "spec.timeout", checkupStatusKeys[k], strings.HasPrefix(k, "status.result."):
		return true
	case strings.HasPrefix(k, "spec.param."):
		return checkupParamKeys[strings.TrimPrefix(k, "spec.param.")]
	}
	return false
}

func clip(v string, n int) string {
	if len(v) <= n {
		return v
	}
	return v[:n] + checkupTruncationSuffix
}

func checkupLabels(o Object) map[string]any {
	labels := map[string]any{}
	keepKeys(labels, o.Map("metadata", "labels"), CheckupTypeLabel, CheckupManagedByLabel, CheckupRunLabel)
	return labels
}

// projectCheckupConfigMap keeps the identity, the three labels, the image note VirtLens writes, and the data keys
// the checkups document: spec.timeout, the parameters VirtLens knows, status.* and status.result.*. Each value is
// cut to 4 KiB (253 bytes for a parameter) and at most 40 result keys are kept, because the ConfigMap is written by
// whatever ran as the checkup's service account. Everything else in it, and its binary data, is dropped.
func projectCheckupConfigMap(o Object) Object {
	out := map[string]any{"metadata": metaOf(o)}
	out["metadata"].(map[string]any)["labels"] = checkupLabels(o)
	if img := o.Str("metadata", "annotations", CheckupImageAnnotation); img != "" {
		out["metadata"].(map[string]any)["annotations"] = map[string]any{CheckupImageAnnotation: clip(img, checkupMaxParamBytes)}
	}
	data := map[string]any{}
	var results []string
	for k, v := range o.Map("data") {
		s, ok := v.(string)
		if !ok {
			continue
		}
		switch {
		case k == "spec.timeout":
			data[k] = clip(s, checkupMaxParamBytes)
		case strings.HasPrefix(k, "spec.param.") && checkupParamKeys[strings.TrimPrefix(k, "spec.param.")]:
			data[k] = clip(s, checkupMaxParamBytes)
		case checkupStatusKeys[k]:
			data[k] = clip(s, checkupMaxValueBytes)
		case strings.HasPrefix(k, "status.result."):
			results = append(results, k)
		}
	}
	sort.Strings(results)
	if room := checkupMaxResultKeys - len(data); len(results) > room {
		results = results[:max(room, 0)]
	}
	for _, k := range results {
		data[k] = clip(o.Map("data")[k].(string), checkupMaxValueBytes)
	}
	out["data"] = data
	return Object(out)
}

// projectCheckupJob keeps what says whether the run is going: its identity, the label, the deadline, the status
// counts, start and completion times and the type, status and reason of each condition (not its message), and the
// image and the name of the ConfigMap the checkup reports to, so a run is matched to its result.
func projectCheckupJob(o Object) Object {
	out := map[string]any{"metadata": metaOf(o)}
	labels := map[string]any{}
	keepKeys(labels, o.Map("metadata", "labels"), CheckupTypeLabel)
	out["metadata"].(map[string]any)["labels"] = labels
	keep(out, o, "spec", "activeDeadlineSeconds")
	var containers []any
	for _, c := range o.List("spec", "template", "spec", "containers") {
		kept := map[string]any{}
		keepKeys(kept, c, "name", "image")
		var env []any
		for _, e := range c.List("env") {
			if n := e.Str("name"); n == "CONFIGMAP_NAME" || n == "CONFIGMAP_NAMESPACE" {
				env = append(env, map[string]any{"name": n, "value": e.Str("value")})
			}
		}
		if env != nil {
			kept["env"] = env
		}
		containers = append(containers, kept)
	}
	if containers != nil {
		setPath(out, containers, "spec", "template", "spec", "containers")
	}
	for _, k := range []string{"active", "failed", "succeeded", "ready", "startTime", "completionTime"} {
		keep(out, o, "status", k)
	}
	if c := conditionList(o.List("status", "conditions"), "type", "status", "reason"); c != nil {
		setPath(out, c, "status", "conditions")
	}
	return Object(out)
}

// CheckupHiddenRuns says whether o is the marker selectCheckupRuns leaves for a namespace, and how many results it stands for.
func CheckupHiddenRuns(o Object) (int, bool) {
	if o.Str("metadata", "labels", CheckupHiddenLabel) != "true" {
		return 0, false
	}
	n, err := strconv.Atoi(o.Str("data", "hidden"))
	if err != nil || n < 0 {
		return 0, true
	}
	return n, true
}

func newestFirst(objs []Object) {
	sort.SliceStable(objs, func(i, j int) bool {
		return objs[i].Str("metadata", "creationTimestamp") > objs[j].Str("metadata", "creationTimestamp")
	})
}

// selectCheckupRuns keeps the newest MaxCheckupRuns results of each namespace and, for the namespaces that had more, one
// marker object that says how many were left out. It runs on each list and again on the merged result, so a marker
// already there is added to, never counted as a result.
func selectCheckupRuns(objs []Object, _ time.Time) []Object {
	byNS := map[string][]Object{}
	hidden := map[string]int{}
	for _, o := range objs {
		ns := o.Str("metadata", "namespace")
		if n, marker := CheckupHiddenRuns(o); marker {
			hidden[ns] += n
			continue
		}
		byNS[ns] = append(byNS[ns], o)
	}
	var out []Object
	for ns, list := range byNS {
		newestFirst(list)
		if len(list) > MaxCheckupRuns {
			hidden[ns] += len(list) - MaxCheckupRuns
			list = list[:MaxCheckupRuns]
		}
		out = append(out, list...)
	}
	for ns, n := range hidden {
		if n > 0 {
			out = append(out, Object{"metadata": map[string]any{"name": "older-runs-not-listed", "namespace": ns, "labels": map[string]any{CheckupTypeLabel: "hidden", CheckupHiddenLabel: "true"}},
				"data": map[string]any{"hidden": strconv.Itoa(n)}})
		}
	}
	return out
}

// selectCheckupJobs keeps the newest MaxCheckupJobs Jobs of each namespace.
func selectCheckupJobs(objs []Object, _ time.Time) []Object {
	byNS := map[string][]Object{}
	for _, o := range objs {
		ns := o.Str("metadata", "namespace")
		byNS[ns] = append(byNS[ns], o)
	}
	var out []Object
	for _, list := range byNS {
		newestFirst(list)
		out = append(out, list[:min(len(list), MaxCheckupJobs)]...)
	}
	return out
}
