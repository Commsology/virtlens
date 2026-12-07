// Package xlsxworker reads an uploaded workbook in a child process, so that no file can
// take the server down. The spreadsheet library holds a workbook, and every object it
// makes of it, in the memory of the process that reads it, and a counting check before
// it (internal/xlsxguard) can only predict what it will hold. The child is the same
// program started again with a hidden subcommand: it is given the file on its standard
// input, limits its own memory (RLIMIT_DATA) before it reads a byte, writes what it read as JSON
// on its standard output, and is killed when it takes longer than the time allowed. A
// child that runs out of memory, crashes or is killed costs the server a plain refusal.
package xlsxworker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/neil1taylor/virtlens/internal/migrationcheck"
	"github.com/neil1taylor/virtlens/internal/workbookdiff"
)

// Subcommand is the hidden first argument of the program when it is the child.
const Subcommand = "__parse-workbook"

// The two things a workbook may be read as.
const (
	RVTools = "rvtools" // an RVTools export, for the migration check
	Native  = "native"  // a VirtLens workbook, for the comparison
)

const (
	// DefaultTimeout is how long a child may run before it is killed.
	DefaultTimeout = 60 * time.Second
	// DefaultMemoryLimit is the limit on the child's writable memory (RLIMIT_DATA), in bytes.
	// A read of the largest file the check accepts used under 700 MiB of it; see
	// docs/manual/limits-and-sizing.md. The address space cannot be limited instead: a Go
	// program reserves about 2 GiB of it before it runs a line.
	DefaultMemoryLimit = 800 << 20
	// MaxInput is the most bytes the child reads from its input.
	MaxInput = 52 << 20
	// MaxOutput is the most bytes of JSON the child may send back.
	MaxOutput = 32 << 20

	envMemoryLimit = "VIRTLENS_WORKER_MEMORY_LIMIT"
	// exitCannotLimit is the status of a child that could not limit its own memory: it is not about the
	// file, and it did not read it.
	exitCannotLimit = 70
)

// Problem is a file that cannot be read as it is: the sentence is for the person who sent it.
type Problem string

func (p Problem) Error() string { return string(p) }

// Unreadable is a file whose reading failed: the child ran out of memory, crashed, sent
// back too much or took too long. It says which, for the log; the person is told the same
// sentence whichever.
type Unreadable struct{ Why string }

func (u *Unreadable) Error() string {
	return "This file could not be read within the memory and time limits. Export fewer sheets, or one vCenter or cluster at a time."
}

// Unavailable is a file that could not be read because a child could not be started (the
// system is out of processes or memory for a moment). It is not about the file: the person is
// told to try again.
type Unavailable struct{ Why string }

func (u *Unavailable) Error() string {
	return "VirtLens could not start to read the file. Try again in a moment."
}

// Of says which file of a pair an error is about: 0 is the old, 1 the new.
type Of struct {
	Index int
	Err   error
}

func (o *Of) Error() string { return o.Err.Error() }

// Unwrap gives the error itself.
func (o *Of) Unwrap() error { return o.Err }

// of wraps an error that is about a file; the caller's own context errors are not.
func of(i int, err error) error {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	return &Of{i, err}
}

// Runner reads a workbook as an RVTools export or as a VirtLens workbook. An error is a
// Problem, an Unreadable, an Unavailable, or the context's.
type Runner interface {
	RVTools(ctx context.Context, data []byte) (*migrationcheck.File, error)
	Native(ctx context.Context, data []byte) (*workbookdiff.Book, error)
	// NativePair reads the two workbooks of a comparison, one after the other, within one
	// deadline: the comparison holds the slot no longer than one file would.
	NativePair(ctx context.Context, oldData, newData []byte) (oldBook, newBook *workbookdiff.Book, err error)
}

// InProcess reads in the calling process, behind the counting check. It is for tests and for
// systems where the child cannot be limited (a developer's machine); the server on Linux
// reads in a child, the demo included.
type InProcess struct{}

// RVTools reads data as an RVTools export.
func (InProcess) RVTools(_ context.Context, data []byte) (*migrationcheck.File, error) {
	f, err := migrationcheck.Parse(data)
	return f, asProblem(err)
}

// Native reads data as a VirtLens workbook.
func (InProcess) Native(_ context.Context, data []byte) (*workbookdiff.Book, error) {
	b, err := workbookdiff.Read(data)
	return b, asProblem(err)
}

// NativePair reads both workbooks.
func (in InProcess) NativePair(ctx context.Context, oldData, newData []byte) (*workbookdiff.Book, *workbookdiff.Book, error) {
	a, err := in.Native(ctx, oldData)
	if err != nil {
		return nil, nil, of(0, err)
	}
	b, err := in.Native(ctx, newData)
	if err != nil {
		return nil, nil, of(1, err)
	}
	return a, b, nil
}

func asProblem(err error) error {
	if err == nil {
		return nil
	}
	return Problem(err.Error())
}

// Stats is what the child says it used, from /proc/self/status, in KiB.
type Stats struct {
	VmPeak, VmHWM, VmData int64
	// DataLimit is the child's own limit on writable memory (KiB; zero when there is none),
	// OomScoreAdj what it asked the kernel and GoMemLimit the soft limit of its collector
	// (bytes), so that the parent can see that the child limited itself.
	DataLimit, OomScoreAdj, GoMemLimit int64
	// Dumpable is 0 when the child asked the kernel not to let a process of the same user read its memory.
	Dumpable int64
}

// Process reads in a child process. The zero value is not usable: set MemoryLimit and Timeout, or use New.
type Process struct {
	// Exe is the program to run as the child; empty means this one.
	Exe string
	// MemoryLimit is the limit on the child's writable memory, in bytes. Zero means none.
	MemoryLimit uint64
	// Timeout is how long a child may run.
	Timeout time.Duration
	// OnStats, when set, is given what each child used.
	OnStats func(kind string, s Stats)

	warned sync.Once
}

// New is a Process with the default limits.
func New() *Process {
	return &Process{MemoryLimit: DefaultMemoryLimit, Timeout: DefaultTimeout}
}

type reply struct {
	Problem string
	File    *migrationcheck.File
	Book    *workbookdiff.Book
	Stats   Stats
	// Warning is what the child could not do for itself but went on without (it cannot log).
	Warning string
}

// RVTools reads data as an RVTools export in a child.
func (p *Process) RVTools(ctx context.Context, data []byte) (*migrationcheck.File, error) {
	dctx, cancel := p.deadline(ctx)
	defer cancel()
	r, err := p.run(dctx, ctx, RVTools, data)
	if err != nil {
		return nil, err
	}
	return r.File, nil
}

// Native reads data as a VirtLens workbook in a child.
func (p *Process) Native(ctx context.Context, data []byte) (*workbookdiff.Book, error) {
	dctx, cancel := p.deadline(ctx)
	defer cancel()
	r, err := p.run(dctx, ctx, Native, data)
	if err != nil {
		return nil, err
	}
	return r.Book, nil
}

// NativePair reads both workbooks, one child after the other, within one Timeout.
func (p *Process) NativePair(ctx context.Context, oldData, newData []byte) (*workbookdiff.Book, *workbookdiff.Book, error) {
	dctx, cancel := p.deadline(ctx)
	defer cancel()
	var books [2]*workbookdiff.Book
	for i, data := range [][]byte{oldData, newData} {
		r, err := p.run(dctx, ctx, Native, data)
		if err != nil {
			return nil, nil, of(i, err)
		}
		books[i] = r.Book
	}
	return books[0], books[1], nil
}

func (p *Process) deadline(ctx context.Context) (context.Context, context.CancelFunc) {
	if p.Timeout <= 0 {
		return context.WithCancel(ctx)
	}
	return context.WithTimeout(ctx, p.Timeout)
}

// run starts a child for one file. ctx is the deadline of the whole job and caller the context
// of the request, whose cancel is not a file that cannot be read.
func (p *Process) run(ctx, caller context.Context, kind string, data []byte) (*reply, error) {
	exe := p.Exe
	if exe == "" {
		var err error
		if exe, err = os.Executable(); err != nil {
			return nil, p.unavailable(kind, "no program to run: "+err.Error())
		}
	}
	cmd := exec.CommandContext(ctx, exe, Subcommand, kind)
	// The child gets nothing of this process's environment (tokens, certificates) and only
	// what it needs to limit itself.
	cmd.Env = []string{"GOGC=50"}
	if p.MemoryLimit > 0 {
		cmd.Env = append(cmd.Env, envMemoryLimit+"="+strconv.FormatUint(p.MemoryLimit, 10), "GOMEMLIMIT="+strconv.FormatUint(p.MemoryLimit/4*3, 10))
	}
	cmd.Stdin = bytes.NewReader(data)
	var stderr limited
	stderr.max = 1024
	cmd.Stderr = &stderr
	cmd.WaitDelay = 2 * time.Second
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, p.unavailable(kind, err.Error())
	}
	if err := cmd.Start(); err != nil {
		return nil, p.unavailable(kind, err.Error())
	}
	// The reply is decoded as it arrives, so that the server never holds the JSON as well as
	// what it decodes to, and a child that sends more than MaxOutput is killed.
	lr := &io.LimitedReader{R: stdout, N: MaxOutput + 1}
	var r reply
	decodeErr := json.NewDecoder(lr).Decode(&r)
	tooMuch := lr.N <= 0
	if decodeErr != nil || tooMuch {
		_ = cmd.Process.Kill()
	}
	_, _ = io.Copy(io.Discard, stdout)
	err = cmd.Wait()
	switch {
	case caller.Err() != nil:
		return nil, caller.Err() // the caller gave up: that is not a file that cannot be read
	case ctx.Err() != nil:
		return nil, p.fail(kind, "took longer than "+p.Timeout.String(), &stderr)
	case tooMuch:
		return nil, p.fail(kind, "sent back more than the limit", &stderr)
	case exitedWith(err, exitCannotLimit):
		return nil, p.unavailable(kind, "the child could not limit its own memory")
	case err != nil:
		return nil, p.fail(kind, err.Error(), &stderr)
	case decodeErr != nil:
		return nil, p.fail(kind, "sent back what could not be read: "+decodeErr.Error(), &stderr)
	}
	if r.Warning != "" {
		p.warned.Do(func() { slog.Warn("a workbook reader could not do all it was meant to for itself", "why", r.Warning) })
	}
	if p.OnStats != nil {
		p.OnStats(kind, r.Stats)
	}
	if r.Problem != "" {
		return nil, Problem(r.Problem)
	}
	return &r, nil
}

func exitedWith(err error, code int) bool {
	var exit *exec.ExitError
	return errors.As(err, &exit) && exit.ExitCode() == code
}

func (p *Process) unavailable(kind, why string) error {
	slog.Warn("a workbook could not be read: no process to read it", "kind", kind, "why", why)
	return &Unavailable{why}
}

func (p *Process) fail(kind, why string, stderr *limited) error {
	slog.Warn("a workbook could not be read in its own process", "kind", kind, "why", why, "child said", kindOfMessage(stderr.buf.String()))
	return &Unreadable{why}
}

// kindOfMessage says what sort of thing a child wrote on its error output, never what it
// said: a message could carry the text of the file.
func kindOfMessage(s string) string {
	switch {
	case s == "":
		return "nothing"
	case strings.HasPrefix(s, "fatal error: runtime: out of memory"), strings.HasPrefix(s, "fatal error: out of memory"):
		return "out of memory"
	case strings.HasPrefix(s, "fatal error:"):
		return "a fatal error of the Go runtime"
	case strings.HasPrefix(s, "panic:"):
		return "a panic"
	}
	return "text not logged"
}

// limited keeps at most max bytes and drops the rest.
type limited struct {
	buf bytes.Buffer
	max int
}

func (l *limited) Write(p []byte) (int, error) {
	if room := l.max - l.buf.Len(); room > 0 {
		l.buf.Write(p[:min(room, len(p))])
	}
	return len(p), nil
}

// Main is the child: it reads a workbook from stdin, as kind, and writes the reply to
// stdout. It returns the exit status. Its limits are set before it reads its input.
func Main(args []string, stdin io.Reader, stdout io.Writer) int {
	if len(args) != 1 || (args[0] != RVTools && args[0] != Native) {
		fmt.Fprintln(os.Stderr, "usage: virtlens", Subcommand, "rvtools|native")
		return 2
	}
	var r reply
	if v := os.Getenv(envMemoryLimit); v != "" {
		n, err := strconv.ParseUint(v, 10, 64)
		if err != nil {
			return 2
		}
		warning, err := limitSelf(n)
		if err != nil {
			fmt.Fprintln(os.Stderr, "cannot limit the memory:", err)
			return exitCannotLimit
		}
		r.Warning = warning
	}
	data, err := io.ReadAll(io.LimitReader(stdin, MaxInput+1))
	if err != nil || len(data) > MaxInput {
		return 2
	}
	switch args[0] {
	case RVTools:
		r.File, err = migrationcheck.Parse(data)
	case Native:
		r.Book, err = workbookdiff.Read(data)
	}
	if err != nil {
		r.Problem = err.Error()
	}
	r.Stats = statsOfSelf()
	r.Stats.GoMemLimit = debug.SetMemoryLimit(-1)
	enc := json.NewEncoder(stdout)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(&r); err != nil {
		return 2
	}
	return 0
}
