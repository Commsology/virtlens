// Package clusters reads the file that lists the clusters one VirtLens serves.
// The file names each cluster and says where its API is and which CA signs the
// API's certificate. It holds no credential: every user signs in to each cluster
// with their own token, and a request can only name a cluster, never an address.
package clusters

import (
	"crypto/x509"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"sigs.k8s.io/yaml"
)

// Max is the most clusters one VirtLens serves. Each signed-in user holds a
// snapshot of each cluster, so the number is bounded.
const Max = 16

// Reserved is the name the API uses for "every cluster signed in to".
const Reserved = "all"

var namePattern = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]{0,30}[a-z0-9])?$`)

// ValidName says whether name may name a cluster: one to 32 lower-case letters,
// digits and hyphens, starting and ending with a letter or digit, and not the
// reserved word. Such a name is safe in a URL, a cookie name, a CSV cell and a
// file name without escaping.
func ValidName(name string) bool { return namePattern.MatchString(name) && name != Reserved }

// Spec is one entry of the file.
type Spec struct {
	Name   string `json:"name"`
	APIURL string `json:"apiUrl"`
	// CA is a PEM certificate, inline; CAFile names a file holding one, relative
	// to the clusters file. Give at most one. With neither, the system's roots
	// are used.
	CA                   string `json:"ca"`
	CAFile               string `json:"caFile"`
	PrometheusURL        string `json:"prometheusUrl"`
	PrometheusTenancyURL string `json:"prometheusTenancyUrl"`
	PrometheusCAFile     string `json:"prometheusCaFile"`
}

type file struct {
	Clusters []Spec `json:"clusters"`
}

// Cluster is a validated entry: the address in its one canonical form, and the
// CA read.
type Cluster struct {
	Name   string
	Host   string
	CAData []byte
	// PrometheusURL and PrometheusTenancyURL are the cluster's own monitoring
	// addresses. Empty means VirtLens finds the route with the user's token.
	PrometheusURL, PrometheusTenancyURL string
	PrometheusCA                        []byte
}

// Load reads and validates the file at path.
func Load(path string) ([]Cluster, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("cannot read the clusters file %s: %w", path, err)
	}
	dir := filepath.Dir(path)
	return Parse(data, func(name string) ([]byte, error) {
		if !filepath.IsAbs(name) {
			name = filepath.Join(dir, name)
		}
		return os.ReadFile(name)
	})
}

// Parse validates the file's text. readFile reads a CA file named in it.
func Parse(data []byte, readFile func(string) ([]byte, error)) ([]Cluster, error) {
	var f file
	if err := yaml.UnmarshalStrict(data, &f); err != nil {
		return nil, errors.New("the clusters file is not valid, or has a field VirtLens does not know. It holds no credentials: " +
			"each user signs in to each cluster with their own token. Allowed fields are name, apiUrl, ca, caFile, prometheusUrl, prometheusTenancyUrl and prometheusCaFile (" + oneLine(err) + ")")
	}
	if len(f.Clusters) == 0 {
		return nil, errors.New("the clusters file must list at least one cluster")
	}
	if len(f.Clusters) > Max {
		return nil, fmt.Errorf("the clusters file lists %d clusters; VirtLens serves at most %d", len(f.Clusters), Max)
	}
	var out []Cluster
	names, hosts := map[string]bool{}, map[string]string{}
	for i, s := range f.Clusters {
		label := fmt.Sprintf("cluster %d", i+1)
		if s.Name != "" {
			label = fmt.Sprintf("cluster %q", shorten(s.Name))
		}
		if s.Name == Reserved {
			return nil, fmt.Errorf("%s: %q is reserved for the view of every cluster; choose another name", label, Reserved)
		}
		if !ValidName(s.Name) {
			return nil, fmt.Errorf("%s: the name must be 1 to 32 lower-case letters, digits and hyphens, starting and ending with a letter or digit", label)
		}
		if names[s.Name] {
			return nil, fmt.Errorf("%s: the name is used twice", label)
		}
		names[s.Name] = true
		host, err := canonicalHost(s.APIURL)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", label, err)
		}
		if other, dup := hosts[host]; dup {
			return nil, fmt.Errorf("%s has the same address as cluster %q", label, other)
		}
		hosts[host] = s.Name
		c := Cluster{Name: s.Name, Host: host}
		if c.CAData, err = caOf(label, "ca", s.CA, s.CAFile, readFile); err != nil {
			return nil, err
		}
		if s.PrometheusCAFile != "" {
			if c.PrometheusCA, err = caOf(label, "prometheusCaFile", "", s.PrometheusCAFile, readFile); err != nil {
				return nil, err
			}
		}
		for _, p := range []struct{ field, v string }{{"prometheusUrl", s.PrometheusURL}, {"prometheusTenancyUrl", s.PrometheusTenancyURL}} {
			if p.v == "" {
				continue
			}
			u, err := url.Parse(p.v)
			if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
				return nil, fmt.Errorf("%s: %s must start with https:// and name a host", label, p.field)
			}
		}
		c.PrometheusURL, c.PrometheusTenancyURL = s.PrometheusURL, s.PrometheusTenancyURL
		out = append(out, c)
	}
	return out, nil
}

func canonicalHost(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return "", errors.New("apiUrl must be an https address with a host and nothing after it, for example https://api.example.com:6443")
	}
	return "https://" + strings.ToLower(u.Host), nil
}

func caOf(label, field, inline, file string, readFile func(string) ([]byte, error)) ([]byte, error) {
	if inline != "" && file != "" {
		return nil, fmt.Errorf("%s: give either ca or caFile, not both", label)
	}
	var pem []byte
	switch {
	case inline != "":
		pem = []byte(inline)
	case file != "":
		b, err := readFile(file)
		if err != nil {
			return nil, fmt.Errorf("%s: cannot read %s %s", label, field, file)
		}
		pem = b
	default:
		return nil, nil
	}
	if !x509.NewCertPool().AppendCertsFromPEM(pem) {
		return nil, fmt.Errorf("%s: %s does not hold a PEM certificate (it starts with -----BEGIN CERTIFICATE-----)", label, field)
	}
	return pem, nil
}

func shorten(s string) string {
	if r := []rune(s); len(r) > 40 {
		return string(r[:40]) + "…"
	}
	return s
}

// oneLine keeps a parser error to its first line, so the file's text is not echoed.
func oneLine(err error) string {
	s, _, _ := strings.Cut(err.Error(), "\n")
	return s
}
