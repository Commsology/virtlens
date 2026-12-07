// Command virtlens is a read-only inventory, health and reporting tool for
// OpenShift Virtualization.
package main

import (
	"context"
	"crypto/x509"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/neil1taylor/virtlens/internal/access"
	"github.com/neil1taylor/virtlens/internal/auditlog"
	"github.com/neil1taylor/virtlens/internal/collector"
	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/guest"
	"github.com/neil1taylor/virtlens/internal/httpapi"
	"github.com/neil1taylor/virtlens/internal/metrics"
	"github.com/neil1taylor/virtlens/internal/metricsread"
	"github.com/neil1taylor/virtlens/internal/objectgraph"
	"github.com/neil1taylor/virtlens/internal/reports"
	"github.com/neil1taylor/virtlens/internal/session"
	"github.com/neil1taylor/virtlens/internal/snapcache"
	"github.com/neil1taylor/virtlens/internal/updatecheck"
	"github.com/neil1taylor/virtlens/internal/xlsxworker"
	"github.com/neil1taylor/virtlens/web"
)

// Set at build time with -ldflags "-X main.version=...".
var (
	version = "dev"
	commit  = "unknown"
	date    = "unknown"
)

// stdin is where the workbook child reads its file from; a test replaces it.
var stdin io.Reader = os.Stdin

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "virtlens:", err)
		os.Exit(1)
	}
}

func run(args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		return errors.New("usage: virtlens serve|mcp|capture|export|diff|rbac|check-cel|healthcheck|notices|version")
	}
	switch args[0] {
	case xlsxworker.Subcommand: // the child that reads an uploaded workbook; not for people
		if code := xlsxworker.Main(args[1:], stdin, stdout); code != 0 {
			return fmt.Errorf("the workbook could not be read (status %d)", code)
		}
		return nil
	case "version":
		_, err := fmt.Fprintf(stdout, "virtlens %s (commit %s, built %s)\n", version, commit, date)
		return err
	case "notices":
		return noticesCommand(args[1:], stdout)
	case "serve":
		return serve(args[1:], stderr)
	case "capture":
		return capture(args[1:], stderr)
	case "export":
		return exportCommand(args[1:], stdout, stderr)
	case "rbac":
		return rbacCommand(args[1:], stdout, stderr)
	case "diff":
		return diffCommand(args[1:], stdout, stderr)
	case "mcp":
		return mcpCommand(args[1:], os.Stdin, stdout, stderr)
	case "healthcheck":
		return healthcheck(args[1:], stderr)
	case "check-cel":
		return checkCEL(args[1:], stdout, stderr)
	default:
		return fmt.Errorf("unknown command %q (want serve, mcp, capture, export, diff, rbac, check-cel, healthcheck, notices or version)", args[0])
	}
}

type serveOptions struct {
	bind, kubeconfig, kubeContext, fixture string
	port                                   int
	demo, login, inCluster                 bool
	updateCheck                            bool
	loginRate, maxSessions                 int
	loginRateTotal                         int
	allowedAPIHosts                        string
	refresh, apiTimeout                    time.Duration
	namespaces, rulesFile                  string
	caFile                                 string
	prometheusURL, prometheusTenancyURL    string
	lokiURL, lokiCAFile                    string
	prometheusCAFile, alertmanagerURL      string
	metricsTimeout                         time.Duration
	usageTTL, usageTimeout                 time.Duration
	report                                 reports.Settings
	metricsNamespaces                      int
	concurrency, burst                     int
	qps                                    float64
	refreshRate                            int
	migrationMemory                        int
	checkups                               checkupOptions
	// Several clusters: the file that lists them (with --login), or several
	// contexts of the --kubeconfig file.
	clustersFile           string
	allContexts            bool
	clusterTimeout         time.Duration
	maxSessionsPerCluster  int
	maxSnapshotMemory      int
	maxObjectsPerKind      int
	maxObjects             int
	maxEventObjects        int
	maxSnapshotSize        int
	maxTokensPerUser       int
	tokenLookups           int
	tokenLookupsPerAddress int

	// snapshotBudget is the pod-wide limit on snapshot memory, shared by the caches of one server: the limit of one
	// cluster times the number of clusters. Nil sets none.
	snapshotBudget *snapcache.Budget
}

// parseServe reads the flags of `virtlens serve` and applies every check that needs no cluster, no file and no
// listener, so a test can ask whether a set of flags would be refused.
func parseServe(args []string, stderr io.Writer) (serveOptions, error) {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var o serveOptions
	fs.StringVar(&o.bind, "bind", "127.0.0.1", "address to listen on")
	fs.IntVar(&o.port, "port", 8080, "port to listen on")
	fs.BoolVar(&o.demo, "demo", false, "serve a seeded sample cluster")
	fs.StringVar(&o.fixture, "fixture", "", "serve this fixture bundle read-only, like --demo (loopback only)")
	fs.BoolVar(&o.login, "login", false, "show a sign-in page where each user signs in with a token or kubeconfig")
	fs.BoolVar(&o.inCluster, "in-cluster", false, "run in a pod: each request carries the user's token (X-Forwarded-Access-Token from the sidecar on loopback, or Authorization: Bearer); no sign-in page")
	fs.StringVar(&o.caFile, "ca-file", "/var/run/secrets/kubernetes.io/serviceaccount/ca.crt", "with --in-cluster: the file holding the cluster's CA certificate")
	prometheusFlags(fs, &o)
	lokiFlags(fs, &o)
	reportFlags(fs, &o)
	checkupFlags(fs, &o)
	rulesFlag(fs, &o.rulesFile)
	fs.IntVar(&o.loginRate, "login-rate", httpapi.DefaultLoginsPerMinute, "with --login: sign-in attempts allowed per minute from one client address; with --in-cluster: times one rejected token may be tried per minute before VirtLens stops asking the cluster about it")
	fs.IntVar(&o.loginRateTotal, "login-rate-total", httpapi.DefaultTotalLoginsPerMinute, "with --login: sign-in attempts allowed per minute from all client addresses together, so that many addresses cannot add up to many attempts")
	fs.StringVar(&o.allowedAPIHosts, "allowed-api-hosts", "", "with plain --login (no --clusters-file): the API addresses people may sign in to, as host or host:port (port 443 when none), comma-separated. Required when --bind is not loopback, so the sign-in page cannot be used to reach other hosts")
	fs.IntVar(&o.maxSessions, "max-sessions", httpapi.DefaultMaxSessions, "with --login or --in-cluster: most sessions or tokens live at once")
	fs.StringVar(&o.kubeconfig, "kubeconfig", "", "single-user mode: use this kubeconfig, no sign-in page, loopback only")
	fs.StringVar(&o.kubeContext, "context", "", "with --kubeconfig: the context to use (default: the current context); several, comma-separated, serve several clusters, each as <context> or <context>=<name>")
	fs.BoolVar(&o.allContexts, "all-contexts", false, "with --kubeconfig: serve every context of the file as a cluster, named by its context (a name that is not a valid cluster name must be given with --context <context>=<name>)")
	fs.StringVar(&o.clustersFile, "clusters-file", "", "with --login: a file listing the clusters this VirtLens serves (name, apiUrl, ca or caFile); each user signs in to each cluster with their own token. The file holds no credentials")
	fs.DurationVar(&o.clusterTimeout, "cluster-timeout", httpapi.DefaultClusterTimeout, "with several clusters: how long the all-clusters view waits for one cluster before showing it as not answering")
	fs.IntVar(&o.maxSessionsPerCluster, "max-sessions-per-cluster", httpapi.DefaultMaxSessionsPerCluster, "with several clusters: most sessions of one cluster live at once")
	fs.IntVar(&o.maxSnapshotMemory, "max-snapshot-memory", httpapi.DefaultMaxSnapshotBytes>>20, "most memory, in MiB, that the snapshots of one cluster may hold (an estimate). With several clusters a new sign-in to a cluster over it is refused. In every mode the snapshots of the whole server may hold this much for each cluster served; a person whose first snapshot would pass that is told VirtLens is busy; people already served are not affected")
	fs.IntVar(&o.maxTokensPerUser, "max-tokens-per-user", httpapi.DefaultMaxTokensPerUser, "with --in-cluster: most tokens of one user name held at once; a user who presents more has the least recently used of their own let go")
	fs.IntVar(&o.tokenLookups, "token-lookups-per-minute", httpapi.DefaultTokenLookupsPerMinute, "with --in-cluster: times a minute, from all callers together, a token not seen before is checked with the cluster; over it the request answers 429")
	fs.IntVar(&o.tokenLookupsPerAddress, "token-lookups-per-address", httpapi.DefaultTokenLookupsPerAddress, "with --in-cluster: the same, from one caller address (behind the sign-in proxy or the console plugin every caller has the one address of that proxy)")
	d := collector.Defaults()
	fs.IntVar(&o.maxObjectsPerKind, "max-objects-per-kind", d.MaxObjectsPerKind, "most objects of one kind one snapshot may hold; a kind with more is not kept and is shown as not complete, never cut short")
	fs.IntVar(&o.maxObjects, "max-objects", d.MaxObjects, "most objects of all kinds together one snapshot may hold; the kind that goes over is not kept and is shown as not complete")
	fs.IntVar(&o.maxEventObjects, "max-event-objects", d.MaxEventObjects, "most Events one snapshot may hold, counted after the events the Events table would drop (other kinds, older than a day) are dropped; Events have their own higher limit because a busy cluster holds many")
	fs.IntVar(&o.maxSnapshotSize, "max-snapshot-size", int(d.MaxSnapshotBytes>>20), "most memory, in MiB, that one read of a cluster may hold (an estimate of the objects read); the kind that takes a read past it is not kept and is shown as not complete. Every snapshot held can use this much, so the worst case is --max-sessions times it; --max-snapshot-memory limits new sign-ins to a cluster when its snapshots hold too much")
	fs.DurationVar(&o.refresh, "refresh", 60*time.Second, "how often a snapshot in use is read again in the background")
	fs.DurationVar(&o.apiTimeout, "api-timeout", 60*time.Second, "give up on one read of the cluster after this long")
	fs.StringVar(&o.namespaces, "namespaces", "", "plain Kubernetes: the namespaces a user without cluster-wide rights is read in, comma-separated (OpenShift uses the user's projects)")
	fs.IntVar(&o.concurrency, "concurrency", d.Concurrency, "list calls to the cluster in flight at once")
	fs.Float64Var(&o.qps, "qps", float64(d.QPS), "client-side limit on requests per second to the cluster")
	fs.IntVar(&o.burst, "burst", d.Burst, "client-side burst of requests to the cluster")
	fs.IntVar(&o.refreshRate, "refresh-rate", httpapi.DefaultRefreshesPerMinute, "how many times one session may press Refresh in a minute")
	fs.BoolVar(&o.updateCheck, "update-check", false, "once a day, ask the project's public releases page on GitHub whether a newer VirtLens exists, and say so in the status. Sends nothing about you or the cluster. Off by default")
	fs.IntVar(&o.migrationMemory, "migration-check-memory", httpapi.DefaultMemory>>20, "most memory, in MiB, that uploaded RVTools files and their reports may hold across all sessions")
	if err := fs.Parse(args); err != nil {
		return o, err
	}
	if o.loginRate < 1 || o.maxSessions < 1 {
		return o, errors.New("--login-rate and --max-sessions must each be at least 1")
	}
	if o.loginRateTotal < 1 {
		return o, errors.New("--login-rate-total must be at least 1")
	}
	for flagName, bad := range map[string]bool{
		"--refresh": o.refresh <= 0, "--api-timeout": o.apiTimeout <= 0, "--concurrency": o.concurrency < 1,
		"--cluster-timeout": o.clusterTimeout <= 0, "--max-sessions-per-cluster": o.maxSessionsPerCluster < 1, "--max-snapshot-memory": o.maxSnapshotMemory < 1,
		"--max-tokens-per-user": o.maxTokensPerUser < 1, "--token-lookups-per-minute": o.tokenLookups < 1, "--token-lookups-per-address": o.tokenLookupsPerAddress < 1, "--max-event-objects": o.maxEventObjects < 1, "--max-snapshot-size": o.maxSnapshotSize < 1, "--max-objects-per-kind": o.maxObjectsPerKind < 1, "--max-objects": o.maxObjects < 1, "--qps": o.qps <= 0, "--metrics-timeout": o.metricsTimeout <= 0, "--usage-ttl": o.usageTTL <= 0, "--usage-timeout": o.usageTimeout <= 0, "--metrics-namespaces": o.metricsNamespaces < 1, "--burst": o.burst < 1, "--refresh-rate": o.refreshRate < 1, "--migration-check-memory": o.migrationMemory < 1,
	} {
		if bad {
			return o, fmt.Errorf("%s must be greater than zero", flagName)
		}
	}
	if err := checkClusterFlags(o); err != nil {
		return o, err
	}
	if o.updateCheck && o.fixture != "" {
		return o, errors.New("--update-check has no effect with --fixture, which serves a recorded bundle with no status of its own")
	}
	modes := 0
	for _, on := range []bool{o.demo, o.login, o.kubeconfig != "", o.fixture != "", o.inCluster} {
		if on {
			modes++
		}
	}
	switch {
	case modes == 0:
		return o, errors.New("serve needs a mode: --demo, --login, --kubeconfig <file>, --fixture <bundle> or --in-cluster")
	case modes > 1:
		return o, errors.New("serve takes only one of --demo, --login, --kubeconfig, --fixture and --in-cluster")
	}
	if err := checkLoginBind(o); err != nil {
		return o, err
	}
	if _, err := prometheusOptions(o); err != nil {
		return o, err
	}
	return o, nil
}

func serve(args []string, stderr io.Writer) error {
	o, err := parseServe(args, stderr)
	if err != nil {
		return err
	}
	runner, err := checkupRunner(o, newLogger())
	if err != nil {
		return err
	}
	if err := reports.Configure(o.report); err != nil {
		return err
	}
	if err := applyRules(o.rulesFile, stderr); err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if o.fixture != "" && !loopback(o.bind) {
		return fmt.Errorf("--fixture serves a bundle with no sign-in, so it listens on 127.0.0.1 only (got --bind %q)", o.bind)
	}
	if xlsxworker.Limited {
		// A compromised child of the same user cannot read the server's memory through /proc.
		if err := xlsxworker.Harden(); err != nil {
			slog.Warn("the server could not close itself to other processes of its user", "err", err)
		}
	}
	if o.maxSnapshotMemory > 0 {
		o.snapshotBudget = snapcache.NewBudget(int64(o.maxSnapshotMemory) << 20)
	}
	checker := updateChecker(o, newLogger())
	go checker.Run(ctx, time.Hour)
	cfg := httpapi.Config{Cluster: demo.Cluster(), Update: checker, Version: version, MigrationCheckMemory: int64(o.migrationMemory) << 20, WorkbookReader: workbookReader()}
	mode := "demo"
	switch {
	case o.demo:
		cfg = demoConfig(o)
		cfg.Update = checker
	case o.fixture != "":
		h, err := fixtureHandler(o.fixture)
		if err != nil {
			return err
		}
		return listen(ctx, o, h, "fixture "+o.fixture, stderr)
	case o.clustersFile != "" || several(o):
		if runner != nil {
			return errors.New("--enable-checkups runs checkups on one cluster, and this --kubeconfig serves several: name one with --context")
		}
		auth, list, err := clustersFor(ctx, o)
		if err != nil {
			return err
		}
		for _, c := range list {
			defer c.Cache.Close()
		}
		cfg.Auth, cfg.Clusters, cfg.ClusterTimeout = auth, list, o.clusterTimeout
		mode = fmt.Sprintf("%d clusters", len(list))
		if o.clustersFile != "" {
			mode += ", sign-in"
			go auth.Sessions.Janitor(ctx, time.Minute)
		} else {
			mode += ", single user"
		}
	default:
		auth, err := authFor(ctx, o)
		if err != nil {
			return err
		}
		cfg.Auth = auth
		cfg.Checkups = runner
		lopts, err := lokiOptions(o)
		if err != nil {
			return err
		}
		cfg.Audit = auditlog.NewReader(lopts)
		cfg.Cache = inventoryFor(ctx, o, auth)
		defer cfg.Cache.Close()
		switch {
		case auth.Single != nil:
			mode = "single user " + auth.Single.User.Name
		case auth.InCluster != nil:
			mode = "in-cluster"
			go auth.Janitor(ctx, time.Minute)
		default:
			mode = "sign-in"
			go auth.Sessions.Janitor(ctx, time.Minute)
		}
	}
	static, err := web.Dist()
	if err != nil {
		return err
	}
	cfg.Static = static
	cfg.Logger = newLogger()
	if cfg.Manual, cfg.Help, err = manualHandlers(); err != nil {
		return err
	}
	return listen(ctx, o, httpapi.New(cfg), mode, stderr)
}

// updateChecker is the opt-in update check (spec D8), or nil, the check off, unless --update-check was given.
func updateChecker(o serveOptions, log *slog.Logger) *updatecheck.Checker {
	if !o.updateCheck {
		return nil
	}
	return updatecheck.New(updatecheck.Options{Current: version, Logger: log})
}

// demoConfig is the sample cluster with no sign-in. On loopback it answers only a loopback Host, so a page on
// another site cannot read it by rebinding its own name to 127.0.0.1; on another address it answers any Host.
func demoConfig(o serveOptions) httpapi.Config {
	return httpapi.Config{
		Cluster: demo.Cluster(), Version: version, MigrationCheckMemory: int64(o.migrationMemory) << 20, WorkbookReader: workbookReader(),
		Snapshot: demo.Snapshot(), History: demo.History, LoopbackHostOnly: loopback(o.bind),
	}
}

// serverTimeouts are the time limits of the HTTP server.
type serverTimeouts struct {
	// ReadHeader is how long a client has to send its request line and headers.
	ReadHeader time.Duration
	// Read is how long a whole request, body included, may take to arrive. An upload sets its own, longer, body
	// time when its handler starts, so it is not cut by this one.
	Read time.Duration
	// Write is how long an answer may take, from the end of the request, to be built and sent. The routes that
	// can be slower (exports, downloads, uploads, MCP) set a longer one themselves.
	Write time.Duration
	// Idle is how long a connection may wait for its next request.
	Idle time.Duration
}

// writeMargin is the time to send an answer once the slowest read has produced it.
const writeMargin = 30 * time.Second

// timeoutsFor chooses the limits. A request without an upload is small, so it has 30 seconds to arrive. An answer
// may wait for the slowest read the server makes (--api-timeout, --metrics-timeout, --usage-timeout and
// --cluster-timeout), so the write time outlasts the longest of them.
func timeoutsFor(o serveOptions) serverTimeouts {
	slowest := max(o.apiTimeout, o.metricsTimeout, o.usageTimeout, o.clusterTimeout)
	return serverTimeouts{ReadHeader: 10 * time.Second, Read: 30 * time.Second, Write: slowest + writeMargin, Idle: 2 * time.Minute}
}

func newServer(addr string, h http.Handler, t serverTimeouts) *http.Server {
	return &http.Server{
		Addr: addr, Handler: h,
		ReadHeaderTimeout: t.ReadHeader, ReadTimeout: t.Read, WriteTimeout: t.Write, IdleTimeout: t.Idle,
	}
}

// listen serves h until ctx ends.
func listen(ctx context.Context, o serveOptions, h http.Handler, mode string, stderr io.Writer) error {
	srv := newServer(listenAddress(o.bind, o.port), h, timeoutsFor(o))
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdown)
	}()
	printStartUp(stderr, o)
	_, _ = fmt.Fprintf(stderr, "virtlens listening on http://%s (%s)\n", srv.Addr, mode)
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func newLogger() *slog.Logger { return slog.New(slog.NewTextHandler(os.Stderr, nil)) }

// collectorOptions turns the flags into how the collector reads.
func collectorOptions(o serveOptions) collector.Options {
	opts := collector.Options{Concurrency: o.concurrency, QPS: float32(o.qps), Burst: o.burst, RequestTimeout: o.apiTimeout, MaxObjectsPerKind: o.maxObjectsPerKind, MaxObjects: o.maxObjects, MaxEventObjects: o.maxEventObjects, MaxSnapshotBytes: int64(o.maxSnapshotSize) << 20}
	seen := map[string]bool{}
	for _, ns := range strings.Split(o.namespaces, ",") {
		if ns = strings.TrimSpace(ns); ns != "" && !seen[ns] {
			seen[ns] = true
			opts.Namespaces = append(opts.Namespaces, ns)
		}
	}
	return opts
}

// inventoryFor builds the snapshot cache that reads the cluster for signed-in
// users. In single-user mode it also runs the full-read check for the one user,
// now, so their first page does not wait for it.
func inventoryFor(ctx context.Context, o serveOptions, auth *httpapi.Auth) *snapcache.Cache {
	popts, err := prometheusOptions(o)
	cache := newCache(o, auth, popts, err == nil, "")
	if auth.Single != nil {
		if cfg, ok := auth.Single.Credentials(); ok {
			auth.Single.SetFullRead(cache.Admit(ctx, cfg), time.Now())
			session.Wipe(cfg)
		}
	}
	auth.RefreshesPerMinute = o.refreshRate
	return cache
}

// newCache builds a snapshot cache. name, for a server of several clusters, is
// the cluster it reads, put on every snapshot. metricsOn says whether popts are
// the options to read metrics with.
func newCache(o serveOptions, auth *httpapi.Auth, popts metrics.Options, metricsOn bool, name string) *snapcache.Cache {
	reader := collector.New(collectorOptions(o))
	copts := snapcache.Options{
		Reader:        reader,
		Check:         reader.CanReadEverything,
		CheckOptional: reader.CanReadOptional,
		Interval:      o.refresh, Timeout: o.apiTimeout, Logger: auth.Logger,
		End: auth.End, Guest: guest.Reader{}, ObjectGraph: objectgraph.Reader{}, ClusterName: name, Budget: o.snapshotBudget,
	}
	if metricsOn {
		mr := metricsread.New(metrics.NewFetcher(popts))
		mr.SetWindowDays(o.report.WindowDays)
		copts.Metrics = mr
		copts.MetricsTimeout = o.metricsTimeout
		copts.UsageTTL = o.usageTTL
		copts.UsageReadTimeout = o.usageTimeout
	}
	return snapcache.New(copts)
}

// authFor prepares sign-in for the chosen mode. In single-user mode it signs in
// once, now, with the kubeconfig's own user, so a bad kubeconfig stops the
// start rather than failing on the first page.
func authFor(ctx context.Context, o serveOptions) (*httpapi.Auth, error) {
	store := session.NewStore(time.Now)
	log := newLogger()
	if o.inCluster {
		return inClusterAuth(o, os.Getenv)
	}
	if o.kubeconfig == "" {
		auth := &httpapi.Auth{Sessions: store, Logger: log, LoginsPerMinute: o.loginRate, TotalLoginsPerMinute: o.loginRateTotal, MaxSessions: o.maxSessions}
		if o.allowedAPIHosts != "" {
			var err error
			if auth.AllowedAPIHosts, err = access.ParseAllowedHosts(o.allowedAPIHosts); err != nil {
				return nil, err
			}
		}
		return auth, nil
	}
	if !loopback(o.bind) {
		return nil, fmt.Errorf("--kubeconfig serves your own credentials to everyone who can reach the port, so it listens on 127.0.0.1 only (got --bind %q)", o.bind)
	}
	kc, err := access.LoadKubeconfigFile(o.kubeconfig)
	if err != nil {
		return nil, err
	}
	name := o.kubeContext
	if name == "" {
		name = kc.Current()
	}
	cfg, cluster, err := kc.Config(name)
	if err != nil {
		return nil, err
	}
	user, err := access.Identify(ctx, cfg)
	if err != nil {
		return nil, err
	}
	return &httpapi.Auth{Sessions: store, Single: session.Permanent(user, cluster, cfg), Logger: log}, nil
}

// inClusterAuth takes the cluster's address from the pod's environment and its
// CA from a file, and nothing else. The pod's own service account token is
// never read, so the service account cannot act for anyone and the pod needs
// no token mounted.
func inClusterAuth(o serveOptions, getenv func(string) string) (*httpapi.Auth, error) {
	host, port := getenv("KUBERNETES_SERVICE_HOST"), getenv("KUBERNETES_SERVICE_PORT")
	if host == "" || port == "" {
		return nil, errors.New("--in-cluster must run inside a pod: KUBERNETES_SERVICE_HOST and KUBERNETES_SERVICE_PORT are not set")
	}
	ca, err := os.ReadFile(o.caFile)
	if err != nil {
		return nil, fmt.Errorf("--in-cluster could not read the cluster CA from %s (see --ca-file): %w", o.caFile, err)
	}
	addr := net.JoinHostPort(host, port)
	return &httpapi.Auth{
		Logger: newLogger(), LoginsPerMinute: o.loginRate, MaxSessions: o.maxSessions,
		MaxTokensPerUser: o.maxTokensPerUser, TokenLookupsPerMinute: o.tokenLookups, TokenLookupsPerAddress: o.tokenLookupsPerAddress,
		InCluster: &httpapi.InCluster{Host: "https://" + addr, CAData: ca, Name: addr},
	}, nil
}

// healthcheck asks a running VirtLens whether it is ready. It exists because
// the image has no shell or curl and behind the proxy VirtLens listens on
// loopback, which the kubelet cannot reach: the probe runs inside the pod.
func healthcheck(args []string, stderr io.Writer) error {
	fs := flag.NewFlagSet("healthcheck", flag.ContinueOnError)
	fs.SetOutput(stderr)
	host := fs.String("host", "127.0.0.1", "address VirtLens listens on")
	port := fs.String("port", "8080", "port VirtLens listens on")
	timeout := fs.Duration("timeout", 3*time.Second, "give up after this long")
	if err := fs.Parse(args); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+net.JoinHostPort(*host, *port)+"/readyz", nil)
	if err != nil {
		return err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("not healthy: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("not healthy: %s", res.Status)
	}
	return nil
}

// checkLoginBind refuses a plain --login server that listens beyond this machine and may sign people in to any
// https address they type: with no list of clusters or addresses, anyone who reaches the page could make the
// server connect to hosts it can reach and they cannot. On loopback it is a person on their own machine.
func checkLoginBind(o serveOptions) error {
	if o.allowedAPIHosts != "" {
		switch {
		case o.clustersFile != "":
			return errors.New("--allowed-api-hosts is for plain --login; with --clusters-file the file lists the addresses")
		case !o.login:
			return errors.New("--allowed-api-hosts is for plain --login, which lets people type an API address; this mode has no sign-in page")
		}
		if _, err := access.ParseAllowedHosts(o.allowedAPIHosts); err != nil {
			return err
		}
	}
	if o.login && o.clustersFile == "" && o.allowedAPIHosts == "" && !loopback(o.bind) {
		return fmt.Errorf("--login on --bind %q would sign people in to any https address they type, which lets them make this server connect to hosts it can reach and they cannot. "+
			"Give the clusters with --clusters-file, or list the API addresses allowed with --allowed-api-hosts host:port,...; or listen on 127.0.0.1", o.bind)
	}
	return nil
}

// listenAddress is host:port for the listener; --bind may be given in the brackets an IPv6 address has in a URL.
func listenAddress(bind string, port int) string {
	return net.JoinHostPort(strings.Trim(bind, "[]"), strconv.Itoa(port))
}

func loopback(bind string) bool {
	if bind == "localhost" {
		return true
	}
	ip := net.ParseIP(strings.Trim(bind, "[]"))
	return ip != nil && ip.IsLoopback()
}

// inClusterLoki is a guess at the LokiStack gateway service. The documentation gives only the pattern
// <name>-gateway-http.<namespace>.svc:8080; the stack name logging-loki and the namespace openshift-logging
// are assumed, not confirmed on a cluster. Set --loki-url where the stack is named otherwise.
const inClusterLoki = "https://logging-loki-gateway-http.openshift-logging.svc:8080"

func lokiFlags(fs *flag.FlagSet, o *serveOptions) {
	fs.StringVar(&o.lokiURL, "loki-url", "", "the LokiStack gateway's address, where the audit log is read to say who did what; default: the in-cluster gateway service. With none, the activity says who is not known and why")
	fs.StringVar(&o.lokiCAFile, "loki-ca-file", "", "a file of CA certificates, added to the system's, that sign the LokiStack gateway's certificate (in a pod: the service CA)")
}

// lokiOptions turns the flags into how the audit log is read.
func lokiOptions(o serveOptions) (auditlog.Options, error) {
	opts := auditlog.Options{URL: o.lokiURL}
	if opts.URL == "" && o.inCluster {
		opts.URL = inClusterLoki
	}
	if o.lokiCAFile != "" {
		pem, err := os.ReadFile(o.lokiCAFile)
		if err != nil {
			return opts, fmt.Errorf("--loki-ca-file: %w", err)
		}
		pool, _ := x509.SystemCertPool()
		if pool == nil {
			pool = x509.NewCertPool()
		}
		if !pool.AppendCertsFromPEM(pem) {
			return opts, fmt.Errorf("--loki-ca-file %s holds no certificate", o.lokiCAFile)
		}
		opts.RootCAs = pool
	}
	return opts, nil
}

// inClusterPrometheus is the Thanos querier service, on the port that answers
// for the whole cluster. The port for one namespace is the same host on 9092.
const inClusterPrometheus = "https://thanos-querier.openshift-monitoring.svc:9091"

// inClusterAlertmanager is Alertmanager's service, on the port that checks the user's token.
const inClusterAlertmanager = "https://alertmanager-main.openshift-monitoring.svc:9094"

func prometheusFlags(fs *flag.FlagSet, o *serveOptions) {
	fs.StringVar(&o.prometheusURL, "prometheus-url", "", "the Thanos querier's address for queries about the whole cluster (port 9091); default: the in-cluster service, or the thanos-querier route of openshift-monitoring")
	fs.StringVar(&o.prometheusTenancyURL, "prometheus-tenancy-url", "", "the address for queries about one namespace (port 9092), for users who may not read cluster-wide metrics; default: --prometheus-url's host on port 9092")
	fs.StringVar(&o.alertmanagerURL, "alertmanager-url", "", "Alertmanager's address (port 9094), from which firing alerts are read so that silenced alerts are not shown as firing; default: the in-cluster service, or the alertmanager-main route of openshift-monitoring. Its certificate is checked against the same authorities as Prometheus's (--prometheus-ca-file)")
	fs.DurationVar(&o.metricsTimeout, "metrics-timeout", 30*time.Second, "give up on one read of the metrics (every query of one user's sample) after this long")
	fs.IntVar(&o.metricsNamespaces, "metrics-namespaces", 50, "the most namespaces one user's metrics read asks about; a user with more sees dashes for the rest")
	fs.DurationVar(&o.usageTTL, "usage-ttl", 30*time.Minute, "how long one user's usage over days (for the right-sizing report) is shown before it is read again in the background")
	fs.DurationVar(&o.usageTimeout, "usage-timeout", 2*time.Minute, "give up on one read of a user's usage over days after this long")
	fs.StringVar(&o.prometheusCAFile, "prometheus-ca-file", "", "a file of CA certificates, added to the system's, that sign Prometheus's certificate (in a pod: the service CA)")
}

// prometheusOptions turns the flags into how metrics are read.
func prometheusOptions(o serveOptions) (metrics.Options, error) {
	opts := metrics.Options{WebURL: o.prometheusURL, TenancyURL: o.prometheusTenancyURL, AlertmanagerURL: o.alertmanagerURL, MaxNamespaces: o.metricsNamespaces}
	if opts.AlertmanagerURL == "" && o.inCluster {
		opts.AlertmanagerURL = inClusterAlertmanager
	}
	if opts.WebURL == "" && o.inCluster {
		opts.WebURL = inClusterPrometheus
	}
	if opts.TenancyURL == "" {
		opts.TenancyURL = metrics.TenancyFor(opts.WebURL)
	}
	if o.prometheusCAFile != "" {
		pem, err := os.ReadFile(o.prometheusCAFile)
		if err != nil {
			return opts, fmt.Errorf("--prometheus-ca-file: %w", err)
		}
		pool, _ := x509.SystemCertPool()
		if pool == nil {
			pool = x509.NewCertPool()
		}
		if !pool.AppendCertsFromPEM(pem) {
			return opts, fmt.Errorf("--prometheus-ca-file %s holds no certificate", o.prometheusCAFile)
		}
		opts.RootCAs = pool
	}
	return opts, nil
}

// reportFlags are the thresholds of the right-sizing report, the CPU ratio and
// custom size of the capacity report, and the default unit rates of the showback report. The thresholds are VirtLens's own and are shown
// on the page beside the flag that sets each.
func reportFlags(fs *flag.FlagSet, o *serveOptions) {
	o.report = reports.DefaultSettings()
	fs.IntVar(&o.report.CPUPercent, "rightsize-cpu-percent", o.report.CPUPercent, "right-sizing: suggest fewer vCPUs when a VM's 95th-percentile CPU use is less than this percent of its vCPUs")
	fs.IntVar(&o.report.MemoryPercent, "rightsize-memory-percent", o.report.MemoryPercent, "right-sizing: suggest less memory when a VM's average guest memory in use is less than this percent of its memory")
	fs.IntVar(&o.report.StoppedDays, "rightsize-stopped-days", o.report.StoppedDays, "right-sizing: flag a VM stopped for more than this many days")
	fs.IntVar(&o.report.WindowDays, "rightsize-window-days", o.report.WindowDays, "right-sizing: read usage over this many days (1 to 90)")
	fs.IntVar(&o.report.MinDataDays, "rightsize-min-days", o.report.MinDataDays, "right-sizing: make a usage suggestion only for a VM with at least this many days of data (at most the window)")
	fs.Float64Var(&o.report.CapacityCPURatio, "capacity-cpu-ratio", o.report.CapacityCPURatio, "capacity: count this many vCPUs per allocatable core of a node (0.1 to 20)")
	fs.IntVar(&o.report.CapacityVCPUs, "capacity-vcpus", o.report.CapacityVCPUs, "capacity: vCPUs of the custom VM size the report counts (1 to 1024)")
	fs.IntVar(&o.report.CapacityMemoryGiB, "capacity-memory-gib", o.report.CapacityMemoryGiB, "capacity: GiB of memory of the custom VM size the report counts (1 to 16384)")
	fs.StringVar(&o.report.Rates.Currency, "showback-currency", "", "showback: a label for the amounts (letters or a currency symbol, at most 8 characters)")
	rate := func(name, usage string, dst **float64) {
		fs.Func(name, usage, func(s string) error {
			v, err := strconv.ParseFloat(s, 64)
			if err != nil {
				return fmt.Errorf("%s is not a number", s)
			}
			*dst = &v
			return nil
		})
	}
	rate("showback-vcpu-rate", "showback: the rate per vCPU per month; the page can override it", &o.report.Rates.VCPUMonth)
	rate("showback-memory-rate", "showback: the rate per GiB of memory per month", &o.report.Rates.MemoryGiBMonth)
	rate("showback-storage-rate", "showback: the rate per GiB of provisioned storage per month", &o.report.Rates.StorageGiBMonth)
}
