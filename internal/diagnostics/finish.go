package diagnostics

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// finish writes the README and, last, the manifest. Both are always written: the
// limits keep room for them.
func (b *builder) finish(ctx context.Context) error {
	in, a := b.in, b.a
	var m Manifest
	m.Format, m.Tool, m.Version, m.Cluster = 1, "virtlens", in.Version, in.Cluster
	m.CreatedAt = in.At.UTC().Format("2006-01-02T15:04:05Z")
	m.Subject.Kind, m.Subject.Namespace, m.Subject.Name = in.Subject.Kind, in.Subject.Namespace, in.Subject.Name
	m.Scope.FullRead, m.Scope.Namespaces = b.snap.Scope.FullRead, b.snap.Scope.Namespaces
	m.Excluded = excluded
	m.Limits.Entries, m.Limits.EntryBytes, m.Limits.TotalBytes, m.Limits.LogLines = a.lim.Entries, a.lim.EntryBytes, a.lim.TotalBytes, a.lim.LogLines
	m.Parts = a.parts
	if err := a.write(ctx, a.fixed("README.txt"), []byte(b.readme(m))); err != nil {
		return err
	}
	body, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return a.write(ctx, a.fixed("manifest.json"), append(body, '\n'))
}

func (b *builder) readme(m Manifest) string {
	var w strings.Builder
	sub := string(m.Subject.Kind) + " " + strings.TrimPrefix(m.Subject.Namespace+"/"+m.Subject.Name, "/")
	fmt.Fprintf(&w, "VirtLens diagnostics bundle for %s\n\n", sub)
	fmt.Fprintf(&w, "Cluster: %s\nMade: %s by VirtLens %s\n\n", m.Cluster, m.CreatedAt, m.Version)
	if m.Scope.FullRead {
		w.WriteString("Built from what the person who downloaded it could read in every namespace, read with their own token.\n\n")
	} else {
		fmt.Fprintf(&w, "Built from what the person who downloaded it could read, read with their own token. They could read only these namespaces: %s.\nAnything outside them is not in the bundle.\n\n", strings.Join(m.Scope.Namespaces, ", "))
	}
	var in, short, logs int
	var sec strings.Builder
	for _, p := range m.Parts {
		isLog := strings.HasPrefix(p.Path, "logs/")
		if p.State == StateNotKnown {
			short++
			fmt.Fprintf(&sec, "  - %s (%s): %s\n", p.Path, p.What, p.Reason)
			continue
		}
		if p.State == StatePartial {
			fmt.Fprintf(&sec, "  - %s is incomplete: %s\n", p.Path, p.Reason)
		}
		if isLog {
			logs++
		}
		in++
	}
	w.WriteString("What is in it\n")
	for _, p := range m.Parts {
		if p.State != StateNotKnown {
			fmt.Fprintf(&w, "  - %s: %s\n", p.Path, p.What)
		}
	}
	if sec.Len() > 0 {
		w.WriteString("\nWhat is not in it, or not whole, and why\n" + sec.String())
	}
	if logs == 0 {
		w.WriteString("\nLogs: none are in this bundle; the reason is above.\n")
	}
	w.WriteString("\nWhat is never in it\n")
	for _, e := range m.Excluded {
		fmt.Fprintf(&w, "  - %s\n", e)
	}
	w.WriteString("\nNotes\n")
	w.WriteString("  - manifest.json, the last file, lists every part and its state: included, partial or not_known.\n")
	w.WriteString("  - Names are as the cluster holds them; nothing is renamed.\n")
	w.WriteString("  - Logs and events can hold sensitive data. Read the bundle before you send it on. They are left as the cluster gave them because they cannot be reliably redacted.\n")
	if m.Subject.Kind == Node {
		w.WriteString("  - This bundle names every pod and instance on the node that you may read, including those of other teams.\n")
	}
	fmt.Fprintf(&w, "  - A log holds the last %d lines at most, as the cluster gave them. Read it before you send it on: it holds whatever the software wrote.\n", m.Limits.LogLines)
	w.WriteString("  - VirtLens only reads. It changed nothing on the cluster to make this.\n")
	_ = in
	return w.String()
}
