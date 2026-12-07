package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/neil1taylor/virtlens/internal/access"
	"github.com/neil1taylor/virtlens/internal/collector"
	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/metrics"
	"github.com/neil1taylor/virtlens/internal/metricsread"
	"github.com/neil1taylor/virtlens/internal/objectgraph"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"k8s.io/client-go/rest"
)

// recorder remembers the sample the capture read, to say what happened to it.
type recorder struct {
	r    fixtures.MetricsReader
	last *metrics.Sample
}

func (c *recorder) Sample(ctx context.Context, cfg *rest.Config, snap *snapshot.Snapshot) *metrics.Sample {
	c.last = c.r.Sample(ctx, cfg, snap)
	return c.last
}

// capture reads a cluster with the kubeconfig's own credentials, sanitises
// what it read and writes a fixture bundle. Nothing unsanitised is written.
func capture(args []string, stderr io.Writer) error {
	fs := flag.NewFlagSet("capture", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var kubeconfig, kubeContext, out string
	var apiTimeout time.Duration
	fs.StringVar(&kubeconfig, "kubeconfig", "", "the kubeconfig whose user reads the cluster (required)")
	fs.StringVar(&kubeContext, "context", "", "the context to use (default: the current context)")
	fs.StringVar(&out, "o", "", "the fixture bundle to write, for example fixtures/mycluster-2026-11-21.tar.gz (required)")
	var po serveOptions
	prometheusFlags(fs, &po)
	fs.DurationVar(&apiTimeout, "api-timeout", 60*time.Second, "give up on one read of the cluster after this long")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if kubeconfig == "" || out == "" {
		return errors.New("capture needs --kubeconfig <file> and -o <bundle.tar.gz>")
	}
	if apiTimeout <= 0 {
		return errors.New("--api-timeout must be greater than zero")
	}
	kc, err := access.LoadKubeconfigFile(kubeconfig)
	if err != nil {
		return err
	}
	name := kubeContext
	if name == "" {
		name = kc.Current()
	}
	cfg, cluster, err := kc.Config(name)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	col := collector.New(collector.Options{RequestTimeout: apiTimeout})
	popts, err := prometheusOptions(po)
	if err != nil {
		return err
	}
	popts.KeepRaw = true
	rec := &recorder{r: metricsread.New(metrics.NewFetcher(popts))}
	raw, id, err := fixtures.Capture(ctx, col, cfg, fixtures.CaptureInfo{ClusterName: cluster, VirtLensVersion: version, Metrics: rec, ObjectGraph: objectgraph.Reader{}})
	if err != nil {
		return fmt.Errorf("capture failed: %w", err)
	}
	clean, err := fixtures.Sanitise(raw, id)
	if err != nil {
		return err
	}
	if err := fixtures.WriteFile(out, clean); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(stderr, "wrote %s: sanitisation version %d, %d kinds, %d VMs, read as %s\n",
		out, clean.Meta.SanitisationVersion, len(clean.Lists), len(clean.Snapshot().VMs()), readAs(clean.Meta.FullRead))
	graphs := 0
	for key := range clean.Subresources {
		if strings.HasSuffix(key, "/objectgraph") {
			graphs++
		}
	}
	if graphs > 0 {
		_, _ = fmt.Fprintf(stderr, "captured %d object graphs\n", graphs)
	} else {
		_, _ = fmt.Fprintln(stderr, "no object graph captured: the cluster serves none (its ObjectGraph feature gate is off, or the user may not read it)")
	}
	if len(clean.Prometheus) > 0 {
		_, _ = fmt.Fprintf(stderr, "captured %d Prometheus answers (metrics state: %s)\n", len(clean.Prometheus), rec.last.State)
	} else {
		_, _ = fmt.Fprintf(stderr, "no metrics captured: %s\n", rec.last.Reason)
	}
	_, _ = fmt.Fprintln(stderr, "Before committing it, run: tools/check-fixture.sh", out, "<file of the real names, domains, IPs and IDs it must not contain>")
	return nil
}

func readAs(full bool) string {
	if full {
		return "a full-read user"
	}
	return "a limited user (only that user's namespaces)"
}
