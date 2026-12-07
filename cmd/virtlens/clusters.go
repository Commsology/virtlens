package main

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/neil1taylor/virtlens/internal/access"
	"github.com/neil1taylor/virtlens/internal/clusters"
	"github.com/neil1taylor/virtlens/internal/httpapi"
	"github.com/neil1taylor/virtlens/internal/metrics"
	"github.com/neil1taylor/virtlens/internal/session"
)

// several says whether --kubeconfig serves more than one context.
func several(o serveOptions) bool {
	return o.kubeconfig != "" && (o.allContexts || strings.Contains(o.kubeContext, ","))
}

// checkClusterFlags refuses the combinations that would make one cluster's
// credentials or settings reach another.
func checkClusterFlags(o serveOptions) error {
	if o.clustersFile == "" && !o.allContexts && !several(o) {
		return nil
	}
	switch {
	case o.clustersFile != "" && !o.login:
		return errors.New("--clusters-file is used with --login: each user signs in to each listed cluster. In a pod, --in-cluster serves only the local cluster, because the sign-in proxy hands VirtLens one token; with --kubeconfig, name several contexts with --context a,b")
	case o.allContexts && o.kubeconfig == "":
		return errors.New("--all-contexts is used with --kubeconfig")
	case o.clustersFile != "" && (o.kubeContext != "" || o.allContexts):
		return errors.New("--clusters-file lists the clusters; --context and --all-contexts are for --kubeconfig")
	case o.allContexts && o.kubeContext != "":
		return errors.New("give --context or --all-contexts, not both")
	}
	for name, set := range map[string]bool{
		"--prometheus-url": o.prometheusURL != "", "--prometheus-tenancy-url": o.prometheusTenancyURL != "", "--prometheus-ca-file": o.prometheusCAFile != "",
	} {
		if set {
			return fmt.Errorf("%s would send one cluster's token to another cluster's monitoring address, so it is not used with several clusters; "+
				"set prometheusUrl, prometheusTenancyUrl and prometheusCaFile on each cluster in the clusters file", name)
		}
	}
	for name, set := range map[string]bool{"--loki-url": o.lokiURL != "", "--loki-ca-file": o.lokiCAFile != ""} {
		if set {
			return fmt.Errorf("%s would send one cluster's token to another cluster's log store, so it is not used with several clusters; the audit log is not read when VirtLens serves several clusters", name)
		}
	}
	return nil
}

// clustersFor builds the clusters of a several-cluster server: from the clusters
// file (each user signs in to each), or from the contexts of the owner's kubeconfig
// (the owner is signed in to each from the start).
func clustersFor(ctx context.Context, o serveOptions) (*httpapi.Auth, []httpapi.Cluster, error) {
	auth := &httpapi.Auth{
		Sessions: session.NewStore(time.Now), Logger: newLogger(), LoginsPerMinute: o.loginRate, TotalLoginsPerMinute: o.loginRateTotal, MaxSessions: o.maxSessions,
		MaxSessionsPerCluster: o.maxSessionsPerCluster, MaxSnapshotBytes: int64(o.maxSnapshotMemory) << 20, RefreshesPerMinute: o.refreshRate,
	}
	if o.clustersFile != "" {
		specs, err := clusters.Load(o.clustersFile)
		if err != nil {
			return nil, nil, err
		}
		var out []httpapi.Cluster
		for _, c := range specs {
			popts, err := clusterMetrics(o, c)
			if err != nil {
				return nil, nil, fmt.Errorf("cluster %s: %w", c.Name, err)
			}
			out = append(out, httpapi.Cluster{Name: c.Name, Host: c.Host, CAData: c.CAData, Cache: newCache(o, auth, popts, true, c.Name)})
		}
		return auth, out, nil
	}
	if !loopback(o.bind) {
		return nil, nil, fmt.Errorf("--kubeconfig serves your own credentials to everyone who can reach the port, so it listens on 127.0.0.1 only (got --bind %q)", o.bind)
	}
	kc, err := access.LoadKubeconfigFile(o.kubeconfig)
	if err != nil {
		return nil, nil, err
	}
	picks, err := contextPicks(kc, o)
	if err != nil {
		return nil, nil, err
	}
	var out []httpapi.Cluster
	hosts := map[string]string{}
	for _, p := range picks {
		cfg, _, err := kc.Config(p.context)
		if err != nil {
			return nil, nil, fmt.Errorf("context %s: %w", p.context, err)
		}
		host := strings.ToLower(strings.TrimSuffix(cfg.Host, "/"))
		if other, dup := hosts[host]; dup {
			return nil, nil, fmt.Errorf("context %s has the same address as context %s; serve each cluster once", p.context, other)
		}
		hosts[host] = p.context
		user, err := access.Identify(ctx, cfg)
		if err != nil {
			return nil, nil, fmt.Errorf("context %s: %w; list the contexts that work with --context a,b", p.context, err)
		}
		popts, err := prometheusOptions(o)
		if err != nil {
			return nil, nil, err
		}
		sess := session.Permanent(user, p.name, cfg)
		cache := newCache(o, auth, popts, true, p.name)
		if c, ok := sess.Credentials(); ok {
			sess.SetFullRead(cache.Admit(ctx, c), time.Now())
			session.Wipe(c)
		}
		out = append(out, httpapi.Cluster{Name: p.name, Host: cfg.Host, CAData: cfg.CAData, Cache: cache, Single: sess})
	}
	return auth, out, nil
}

type contextPick struct{ context, name string }

// contextPicks says which contexts of the kubeconfig are served and by what
// name. A name is the context's own when that is a valid cluster name, and
// otherwise must be given as <context>=<name>.
func contextPicks(kc *access.Kubeconfig, o serveOptions) ([]contextPick, error) {
	var wanted []string
	if o.allContexts {
		for _, c := range kc.Contexts() {
			wanted = append(wanted, c.Name)
		}
	} else {
		wanted = strings.Split(o.kubeContext, ",")
	}
	var out []contextPick
	seen := map[string]bool{}
	for _, w := range wanted {
		ctxName, name, _ := strings.Cut(strings.TrimSpace(w), "=")
		if name == "" {
			name = ctxName
		}
		switch {
		case ctxName == "":
			return nil, errors.New("--context holds an empty entry")
		case !clusters.ValidName(name):
			return nil, fmt.Errorf("the context %q is not a valid cluster name (1 to 32 lower-case letters, digits and hyphens, not %q); give it a name with --context %s=<name>", ctxName, clusters.Reserved, ctxName)
		case seen[name]:
			return nil, fmt.Errorf("the cluster name %q is used twice", name)
		}
		seen[name] = true
		out = append(out, contextPick{ctxName, name})
	}
	if len(out) < 2 || len(out) > clusters.Max {
		return nil, fmt.Errorf("--kubeconfig serves between 2 and %d contexts as clusters; for one cluster, use --context <name> alone", clusters.Max)
	}
	return out, nil
}

// clusterMetrics are the cluster's own monitoring settings from its entry in the
// clusters file. A cluster with none finds its monitoring route with the user's token.
func clusterMetrics(o serveOptions, c clusters.Cluster) (metrics.Options, error) {
	opts := metrics.Options{WebURL: c.PrometheusURL, TenancyURL: c.PrometheusTenancyURL, MaxNamespaces: o.metricsNamespaces}
	if opts.TenancyURL == "" {
		opts.TenancyURL = metrics.TenancyFor(opts.WebURL)
	}
	if len(c.PrometheusCA) > 0 {
		pool, _ := x509.SystemCertPool()
		if pool == nil {
			pool = x509.NewCertPool()
		}
		if !pool.AppendCertsFromPEM(c.PrometheusCA) {
			return opts, errors.New("prometheusCaFile holds no certificate")
		}
		opts.RootCAs = pool
	}
	return opts, nil
}
