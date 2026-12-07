// Command genvms writes the demo bundle grown to many VMs, for tests that need a
// large estate: the topology views at 2 000 VMs.
//
//	go run ./tools/genvms <vms> <file.tar.gz>
package main

import (
	"fmt"
	"os"
	"strconv"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/fixtures"
)

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: genvms <vms> <file.tar.gz>")
		os.Exit(2)
	}
	n, err := strconv.Atoi(os.Args[1])
	if err != nil || n < 50 {
		fmt.Fprintln(os.Stderr, "vms must be a whole number of 50 or more (the demo has 50)")
		os.Exit(2)
	}
	if err := fixtures.WriteFile(os.Args[2], demo.BundleWithVMs(1, n)); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
