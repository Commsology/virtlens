package xlsxworker

import (
	"bufio"
	"os"
	"strconv"
	"strings"
	"syscall"
)

// limitSelf bounds this process's writable memory (RLIMIT_DATA: the heap, which the kernel counts
// as it is mapped), tells the kernel to choose it first when the machine runs out of memory, and
// closes it to other processes of the same user (Harden). A failure to do the last two is returned
// as a warning, for the parent to log: this process cannot log; a failure to limit the memory is an
// error, and the process must not go on.
// OomScoreAdjFile is where a child asks the kernel to stop it first; a test points it somewhere that cannot be written.
var OomScoreAdjFile = "/proc/self/oom_score_adj"

// SetMemoryLimit sets the child's limit on writable memory; a test replaces it with one that fails.
var SetMemoryLimit = func(memoryLimit uint64) error {
	return syscall.Setrlimit(syscall.RLIMIT_DATA, &syscall.Rlimit{Cur: memoryLimit, Max: memoryLimit})
}

func limitSelf(memoryLimit uint64) (warning string, err error) {
	if e := os.WriteFile(OomScoreAdjFile, []byte("1000"), 0); e != nil {
		warning = "could not set oom_score_adj: " + e.Error()
	}
	if e := Harden(); e != nil {
		warning += " could not close the process to others: " + e.Error()
	}
	return strings.TrimSpace(warning), SetMemoryLimit(memoryLimit)
}

const (
	prGetDumpable = 3
	prSetDumpable = 4
)

// Harden asks the kernel not to let another process of the same user read this one's memory
// through /proc (a process that is not dumpable has its /proc files owned by root). The server
// does it at start, and the child before it reads a file.
func Harden() error {
	if _, _, e := syscall.Syscall(syscall.SYS_PRCTL, prSetDumpable, 0, 0); e != 0 {
		return e
	}
	return nil
}

// statsOfSelf reads this process's peak sizes.
func statsOfSelf() Stats {
	f, err := os.Open("/proc/self/status")
	if err != nil {
		return Stats{}
	}
	defer func() { _ = f.Close() }()
	var s Stats
	var rl syscall.Rlimit
	if syscall.Getrlimit(syscall.RLIMIT_DATA, &rl) == nil && rl.Cur != ^uint64(0) {
		s.DataLimit = int64(rl.Cur >> 10)
	}
	if d, _, e := syscall.Syscall(syscall.SYS_PRCTL, prGetDumpable, 0, 0); e == 0 {
		s.Dumpable = int64(d)
	} else {
		s.Dumpable = -1
	}
	if b, err := os.ReadFile("/proc/self/oom_score_adj"); err == nil {
		s.OomScoreAdj, _ = strconv.ParseInt(strings.TrimSpace(string(b)), 10, 64)
	}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		k, v, ok := strings.Cut(sc.Text(), ":")
		if !ok {
			continue
		}
		n, _ := strconv.ParseInt(strings.TrimSuffix(strings.TrimSpace(v), " kB"), 10, 64)
		switch k {
		case "VmPeak":
			s.VmPeak = n
		case "VmHWM":
			s.VmHWM = n
		case "VmData":
			s.VmData = n
		}
	}
	return s
}

// Limited reports whether this system can limit the child.
const Limited = true
