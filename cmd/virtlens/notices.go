package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"

	docs "github.com/neil1taylor/virtlens/docs/manual"
	"github.com/neil1taylor/virtlens/web"
)

// noticesCommand prints the third-party notices this binary carries: the Go modules (the page served at
// /docs/notices) and the browser packages of the web interface (served at /third-party-notices.txt).
func noticesCommand(args []string, stdout io.Writer) error {
	if len(args) > 0 {
		return errors.New("notices takes no arguments")
	}
	page, err := fs.ReadFile(docs.Files(), "notices.md")
	if err != nil {
		return err
	}
	if _, err := stdout.Write(page); err != nil {
		return err
	}
	var browser []byte
	if dist, err := web.Dist(); err == nil {
		browser, _ = fs.ReadFile(dist, "third-party-notices.txt")
	}
	if browser == nil {
		_, err = fmt.Fprintln(stdout, "\nThe notices of the web interface's browser packages are not in this build; build the web interface first (make web).")
		return err
	}
	_, err = fmt.Fprintf(stdout, "\n# Browser packages of the web interface\n\n%s", browser)
	return err
}
