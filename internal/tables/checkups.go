package tables

import (
	"fmt"
	"strings"
	"time"

	"github.com/neil1taylor/virtlens/internal/checkups"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// checkupsTable is "checkups" in data-model.md: the result of each KubeVirt checkup VirtLens can see, with the state
// worked out by the checkups package. It reads ConfigMaps and Jobs that carry the label kiagnose/checkup-type, and
// never writes: running a checkup is a separate route that exists only with --enable-checkups.
func checkupsTable() Table {
	return Table{
		ID:    "checkups",
		Title: "Checkups",
		About: "One row per KubeVirt checkup result that VirtLens can see: a ConfigMap that carries the label kiagnose/checkup-type, with its Job. It shows whether each checkup passed and, if not, why.",
		Columns: []Column{
			{Key: "namespace", Search: SearchText, Label: "Namespace", Type: TypeString, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "The namespace the checkup ran in, which is where its input and result ConfigMap is.",
				Source:  "metadata.namespace of the checkup's ConfigMap.",
				Unknown: "Never. A ConfigMap is always in a namespace."},
			{Key: "name", Search: SearchText, Label: "Name", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "The name of the checkup's ConfigMap: its input, and where the checkup writes its result.",
				Source:  "metadata.name of the checkup's ConfigMap.",
				Unknown: "Never. Every object has a name."},
			{Key: "checkup", Label: "Checkup", Type: TypeString, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "Which checkup: Network latency, Storage, or, for another checkup that carries the same label, the label's own value. Only ConfigMaps and Jobs that carry the label kiagnose/checkup-type are read: the OpenShift console and VirtLens both set it, and a checkup made by hand without it is not listed.",
				Source:  "The label kiagnose/checkup-type of the ConfigMap, shown as Network latency or Storage for the two known values, otherwise as written.",
				Unknown: "Not known when the ConfigMap's label has no value."},
			{Key: "state", Label: "State", Type: TypeBadge, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "Succeeded or Failed only when the checkup itself wrote a completion time and a succeeded value of true or false. Running: it reported that it started and its Job is still going. Starting: the Job is under three minutes old. Not started: the Job is older and the checkup never reported a start, which is an image that cannot be pulled, a pod that cannot run, a quota or a missing service account. Timed out: the Job passed its deadline. Failed to run: the Job failed without a result. Ended without a result: the Job finished and wrote none. Not known: VirtLens cannot tell, and the reason says why. Never Succeeded without the checkup's own word.",
				Source:  "Worked out by VirtLens from the ConfigMap's data and the checkup's Job, with the rules in the Help text.",
				Unknown: "Never. Every result gets a state; Not known is itself a state."},
			{Key: "succeeded", Label: "Succeeded as written", Type: TypeString, Filter: FilterEnum, Sort: true,
				Help:    "status.succeeded exactly as the checkup wrote it. Empty when it wrote none.",
				Source:  "The key status.succeeded in data of the ConfigMap, as written.",
				Unknown: "Not known when the checkup wrote none."},
			{Key: "failureReason", Label: "Failure reason", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "status.failureReason exactly as the checkup wrote it. Empty when it wrote none, which is also what a success writes.",
				Source:  "The key status.failureReason in data of the ConfigMap, as written.",
				Unknown: "Not known when the checkup wrote none, which is also what a success writes."},
			{Key: "started", Label: "Started", Type: TypeTime, Default: true, Filter: FilterNone, Sort: true,
				Help:    "status.startTimestamp, in UTC. Empty when the checkup wrote none or it is not a time.",
				Source:  "The key status.startTimestamp in data of the ConfigMap, in UTC.",
				Unknown: "Not known when the checkup wrote none or the value is not a time."},
			{Key: "completed", Label: "Completed", Type: TypeTime, Default: true, Filter: FilterNone, Sort: true,
				Help:    "status.completionTimestamp, in UTC. Empty when the checkup wrote none or it is not a time.",
				Source:  "The key status.completionTimestamp in data of the ConfigMap, in UTC.",
				Unknown: "Not known when the checkup wrote none or the value is not a time."},
			{Key: "image", Label: "Checkup image", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "The image the checkup ran, with its version tag or digest: the one VirtLens recorded when it started the run, else the Job's. Empty when neither is there (a Job that was cleaned up).",
				Source:  "The annotation VirtLens set on the ConfigMap when it started the run; else the image of the first container of the checkup's Job.",
				Unknown: "Not known when neither is there, for example when the Job was cleaned up."},
			{Key: "summary", Label: "Result", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "What the checkup wrote under status.result: for the network latency checkup the least, average and greatest latency and the two nodes, otherwise each key and value. Empty when it wrote none.",
				Source:  "Worked out by VirtLens from the keys that start with status.result. in data of the ConfigMap. The network latency checkup gives least, average and greatest latency in milliseconds, the duration and the two nodes; any other result lists each key and value.",
				Unknown: "Not known when the checkup wrote no result."},
			{Key: "reason", Label: "Reason", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "Why the state is what it is, when the checkup's own result does not say.",
				Source:  "Worked out by VirtLens together with State, from the ConfigMap and the Job.",
				Unknown: "Not known when the state is Succeeded, Failed, Running or Starting, because the result or the Job already says it."},
			{Key: "runId", Label: "Run id", Type: TypeString, Filter: FilterText, Sort: true,
				Help:    "VirtLens's id for a run it started, the value of the label virtlens.io/checkup-run. Empty for a checkup it did not start.",
				Source:  "The label virtlens.io/checkup-run of the ConfigMap, read only when the ConfigMap also carries VirtLens's managed-by label.",
				Unknown: "Not known for a checkup that VirtLens did not start."},
			{Key: "madeBy", Label: "Started by", Type: TypeBadge, Filter: FilterEnum, Sort: true,
				Help:    "VirtLens when the ConfigMap carries VirtLens's managed-by label and a run id; otherwise Not VirtLens (the console, a person, another tool). Only a VirtLens run can be deleted from VirtLens.",
				Source:  "VirtLens when the ConfigMap carries VirtLens's managed-by label and a run id, otherwise Not VirtLens.",
				Unknown: "Never. Every row is one or the other."},
		},
		Needs:    snapshot.ResConfigMaps,
		Optional: []Optional{{snapshot.ResJobs, "a run that has not written a result is Not known, because its Job cannot be seen"}},
		Rows:     checkupRows,
		Note:     checkupsNote,
	}
}

func checkupsNote(s *snapshot.Snapshot) string {
	var notes []string
	if !s.Scope.FullRead {
		notes = append(notes, "You see checkups in your own namespaces only.")
	}
	if s.IsUnread(snapshot.ResConfigMaps) {
		notes = append(notes, "This recording was made before VirtLens read checkups, so it holds no results: that does not mean none exist.")
	}
	if n, _ := checkups.HiddenRuns(s); n > 0 {
		notes = append(notes, fmt.Sprintf("%d older results are not listed: VirtLens lists the newest %d of each namespace.", n, snapshot.MaxCheckupRuns))
	}
	return strings.Join(notes, " ")
}

func checkupRows(s *snapshot.Snapshot) []Row {
	var rows []Row
	for _, r := range checkups.Assess(s) {
		cells := map[string]Cell{
			"namespace": r.Namespace, "name": r.Name, "checkup": checkupTitle(r.Type), "state": r.State,
			"succeeded": nilIfEmpty(r.Succeeded), "failureReason": nilIfEmpty(r.FailureReason), "started": nil, "completed": nil,
			"image": nilIfEmpty(r.Image), "summary": nilIfEmpty(r.Summary), "reason": nilIfEmpty(r.Reason),
			"runId": nilIfEmpty(r.RunID), "madeBy": "Not VirtLens",
		}
		if r.HasStarted {
			cells["started"] = r.Started.UTC().Format(time.RFC3339)
		}
		if r.HasCompleted {
			cells["completed"] = r.Completed.UTC().Format(time.RFC3339)
		}
		if r.Managed {
			cells["madeBy"] = "VirtLens"
		}
		rows = append(rows, Row{ID: r.ID, Cells: cells})
	}
	return rows
}

func checkupTitle(typ string) string {
	switch typ {
	case string(checkups.NetworkLatency):
		return "Network latency"
	case string(checkups.Storage):
		return "Storage"
	}
	return typ
}
