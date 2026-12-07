package topology

import "strings"

// vmStatus colours a VM by its printable status.
func vmStatus(s string) string {
	switch {
	case s == "":
		return StatusUnknown
	case s == "Running":
		return StatusOK
	case s == "Stopped":
		return StatusOff
	case strings.Contains(s, "Error") || strings.Contains(s, "CrashLoop") || strings.Contains(s, "Unschedulable") ||
		strings.Contains(s, "Failed") || strings.Contains(s, "ErrImage"):
		return StatusError
	case s == "Migrating" || s == "Paused" || s == "Starting" || s == "Stopping" || s == "Provisioning" ||
		s == "Terminating" || s == "WaitingForVolumeBinding" || s == "WaitingForReceiver":
		return StatusWarning
	}
	return StatusUnknown
}

// nodeStatus colours a node by its Ready condition; a cordoned node is a warning.
func nodeStatus(s string) string {
	switch {
	case s == "":
		return StatusUnknown
	case strings.HasPrefix(s, "Not ready"):
		return StatusError
	case strings.HasPrefix(s, "Ready") && strings.Contains(s, "cordoned"):
		return StatusWarning
	case strings.HasPrefix(s, "Ready"):
		return StatusOK
	}
	return StatusUnknown
}

func pvcStatus(s string) string {
	switch s {
	case "Bound":
		return StatusOK
	case "Pending":
		return StatusWarning
	case "Lost":
		return StatusError
	}
	return StatusUnknown
}

func dataVolumeStatus(phase string) string {
	switch phase {
	case "Succeeded":
		return StatusOK
	case "Failed":
		return StatusError
	case "":
		return StatusUnknown
	}
	return StatusWarning
}

var rank = map[string]int{StatusNeutral: 0, StatusOff: 0, StatusOK: 1, StatusUnknown: 2, StatusWarning: 3, StatusError: 4}

// known maps a status nobody defined to not known, so it can never rank as healthy.
func known(s string) string {
	if _, ok := rank[s]; ok {
		return s
	}
	return StatusUnknown
}

// worse is the more serious of two statuses: a group is as bad as its worst member,
// and an unknown member keeps it from reading as healthy.
func worse(a, b string) string {
	a, b = known(a), known(b)
	if rank[b] > rank[a] {
		return b
	}
	return a
}
