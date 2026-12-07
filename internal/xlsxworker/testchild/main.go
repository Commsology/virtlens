// Command testchild is the child process of the worker's tests: the worker's own entry point,
// with a few additions that only a test wants, none of which the server has. Run under a name
// that ends in "-noguard" it reads the file without the counting check in front of the
// spreadsheet library, to show that the child is a safety net by itself; the kinds named
// "test-" fail in the ways a child can.
package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/neil1taylor/virtlens/internal/xlsxguard"
	"github.com/neil1taylor/virtlens/internal/xlsxworker"
)

func main() {
	args := os.Args[1:]
	if len(args) != 2 || args[0] != xlsxworker.Subcommand {
		fmt.Fprintln(os.Stderr, "testchild is run by the tests of internal/xlsxworker")
		os.Exit(2)
	}
	kind := args[1]
	switch kind {
	case "test-crash":
		os.Exit(3)
	case "test-hang":
		time.Sleep(time.Hour)
	case "test-flood":
		// A reply that is valid JSON and 200 MiB long.
		chunk := bytes.Repeat([]byte("x"), 1<<20)
		_, _ = os.Stdout.WriteString(`{"Problem":"`)
		for range 200 {
			if _, err := os.Stdout.Write(chunk); err != nil {
				os.Exit(4)
			}
		}
		_, _ = os.Stdout.WriteString(`"}`)
		os.Exit(0)
	case "test-env":
		fmt.Printf("{\"Problem\":\"secret=[%s]\"}\n", os.Getenv("S188_SECRET"))
		os.Exit(0)
	case "test-badexit":
		fmt.Println(`{"Problem":"a reply that is valid"}`)
		os.Exit(5)
	case "test-endless":
		chunk := bytes.Repeat([]byte("x"), 1<<16)
		_, _ = os.Stdout.WriteString(`{"Problem":"`)
		for {
			if _, err := os.Stdout.Write(chunk); err != nil {
				os.Exit(4)
			}
		}
	case "test-harden":
		_ = xlsxworker.Harden()
		fmt.Printf("{\"Stats\":{\"Dumpable\":%d}}\n", dumpable())
		os.Exit(0)
	case "test-input":
		n, _ := io.Copy(io.Discard, os.Stdin)
		fmt.Printf("{\"Problem\":\"read %d bytes\"}\n", n)
		os.Exit(0)
	}
	if strings.HasSuffix(os.Args[0], "-nolimit") {
		xlsxworker.SetMemoryLimit = func(uint64) error { return errors.New("not allowed") }
	}
	if strings.HasSuffix(os.Args[0], "-nooom") {
		xlsxworker.OomScoreAdjFile = "/nonexistent/oom_score_adj"
	}
	if strings.HasSuffix(os.Args[0], "-slow") {
		time.Sleep(500 * time.Millisecond)
	}
	if strings.HasSuffix(os.Args[0], "-noguard") {
		xlsxguard.Check = func([]byte) error { return nil }
	}
	os.Exit(xlsxworker.Main([]string{kind}, os.Stdin, os.Stdout))
}
