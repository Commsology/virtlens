package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/neil1taylor/virtlens/internal/workbookdiff"
)

const diffUsage = "usage: virtlens diff old.xlsx new.xlsx [-o diff.xlsx]"

// diffCommand compares two native workbooks by VM UID and prints what was added,
// removed and changed. With -o it also writes the same as a workbook. It reads
// two files and writes at most one, and never touches a cluster.
func diffCommand(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("diff", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var out string
	fs.StringVar(&out, "o", "", "also write the differences to this workbook (.xlsx)")
	// Flags may come after the two file names, as the usage line shows.
	var files []string
	for rest := args; ; {
		if err := fs.Parse(rest); err != nil {
			return err
		}
		if fs.NArg() == 0 {
			break
		}
		files = append(files, fs.Arg(0))
		rest = fs.Args()[1:]
	}
	if len(files) != 2 {
		return errors.New(diffUsage)
	}
	if out != "" {
		for _, in := range files {
			if sameFile(in, out) {
				return fmt.Errorf("-o names one of the workbooks being compared (%s); choose another file", in)
			}
		}
	}
	books := make([]*workbookdiff.Book, 2)
	for i, name := range files {
		b, err := workbookdiff.ReadFile(name)
		if err != nil {
			return fmt.Errorf("%s: %w", filepath.Base(name), err)
		}
		books[i] = b
	}
	res := workbookdiff.Compare(books[0], books[1])
	if out != "" {
		var buf bytes.Buffer
		if err := workbookdiff.WriteWorkbook(&buf, res); err != nil {
			return err
		}
		if err := writePrivate(out, buf.Bytes()); err != nil {
			return err
		}
	}
	return workbookdiff.WriteText(stdout, res, filepath.Base(files[0]), filepath.Base(files[1]))
}

// sameFile says whether two paths name the same file, existing or not yet.
func sameFile(a, b string) bool {
	if sa, err := os.Stat(a); err == nil {
		if sb, err := os.Stat(b); err == nil {
			return os.SameFile(sa, sb)
		}
	}
	aa, errA := filepath.Abs(a)
	bb, errB := filepath.Abs(b)
	return errA == nil && errB == nil && aa == bb
}

// writePrivate writes a file that only its owner may read, in place only when whole.
func writePrivate(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".virtlens-diff-*.tmp")
	if err != nil {
		return err
	}
	_, err = tmp.Write(data)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), path)
	}
	if err != nil {
		_ = os.Remove(tmp.Name())
	}
	return err
}
