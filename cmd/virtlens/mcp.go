package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"k8s.io/client-go/rest"

	"github.com/neil1taylor/virtlens/internal/access"
	"github.com/neil1taylor/virtlens/internal/collector"
	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/httpapi"
	"github.com/neil1taylor/virtlens/internal/mcp"
	"github.com/neil1taylor/virtlens/internal/reports"
	"github.com/neil1taylor/virtlens/internal/session"
	"github.com/neil1taylor/virtlens/web"
)

// mcpCommand runs the read-only MCP server over standard input and output, for
// an assistant that starts it as a child process. It reads as the one person who
// started it: with a kubeconfig, or with a token and API address in the
// environment (never in a flag, which the process list shows). Streamable HTTP is
// the /mcp endpoint of virtlens serve.
func mcpCommand(args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("mcp", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var o serveOptions
	fs.BoolVar(&o.demo, "demo", false, "answer from a seeded sample cluster, to try the tools")
	fs.StringVar(&o.fixture, "fixture", "", "answer from this fixture bundle, like --demo")
	fs.StringVar(&o.kubeconfig, "kubeconfig", "", "the kubeconfig to read as (default: $KUBECONFIG or ~/.kube/config); a token can be given instead in VIRTLENS_TOKEN with the cluster's address in VIRTLENS_API_URL and, if its certificate is not publicly signed, a CA file in VIRTLENS_CA_FILE")
	fs.StringVar(&o.kubeContext, "context", "", "with a kubeconfig: the context to use (default: the current context)")
	fs.StringVar(&o.namespaces, "namespaces", "", "plain Kubernetes: the namespaces a user without cluster-wide rights is read in, comma-separated")
	prometheusFlags(fs, &o)
	reportFlags(fs, &o)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("mcp takes no argument besides its flags (got %q)", fs.Arg(0))
	}
	modes := 0
	for _, on := range []bool{o.demo, o.fixture != "", o.kubeconfig != ""} {
		if on {
			modes++
		}
	}
	if modes > 1 {
		return errors.New("mcp takes only one of --demo, --fixture and --kubeconfig")
	}
	if err := reports.Configure(o.report); err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var api http.Handler
	switch {
	case o.demo:
		static, err := web.Dist()
		if err != nil {
			return err
		}
		api = httpapi.New(httpapi.Config{Static: static, Cluster: demo.Cluster(), Snapshot: demo.Snapshot(), Version: version})
	case o.fixture != "":
		h, err := fixtureHandler(o.fixture)
		if err != nil {
			return err
		}
		api = h
	default:
		h, who, closeAll, err := signedInAPI(ctx, o)
		if err != nil {
			return err
		}
		defer closeAll()
		api = h
		_, _ = fmt.Fprintf(stderr, "virtlens mcp: reading as %s\n", who)
	}
	return mcp.New(mcp.Config{API: api, Version: version}).Serve(ctx, stdin, stdout)
}

// signedInAPI builds the VirtLens handler for one signed-in person: the kubeconfig
// they name, the one their environment names, or the token and address in
// VIRTLENS_TOKEN and VIRTLENS_API_URL.
func signedInAPI(ctx context.Context, o serveOptions) (h http.Handler, who string, closeAll func(), err error) {
	token, apiURL := os.Getenv("VIRTLENS_TOKEN"), os.Getenv("VIRTLENS_API_URL")
	var cfg *rest.Config
	var cluster string
	switch {
	case o.kubeconfig == "" && (token != "" || apiURL != ""):
		if token == "" || apiURL == "" {
			return nil, "", nil, errors.New("to read with a token set both VIRTLENS_API_URL and VIRTLENS_TOKEN")
		}
		var ca []byte
		if f := os.Getenv("VIRTLENS_CA_FILE"); f != "" {
			if ca, err = os.ReadFile(f); err != nil {
				return nil, "", nil, fmt.Errorf("VIRTLENS_CA_FILE: %w", err)
			}
		}
		if cfg, cluster, err = access.TokenConfig(apiURL, token, ca); err != nil {
			return nil, "", nil, err
		}
	default:
		path := o.kubeconfig
		if path == "" {
			path = defaultKubeconfig()
		}
		if _, statErr := os.Stat(path); statErr != nil {
			return nil, "", nil, errors.New("no way to sign in was given: pass --kubeconfig <file> (or set KUBECONFIG), or set VIRTLENS_API_URL and VIRTLENS_TOKEN, or try --demo")
		}
		kc, err := access.LoadKubeconfigFile(path)
		if err != nil {
			return nil, "", nil, err
		}
		name := o.kubeContext
		if name == "" {
			name = kc.Current()
		}
		if cfg, cluster, err = kc.Config(name); err != nil {
			return nil, "", nil, err
		}
	}
	user, err := access.Identify(ctx, cfg)
	if err != nil {
		return nil, "", nil, err
	}
	static, err := web.Dist()
	if err != nil {
		return nil, "", nil, err
	}
	d := collector.Defaults()
	o.refresh, o.apiTimeout, o.concurrency, o.qps, o.burst = 60*time.Second, 60*time.Second, d.Concurrency, float64(d.QPS), d.Burst
	o.refreshRate = httpapi.DefaultRefreshesPerMinute
	auth := &httpapi.Auth{Sessions: session.NewStore(time.Now), Single: session.Permanent(user, cluster, cfg), Logger: newLogger()}
	cache := inventoryFor(ctx, o, auth)
	hc := httpapi.New(httpapi.Config{Static: static, Cluster: demo.ClusterInfo{Name: cluster}, Auth: auth, Cache: cache, Version: version})
	return hc, user.Name, cache.Close, nil
}

// defaultKubeconfig is the first file of $KUBECONFIG, or ~/.kube/config.
func defaultKubeconfig() string {
	if v := os.Getenv("KUBECONFIG"); v != "" {
		return strings.Split(v, string(os.PathListSeparator))[0]
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".kube", "config")
}
