package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestThePodTokenLimitsAreInTheHelpWithTheirDefaults(t *testing.T) {
	var out bytes.Buffer
	_ = run([]string{"serve", "--help"}, &out, &out)
	for _, want := range []string{"-max-tokens-per-user", "(default 10)", "-token-lookups-per-minute", "(default 300)", "-token-lookups-per-address", "(default 120)"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("help lacks %q", want)
		}
	}
}

func TestAPodTokenLimitOfZeroIsRefused(t *testing.T) {
	for _, flag := range []string{"--max-tokens-per-user", "--token-lookups-per-minute", "--token-lookups-per-address"} {
		err := run([]string{"serve", "--in-cluster", flag, "0"}, &bytes.Buffer{}, &bytes.Buffer{})
		if err == nil || !strings.Contains(err.Error(), flag) {
			t.Errorf("%s: %v", flag, err)
		}
	}
}

func TestThePodTokenLimitsReachTheInClusterServer(t *testing.T) {
	caFile := filepath.Join(t.TempDir(), "ca.crt")
	if err := os.WriteFile(caFile, []byte("ca"), 0o600); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{"KUBERNETES_SERVICE_HOST": "172.30.0.1", "KUBERNETES_SERVICE_PORT": "443"}
	auth, err := inClusterAuth(serveOptions{caFile: caFile, maxTokensPerUser: 4, tokenLookups: 50, tokenLookupsPerAddress: 20}, func(k string) string { return env[k] })
	if err != nil {
		t.Fatal(err)
	}
	if auth.MaxTokensPerUser != 4 || auth.TokenLookupsPerMinute != 50 || auth.TokenLookupsPerAddress != 20 {
		t.Errorf("%+v", auth)
	}
}
