package main

import (
	"fmt"
	"io"
	"strings"
)

// isPlaceholderAPIHost says whether entry is on the placeholder domain the plain Kubernetes manifest ships. example.com is
// reserved (RFC 2606), so no cluster answers there.
func isPlaceholderAPIHost(entry string) bool {
	host := strings.ToLower(entry)
	if i := strings.LastIndex(host, ":"); i >= 0 {
		host = host[:i]
	}
	return host == "example.com" || strings.HasSuffix(host, ".example.com")
}

// apiHostNotices are the lines the server prints at start-up about the API addresses people may sign in to, for plain
// --login only. A server that started with the manifest's placeholder is Ready and answers every probe, so the line
// is where an administrator who forgot to edit it finds out.
func apiHostNotices(o serveOptions) []string {
	if !o.login || o.clustersFile != "" {
		return nil
	}
	if o.allowedAPIHosts == "" {
		return []string{"virtlens: people may sign in to any API address they type (this server listens on this machine only)"}
	}
	var entries []string
	var placeholder []string
	for _, e := range strings.Split(o.allowedAPIHosts, ",") {
		if e = strings.TrimSpace(e); e != "" {
			entries = append(entries, e)
			if isPlaceholderAPIHost(e) {
				placeholder = append(placeholder, e)
			}
		}
	}
	lines := []string{"virtlens: people may sign in only to these API addresses: " + strings.Join(entries, ", ")}
	if len(placeholder) > 0 {
		lines = append(lines, "virtlens: WARNING: --allowed-api-hosts holds the placeholder "+strings.Join(placeholder, ", ")+
			", which no cluster answers on, so no one can sign in to it. Set it to your API server's host:port")
	}
	return lines
}

func printStartUp(w io.Writer, o serveOptions) {
	for _, l := range apiHostNotices(o) {
		_, _ = fmt.Fprintln(w, l)
	}
}
