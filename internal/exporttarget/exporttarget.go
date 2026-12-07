// Package exporttarget holds where a headless export goes: a directory (a
// mounted volume) or an S3-compatible bucket, and the rule for keeping only the
// newest files.
package exporttarget

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"sort"
	"time"

	"github.com/neil1taylor/virtlens/internal/export"
)

// Target is a place export files are kept.
type Target interface {
	// Put stores data under name. Nothing appears under name unless all of data
	// arrived, and an existing file of that name is replaced whole.
	Put(ctx context.Context, name string, data io.Reader) error
	// List names the files held, with no directory part.
	List(ctx context.Context) ([]string, error)
	// Delete removes one file.
	Delete(ctx context.Context, name string) error
}

// ErrTooManyObjects is what List returns, with the names read so far in the
// message, when a target holds more files than it will list.
var ErrTooManyObjects = errors.New("the listing is too long to prune safely")

// Publish stores one export and then keeps only the newest keep exports for the
// same cluster and layout. It returns the names it deleted. Old files go only
// after the new one is safely stored, and only names VirtLens wrote: a file
// with any other name is never listed for deletion, so notes or other reports
// kept beside the exports are safe. The file just written is never deleted,
// whatever the clock said when any file was named.
func Publish(ctx context.Context, t Target, name string, data []byte, keep int) ([]string, error) {
	return PublishWith(ctx, t, name, data, keep, nil)
}

// PublishWith is Publish that reports a problem it can live with through warn:
// a listing too long to read, after which the new file stays stored and nothing
// is deleted.
func PublishWith(ctx context.Context, t Target, name string, data []byte, keep int, warn func(string)) ([]string, error) {
	if keep < 1 {
		return nil, errors.New("keep must be at least 1")
	}
	if _, ok := export.ParseFileName(name); !ok {
		return nil, fmt.Errorf("%q is not a VirtLens export name, so retention could never clean it up", name)
	}
	if err := t.Put(ctx, name, bytes.NewReader(data)); err != nil {
		return nil, err
	}
	held, err := t.List(ctx)
	if errors.Is(err, ErrTooManyObjects) {
		if warn != nil {
			warn(fmt.Sprintf("stored %s, but %v, so no old export was deleted", name, err))
		}
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("stored %s but could not list the old exports to remove: %w", name, err)
	}
	newest, _ := export.ParseFileName(name)
	type file struct {
		name string
		at   time.Time
	}
	groups := map[string][]file{}
	for _, n := range held {
		f, ok := export.ParseFileName(n)
		if !ok || n == name {
			continue
		}
		key := f.Layout + "/" + f.Cluster
		groups[key] = append(groups[key], file{n, f.At})
	}
	var stale []string
	for key, files := range groups {
		sort.Slice(files, func(i, j int) bool {
			if !files[i].at.Equal(files[j].at) {
				return files[i].at.After(files[j].at)
			}
			return files[i].name > files[j].name
		})
		room := keep
		if key == newest.Layout+"/"+newest.Cluster {
			room-- // the new file takes one place and is never a candidate
		}
		for _, f := range files[min(room, len(files)):] {
			stale = append(stale, f.name)
		}
	}
	sort.Strings(stale)
	var deleted []string
	for _, n := range stale {
		if err := t.Delete(ctx, n); err != nil {
			return deleted, fmt.Errorf("stored %s but could not delete the old export %s: %w", name, n, err)
		}
		deleted = append(deleted, n)
	}
	return deleted, nil
}
