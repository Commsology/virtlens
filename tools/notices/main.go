// Command notices writes docs/manual/notices.md, the third-party notices of the Go modules linked into the
// virtlens binary. Run it from the repository root: make notices.
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/neil1taylor/virtlens/internal/noticegen"
)

func main() {
	page, err := noticegen.Page(".")
	if err != nil {
		fmt.Fprintln(os.Stderr, "notices:", err)
		os.Exit(1)
	}
	if err := os.WriteFile(filepath.Join("docs", "manual", "notices.md"), []byte(page), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "notices:", err)
		os.Exit(1)
	}
}
