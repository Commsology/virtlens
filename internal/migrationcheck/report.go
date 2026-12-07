package migrationcheck

// Report is the whole answer for one file and one snapshot.
type Report struct {
	Summary            Summary       `json:"summary"`
	Matched            []Matched     `json:"matched"`
	Ambiguous          []Ambiguous   `json:"ambiguous"`
	Unmatched          []Unmatched   `json:"unmatched"`
	OpenShiftUnmatched []OpenShiftVM `json:"openshiftUnmatched"`
	Rules              []Rule        `json:"rules"`
	NotChecked         []string      `json:"notChecked"`
}

// Summary counts the rows of each list.
type Summary struct {
	VMwareVMs          int            `json:"vmwareVMs"`
	Templates          int            `json:"templatesLeftOut"`
	Matched            int            `json:"matched"`
	WithDifferences    int            `json:"withDifferences"`
	Ambiguous          int            `json:"ambiguous"`
	Unmatched          int            `json:"unmatched"`
	OpenShiftUnmatched int            `json:"openshiftUnmatched"`
	ByMethod           map[string]int `json:"byMethod"`
}

// Ref names a VM on the cluster.
type Ref struct {
	Namespace string `json:"namespace"`
	Name      string `json:"name"`
}

// Matched is one VMware VM paired with one VM on the cluster.
type Matched struct {
	VMware      string       `json:"vmware"`
	OpenShift   Ref          `json:"openshift"`
	Method      string       `json:"method"`
	Via         string       `json:"via"`
	Differences []Difference `json:"differences"`
	// NotCompared names what could not be compared because one side does not know it.
	NotCompared []string `json:"notCompared"`
}

// Difference is one thing that is not the same on the two sides.
type Difference struct {
	Field     string `json:"field"`
	VMware    string `json:"vmware"`
	OpenShift string `json:"openshift"`
}

// Ambiguous is a VMware VM that more than one VM on the cluster fits, or that
// shares its one fitting VM with another VMware VM. It is never guessed.
type Ambiguous struct {
	VMware     string `json:"vmware"`
	Method     string `json:"method"`
	Candidates []Ref  `json:"candidates"`
	Reason     string `json:"reason"`
}

// OpenShiftVM is a VM on the cluster that no VMware VM was matched to.
type OpenShiftVM struct {
	Ref
	Status string `json:"status"`
	Source string `json:"source"`
}

// Unmatched is a VMware VM with no VM on the cluster, read for readiness.
type Unmatched struct {
	VMware       string    `json:"vmware"`
	OS           string    `json:"os"`
	VCPUs        *int64    `json:"vcpus"`
	MemoryMiB    *int64    `json:"memoryMiB"`
	InstanceType string    `json:"instanceType"`
	DiskBus      string    `json:"diskBus"`
	NICModel     string    `json:"nicModel"`
	Findings     []Finding `json:"findings"`
}

// Finding is one rule that applies to a VMware VM.
type Finding struct {
	ID       string `json:"id"`
	Category string `json:"category"`
	Label    string `json:"label"`
	Detail   string `json:"detail"`
}

// Rule is one rule VirtLens applies, with where it comes from.
type Rule struct {
	ID       string `json:"id"`
	Category string `json:"category"`
	Label    string `json:"label"`
	Source   string `json:"source"`
	Reading  string `json:"reading"`
}
