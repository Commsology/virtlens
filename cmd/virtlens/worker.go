package main

import (
	"log/slog"

	"github.com/neil1taylor/virtlens/internal/xlsxworker"
)

// workbookReader is what the server reads uploaded workbooks with: a child process of its own
// with its memory limited, where the system can limit it, and otherwise nil, which
// reads them in the server's process behind the counting check.
func workbookReader() xlsxworker.Runner {
	if xlsxworker.Limited {
		return xlsxworker.New()
	}
	slog.Warn("uploaded workbooks are read in the server's own process, behind the counting check: the child process and its memory limit are not applied on this platform")
	return nil
}
