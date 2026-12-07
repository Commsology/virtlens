package diagnostics

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"
)

// reservedEntries are the two files written last, README.txt and manifest.json:
// the limits never leave them out.
const reservedEntries = 2

// archive writes one gzipped tar a file at a time and keeps the limits. Every
// file is a regular file under one directory; its name is built here from words
// this package chose and names cleaned by clean, never from a cluster's text.
type archive struct {
	zw      *gzip.Writer
	tw      *tar.Writer
	top     string
	at      time.Time
	lim     Limits
	entries int
	total   int64
	used    map[string]bool
	parts   []Part
}

func newArchive(w io.Writer, top string, at time.Time, lim Limits) *archive {
	zw := gzip.NewWriter(w)
	return &archive{zw: zw, tw: tar.NewWriter(zw), top: top, at: at, lim: lim, used: map[string]bool{}}
}

// reserve is the room kept for the README and the manifest: they list every
// part, so they grow with the parts, which are few.
func (a *archive) reserve() int64 { return min(a.lim.TotalBytes/4, 64<<10) }

// room is the most one more data file may hold.
func (a *archive) room() int64 {
	return max(0, min(a.lim.EntryBytes, a.lim.TotalBytes-a.reserve()-a.total))
}

// full says why no further data file fits, or "".
func (a *archive) full() string {
	switch {
	case a.entries >= a.lim.Entries-reservedEntries:
		return fmt.Sprintf("the bundle's limit of %d files was reached", a.lim.Entries)
	case a.room() == 0:
		return fmt.Sprintf("the bundle's size limit of %d bytes was reached", a.lim.TotalBytes)
	}
	return ""
}

// name makes a file name below the top directory that has not been used: base is
// cleaned, and a name already taken gets a number.
func (a *archive) name(dir, base, ext string) string {
	stem := clean(base, 80)
	name := dir + "/" + stem + ext
	for i := 2; a.used[name]; i++ {
		name = fmt.Sprintf("%s/%s-%d%s", dir, stem, i, ext)
	}
	a.used[name] = true
	return name
}

// fixed claims a name this package chose itself.
func (a *archive) fixed(name string) string {
	a.used[name] = true
	return name
}

// write adds one file and flushes it, so the bytes reach the reader before the
// next part is read. The caller has checked the limits.
func (a *archive) write(ctx context.Context, rel string, body []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := a.tw.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: a.top + "/" + rel, Size: int64(len(body)), Mode: 0o644, ModTime: a.at, Format: tar.FormatPAX}); err != nil {
		return err
	}
	if _, err := a.tw.Write(body); err != nil {
		return err
	}
	a.entries++
	a.total += int64(len(body))
	if err := a.tw.Flush(); err != nil {
		return err
	}
	return a.zw.Flush()
}

func (a *archive) close() error {
	if err := a.tw.Close(); err != nil {
		return err
	}
	return a.zw.Close()
}

// notKnown lists a part that has no file, with the reason.
func (a *archive) notKnown(rel, what, reason string) {
	a.parts = append(a.parts, Part{Path: rel, What: what, State: StateNotKnown, Reason: reason})
}

// put writes a part's file when it fits and lists it.
func (a *archive) put(ctx context.Context, rel, what string, body []byte, state, reason string) error {
	if why := a.full(); why != "" {
		a.notKnown(rel, what, why)
		return nil
	}
	if int64(len(body)) > a.room() {
		a.notKnown(rel, what, fmt.Sprintf("it is %d bytes, over the limit of %d bytes for one file", len(body), a.room()))
		return nil
	}
	if err := a.write(ctx, rel, body); err != nil {
		return err
	}
	a.parts = append(a.parts, Part{Path: rel, What: what, State: state, Bytes: int64(len(body)), Reason: reason})
	return nil
}

// object writes one object as JSON.
func (a *archive) object(ctx context.Context, rel, what string, v any) error {
	body, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return a.put(ctx, rel, what, append(body, '\n'), StateIncluded, "")
}

// list writes a list of objects as a JSON array. A list too long for the room is
// cut after the objects that fit, and says how many of how many. A note makes
// the part partial even when every object fit.
func (a *archive) list(ctx context.Context, rel, what string, items []any, note string) error {
	if why := a.full(); why != "" {
		a.notKnown(rel, what, why)
		return nil
	}
	budget := a.room()
	body := []byte("[")
	kept := 0
	for i, it := range items {
		enc, err := json.MarshalIndent(it, "  ", "  ")
		if err != nil {
			return err
		}
		sep := ",\n  "
		if i == 0 {
			sep = "\n  "
		}
		if int64(len(body)+len(sep)+len(enc))+2 > budget {
			break
		}
		body = append(append(body, sep...), enc...)
		kept++
	}
	if kept > 0 {
		body = append(body, '\n')
	}
	body = append(body, "]\n"...)
	if kept < len(items) {
		if kept == 0 {
			a.notKnown(rel, what, fmt.Sprintf("the first of its %d objects is over the limit of %d bytes for one file", len(items), budget))
			return nil
		}
		cut := fmt.Sprintf("%d of %d objects; the rest were left out for the size limit of %d bytes for one file", kept, len(items), budget)
		if note != "" {
			cut = note + "; " + cut
		}
		return a.put(ctx, rel, what, body, StatePartial, cut)
	}
	if note != "" {
		return a.put(ctx, rel, what, body, StatePartial, note)
	}
	return a.put(ctx, rel, what, body, StateIncluded, "")
}

// clean turns text a cluster chose into a file name element: letters, digits,
// dot, dash and underscore, nothing that starts with a dot or a dash, at most n
// characters, never empty. It holds no slash, so it is one path element and never "..".
func clean(s string, n int) string {
	var b strings.Builder
	dash := false
	for _, r := range s {
		if r < 0x80 && (r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '.' || r == '-' || r == '_') {
			b.WriteRune(r)
			dash = false
			continue
		}
		if !dash {
			b.WriteByte('-')
			dash = true
		}
	}
	out := b.String()
	out = strings.TrimLeft(out, ".-")
	if len(out) > n {
		out = strings.TrimRight(out[:n], ".-")
	}
	if out == "" {
		return "unnamed"
	}
	return out
}
