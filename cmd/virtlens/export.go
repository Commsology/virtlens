package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"k8s.io/client-go/rest"

	"github.com/neil1taylor/virtlens/internal/access"
	"github.com/neil1taylor/virtlens/internal/collector"
	"github.com/neil1taylor/virtlens/internal/export"
	"github.com/neil1taylor/virtlens/internal/exporttarget"
	"github.com/neil1taylor/virtlens/internal/rbacrole"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// The names the S3 credentials are looked for under. They are never flags: a
// flag shows up in the process list and in the pod spec.
const (
	envS3AccessKey = "VIRTLENS_S3_ACCESS_KEY_ID"
	envS3SecretKey = "VIRTLENS_S3_SECRET_ACCESS_KEY"
	fileS3Access   = "access_key_id"
	fileS3Secret   = "secret_access_key"
)

const (
	podToken = "/var/run/secrets/kubernetes.io/serviceaccount/token"
	podCA    = "/var/run/secrets/kubernetes.io/serviceaccount/ca.crt"
)

type exportOptions struct {
	kubeconfig, kubeContext string
	inCluster               bool
	caFile, tokenFile       string
	layout                  string
	out, pvcDir             string
	keep                    int
	keepSet                 bool
	s3URL, s3Endpoint       string
	s3Region, s3CAFile      string
	s3CredentialsDir        string
	timeout, apiTimeout     time.Duration
	concurrency, burst      int
	qps                     float64
	rulesFile               string
}

// exportCommand reads the cluster once, builds one workbook and stores it. It
// is for a schedule: it asks nobody anything, changes nothing in the cluster,
// and exits non-zero with a plain message if any step fails. The file appears
// in its place only when it is whole.
func exportCommand(args []string, stdout, stderr io.Writer) error {
	o, err := parseExportFlags(args, stderr)
	if err != nil {
		return err
	}
	store, err := o.target(os.Getenv)
	if err != nil {
		return err
	}
	if err := applyRules(o.rulesFile, stderr); err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, o.timeout)
	defer cancel()
	return o.run(ctx, store, os.Getenv, time.Now, stdout, stderr)
}

func parseExportFlags(args []string, stderr io.Writer) (exportOptions, error) {
	fs := flag.NewFlagSet("export", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var o exportOptions
	d := collector.Defaults()
	fs.StringVar(&o.kubeconfig, "kubeconfig", "", "read the cluster with this kubeconfig's user")
	fs.StringVar(&o.kubeContext, "context", "", "with --kubeconfig: the context to use (default: the current context)")
	fs.BoolVar(&o.inCluster, "in-cluster", false, "run in a pod and read the cluster with the pod's own service account")
	fs.StringVar(&o.caFile, "ca-file", podCA, "with --in-cluster: the file holding the cluster's CA certificate")
	fs.StringVar(&o.tokenFile, "token-file", podToken, "with --in-cluster: the file holding the service account's token")
	rulesFlag(fs, &o.rulesFile)
	fs.StringVar(&o.layout, "layout", "native", "the workbook layout: native or rvtools")
	fs.StringVar(&o.out, "o", "", "write the workbook to this file (.xlsx)")
	fs.StringVar(&o.pvcDir, "pvc-dir", "", "write the workbook, named virtlens-<cluster>-<yyyymmdd-hhmm>[-rvtools].xlsx, into this existing directory (a mounted volume)")
	fs.IntVar(&o.keep, "keep", 12, "with --pvc-dir or --s3-url: keep this many newest exports per cluster and layout, and delete older files that carry VirtLens's own file name pattern")
	fs.StringVar(&o.s3URL, "s3-url", "", "upload the workbook to s3://<bucket>/<prefix>; the credentials come from "+envS3AccessKey+" and "+envS3SecretKey+" or --s3-credentials-dir, never from flags")
	fs.StringVar(&o.s3Endpoint, "s3-endpoint", "", "with --s3-url: the https address of the S3-compatible service, for example https://s3.eu-de.cloud-object-storage.appdomain.cloud")
	fs.StringVar(&o.s3Region, "s3-region", "", "with --s3-url: the service's region name (empty: ask the service)")
	fs.StringVar(&o.s3CAFile, "s3-ca-file", "", "with --s3-url: a CA certificate to trust besides the system's")
	fs.StringVar(&o.s3CredentialsDir, "s3-credentials-dir", "", "with --s3-url: a directory (a mounted Secret) holding the files "+fileS3Access+" and "+fileS3Secret)
	fs.DurationVar(&o.timeout, "timeout", 10*time.Minute, "give up on the whole export after this long")
	fs.DurationVar(&o.apiTimeout, "api-timeout", 60*time.Second, "give up on one read of the cluster after this long")
	fs.IntVar(&o.concurrency, "concurrency", d.Concurrency, "list calls to the cluster in flight at once")
	fs.Float64Var(&o.qps, "qps", float64(d.QPS), "client-side limit on requests per second to the cluster")
	fs.IntVar(&o.burst, "burst", d.Burst, "client-side burst of requests to the cluster")
	if err := fs.Parse(args); err != nil {
		return o, err
	}
	fs.Visit(func(f *flag.Flag) { o.keepSet = o.keepSet || f.Name == "keep" })
	return o, o.validate()
}

func (o exportOptions) validate() error {
	count := func(set ...bool) (n int) {
		for _, s := range set {
			if s {
				n++
			}
		}
		return n
	}
	switch n := count(o.kubeconfig != "", o.inCluster); {
	case n == 0:
		return errors.New("export needs a source: --kubeconfig <file> or --in-cluster")
	case n > 1:
		return errors.New("export takes only one of --kubeconfig and --in-cluster")
	}
	switch n := count(o.out != "", o.pvcDir != "", o.s3URL != ""); {
	case n == 0:
		return errors.New("export needs a target: -o <file.xlsx>, --pvc-dir <directory> or --s3-url s3://<bucket>/<prefix>")
	case n > 1:
		return errors.New("export takes only one of -o, --pvc-dir and --s3-url")
	}
	if o.layout != "native" && o.layout != "rvtools" {
		return fmt.Errorf("unknown layout %q; use native or rvtools", o.layout)
	}
	if o.keep < 1 {
		return errors.New("--keep must be at least 1")
	}
	if o.timeout <= 0 || o.apiTimeout <= 0 || o.concurrency < 1 || o.qps <= 0 || o.burst < 1 {
		return errors.New("--timeout, --api-timeout, --concurrency, --qps and --burst must be greater than zero")
	}
	if o.keepSet && o.out != "" {
		return errors.New("--keep applies to --pvc-dir and --s3-url, not to -o: a file named with -o is replaced, never counted")
	}
	if o.out != "" && !strings.EqualFold(filepath.Ext(o.out), ".xlsx") {
		return fmt.Errorf("-o must name an .xlsx file, got %q", o.out)
	}
	if o.s3URL == "" {
		for flagName, set := range map[string]bool{"--s3-endpoint": o.s3Endpoint != "", "--s3-region": o.s3Region != "", "--s3-ca-file": o.s3CAFile != "", "--s3-credentials-dir": o.s3CredentialsDir != ""} {
			if set {
				return fmt.Errorf("%s only applies together with --s3-url", flagName)
			}
		}
		return nil
	}
	if o.s3Endpoint == "" {
		return errors.New("--s3-url needs --s3-endpoint, the https address of the service")
	}
	if u, err := url.Parse(o.s3Endpoint); err != nil || u.Scheme != "https" || u.Host == "" {
		return errors.New("--s3-endpoint must be an https address: the export is sent over a verified TLS connection only")
	}
	if _, _, err := splitS3URL(o.s3URL); err != nil {
		return err
	}
	return nil
}

func splitS3URL(raw string) (bucket, prefix string, err error) {
	u, perr := url.Parse(raw)
	if perr != nil || u.Scheme != "s3" || u.Host == "" || u.RawQuery != "" || u.Fragment != "" {
		return "", "", fmt.Errorf("--s3-url must look like s3://<bucket>/<prefix>, got %q", raw)
	}
	return u.Host, strings.Trim(u.Path, "/"), nil
}

// s3Credentials reads the access and secret keys from the mounted Secret
// directory when one is named, and otherwise from the environment.
func s3Credentials(dir string, getenv func(string) string) (access, secret string, err error) {
	if dir != "" {
		read := func(name string) (string, error) {
			b, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil {
				return "", fmt.Errorf("--s3-credentials-dir %s must hold the files %s and %s: %w", dir, fileS3Access, fileS3Secret, err)
			}
			return strings.TrimSpace(string(b)), nil
		}
		if access, err = read(fileS3Access); err != nil {
			return "", "", err
		}
		if secret, err = read(fileS3Secret); err != nil {
			return "", "", err
		}
	} else {
		access, secret = getenv(envS3AccessKey), getenv(envS3SecretKey)
	}
	if access == "" || secret == "" {
		return "", "", fmt.Errorf("the S3 credentials are missing: set %s and %s, or mount a Secret and name its directory with --s3-credentials-dir", envS3AccessKey, envS3SecretKey)
	}
	return access, secret, nil
}

// destination is a Target and the words that say where it is.
type destination struct {
	exporttarget.Target
	where  string
	retain bool   // whether --keep applies
	fixed  string // for -o: the one file name to write
}

func (o exportOptions) target(getenv func(string) string) (destination, error) {
	switch {
	case o.out != "":
		d, err := exporttarget.NewDir(filepath.Dir(o.out))
		if err != nil {
			return destination{}, err
		}
		return destination{Target: d, where: o.out, fixed: filepath.Base(o.out)}, nil
	case o.pvcDir != "":
		d, err := exporttarget.NewDir(o.pvcDir)
		if err != nil {
			return destination{}, err
		}
		return destination{Target: d, where: o.pvcDir, retain: true}, nil
	}
	bucket, prefix, err := splitS3URL(o.s3URL)
	if err != nil {
		return destination{}, err
	}
	accessKey, secretKey, err := s3Credentials(o.s3CredentialsDir, getenv)
	if err != nil {
		return destination{}, err
	}
	var ca []byte
	if o.s3CAFile != "" {
		if ca, err = os.ReadFile(o.s3CAFile); err != nil {
			return destination{}, fmt.Errorf("cannot read --s3-ca-file: %w", err)
		}
	}
	s3, err := exporttarget.NewS3(exporttarget.S3Options{
		Endpoint: o.s3Endpoint, Region: o.s3Region, Bucket: bucket, Prefix: prefix,
		AccessKey: accessKey, SecretKey: secretKey, CAPEM: ca,
	})
	if err != nil {
		return destination{}, err
	}
	where := "s3://" + bucket
	if prefix != "" {
		where += "/" + prefix
	}
	return destination{Target: s3, where: where, retain: true}, nil
}

// credentials is how this run signs in, and the name it gives the cluster when
// the cluster does not name itself.
func (o exportOptions) credentials(getenv func(string) string) (*rest.Config, string, error) {
	if !o.inCluster {
		kc, err := access.LoadKubeconfigFile(o.kubeconfig)
		if err != nil {
			return nil, "", err
		}
		name := o.kubeContext
		if name == "" {
			name = kc.Current()
		}
		return kc.Config(name)
	}
	host, port := getenv("KUBERNETES_SERVICE_HOST"), getenv("KUBERNETES_SERVICE_PORT")
	if host == "" || port == "" {
		return nil, "", errors.New("--in-cluster must run inside a pod: KUBERNETES_SERVICE_HOST and KUBERNETES_SERVICE_PORT are not set")
	}
	ca, err := os.ReadFile(o.caFile)
	if err != nil {
		return nil, "", fmt.Errorf("--in-cluster could not read the cluster CA from %s (see --ca-file): %w", o.caFile, err)
	}
	token, err := os.ReadFile(o.tokenFile)
	if err != nil {
		return nil, "", fmt.Errorf("--in-cluster could not read the service account token from %s (see --token-file): %w", o.tokenFile, err)
	}
	return access.TokenConfig("https://"+net.JoinHostPort(host, port), string(token), ca)
}

func (o exportOptions) run(ctx context.Context, dest destination, getenv func(string) string, now func() time.Time, stdout, stderr io.Writer) error {
	cfg, fallback, err := o.credentials(getenv)
	if err != nil {
		return err
	}
	user, err := access.Identify(ctx, cfg)
	if err != nil {
		return fmt.Errorf("could not sign in to the cluster: %w", err)
	}
	reader := collector.New(collector.Options{Concurrency: o.concurrency, QPS: float32(o.qps), Burst: o.burst, RequestTimeout: o.apiTimeout})
	full, err := reader.CanReadEverything(ctx, cfg)
	if err != nil {
		return fmt.Errorf("could not check what %s may read: %w", user.Name, err)
	}
	if !full {
		_, _ = fmt.Fprintf(stderr, "warning: %s may not list every kind VirtLens reads in every namespace, so the workbook holds only what it may read (see the Issues sheet; `virtlens rbac` prints a role that grants it all)\n", user.Name)
	}
	snap, err := reader.Collect(ctx, cfg, full)
	if err != nil {
		return fmt.Errorf("could not read the cluster: %w", err)
	}
	at := now().UTC()
	info := export.Info{User: user.Name, Version: version, At: at, ClusterFallback: fallback}
	build, fileName := export.Workbook, export.FileName
	if o.layout == "rvtools" {
		build, fileName = export.RVToolsWorkbook, export.RVToolsFileName
	}
	var buf bytes.Buffer
	if err := build(&buf, snap, info); err != nil {
		return fmt.Errorf("could not build the workbook: %w", err)
	}
	return o.store(ctx, dest, fileName(export.ClusterOf(snap, fallback).Name, at), buf.Bytes(), snap, stdout, stderr)
}

func (o exportOptions) store(ctx context.Context, dest destination, name string, data []byte, snap *snapshot.Snapshot, stdout, stderr io.Writer) error {
	var deleted []string
	if dest.retain {
		var err error
		if deleted, err = exporttarget.PublishWith(ctx, dest.Target, name, data, o.keep, func(m string) { _, _ = fmt.Fprintln(stderr, "warning:", m) }); err != nil {
			return err
		}
	} else {
		name = dest.fixed
		if err := dest.Put(ctx, name, bytes.NewReader(data)); err != nil {
			return err
		}
	}
	if n := len(snap.Missing) + len(snap.Scope.Refusals); n > 0 {
		_, _ = fmt.Fprintf(stderr, "warning: %d kinds were not served or were refused; the workbook's Issues sheet lists them\n", n)
	}
	for _, d := range deleted {
		_, _ = fmt.Fprintf(stderr, "removed the old export %s\n", d)
	}
	if dest.fixed != "" {
		_, err := fmt.Fprintf(stdout, "wrote %s (%d bytes)\n", dest.where, len(data))
		return err
	}
	_, err := fmt.Fprintf(stdout, "wrote %s/%s (%d bytes)\n", strings.TrimSuffix(dest.where, "/"), name, len(data))
	return err
}

// rbacCommand prints the cluster role a report account needs, generated from
// the kinds VirtLens reads.
func rbacCommand(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("rbac", flag.ContinueOnError)
	fs.SetOutput(stderr)
	name := fs.String("name", "virtlens-report", "the cluster role's name")
	rulesOnly := fs.Bool("rules-only", false, "print only the rules list, for the Helm chart's template")
	withCheckups := fs.Bool("include-checkups", false, "also let the role read ConfigMaps and Jobs, which only the checkups read; left out by default so that the role does not read every ConfigMap of a cluster while the checkups are off")
	checkupsOnly := fs.Bool("checkups-only", false, "with --rules-only: print only the rules for ConfigMaps and Jobs, for the Helm chart's template")
	if err := fs.Parse(args); err != nil {
		return err
	}
	var out []byte
	var err error
	switch {
	case *checkupsOnly && !*rulesOnly:
		return errors.New("--checkups-only goes with --rules-only")
	case *checkupsOnly:
		out, err = rbacrole.OptionalRulesYAML(snapshot.Kinds())
	case *rulesOnly:
		out, err = rbacrole.RulesYAML(snapshot.Kinds())
	default:
		out, err = rbacrole.YAMLWith(*name, snapshot.Kinds(), *withCheckups)
	}
	if err != nil {
		return err
	}
	_, err = stdout.Write(out)
	return err
}
