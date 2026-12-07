// Command genestate writes the demo bundle on a cluster of many nodes, with
// node metrics, for tests that need a bigger estate than the demo's six nodes.
//
//	go run ./tools/genestate <nodes> <file.tar.gz>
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
		fmt.Fprintln(os.Stderr, "usage: genestate <nodes> <file.tar.gz>")
		os.Exit(2)
	}
	n, err := strconv.Atoi(os.Args[1])
	if err != nil || n < 1 {
		fmt.Fprintln(os.Stderr, "nodes must be a whole number of 1 or more")
		os.Exit(2)
	}
	if err := fixtures.WriteFile(os.Args[2], demo.BundleWithNodes(1, n)); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
