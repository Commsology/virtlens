package main

import (
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"strconv"
	"strings"

	"github.com/neil1taylor/virtlens/internal/checkups"
)

// checkupOptions are the flags of the one feature that writes to a cluster (spec D11). All of them are refused unless
// --enable-checkups is given, so a flag cannot look as if it did something while the feature is off.
type checkupOptions struct {
	enable          bool
	imageLatency    string
	imageStorage    string
	maxActive       int
	startsPerMinute int
	namespaces      []string
	set             []string // the flags other than --enable-checkups that were given
}

func checkupFlags(fs *flag.FlagSet, o *serveOptions) {
	c := &o.checkups
	fs.BoolVar(&c.enable, "enable-checkups", false, "let signed-in users run the KubeVirt network latency and storage checkups from VirtLens, in a namespace they name, with their own rights. This is the one thing VirtLens does that writes to the cluster: it makes a ConfigMap and a Job there. Off unless given; needs --login, --in-cluster or --kubeconfig")
	str := func(name, usage string, dst *string) {
		fs.Func(name, usage, func(s string) error { *dst = s; c.set = append(c.set, "--"+name); return nil })
	}
	count := func(name, usage string, dst *int) {
		fs.Func(name, usage, func(s string) error {
			n, err := strconv.Atoi(s)
			if err != nil || n < 1 {
				return fmt.Errorf("--%s must be a whole number of at least 1", name)
			}
			*dst = n
			c.set = append(c.set, "--"+name)
			return nil
		})
	}
	fs.Func("checkup-namespaces", "with --enable-checkups: the only namespaces a checkup may run in, comma-separated; a second wall behind the rule that refuses platform namespaces. Default: any namespace the user can read", func(v string) error {
		for _, ns := range strings.Split(v, ",") {
			ns = strings.TrimSpace(ns)
			if err := checkups.ValidateNamespace(ns); err != nil {
				return fmt.Errorf("--checkup-namespaces %q: %w", ns, err)
			}
			c.namespaces = append(c.namespaces, ns)
		}
		c.set = append(c.set, "--checkup-namespaces")
		return nil
	})
	str("checkup-image-network-latency", "with --enable-checkups: the image the network latency checkup runs, as registry/path:tag or registry/path@sha256:digest. Set it to the image your OpenShift Virtualization ships. Default: "+checkups.DefaultImages()[checkups.NetworkLatency], &c.imageLatency)
	str("checkup-image-storage", "with --enable-checkups: the image the storage checkup runs. Default: "+checkups.DefaultImages()[checkups.Storage], &c.imageStorage)
	count("checkup-max-active", "with --enable-checkups: the most checkups running at once across all users [4]", &c.maxActive)
	count("checkup-starts-per-minute", "with --enable-checkups: the most checkups one user may start in a minute [3]", &c.startsPerMinute)
}

// checkupRunner builds the runner the checkup routes use, or nil when the feature is off. It refuses the feature in a
// mode that has no cluster to write to, and any option given while it is off.
func checkupRunner(o serveOptions, log *slog.Logger) (*checkups.Runner, error) {
	c := o.checkups
	if !c.enable {
		if len(c.set) > 0 {
			return nil, fmt.Errorf("%s has no effect without --enable-checkups", c.set[0])
		}
		return nil, nil
	}
	if o.demo || o.fixture != "" {
		return nil, errors.New("--enable-checkups runs checkups on a cluster, so it needs --login, --in-cluster or --kubeconfig, not --demo or --fixture")
	}
	if o.clustersFile != "" || o.allContexts {
		return nil, errors.New("--enable-checkups runs checkups on one cluster, so it is not combined with --clusters-file or --all-contexts")
	}
	images := checkups.DefaultImages()
	for kind, given := range map[checkups.Kind]string{checkups.NetworkLatency: c.imageLatency, checkups.Storage: c.imageStorage} {
		if given != "" {
			images[kind] = given
		}
	}
	for flagName, ref := range map[string]string{"--checkup-image-network-latency": images[checkups.NetworkLatency], "--checkup-image-storage": images[checkups.Storage]} {
		if !checkups.ValidImage(ref) {
			return nil, fmt.Errorf("%s is %q, which is not a registry/path:tag or registry/path@sha256:digest reference", flagName, ref)
		}
	}
	return checkups.NewRunner(checkups.RunnerOptions{Images: images, Log: log, MaxActive: c.maxActive, StartsPerMinute: c.startsPerMinute, Namespaces: c.namespaces}), nil
}
