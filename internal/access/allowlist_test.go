package access_test

import (
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/access"
)

func TestTheAllowListTakesHostsWithOrWithoutAPort(t *testing.T) {
	list, err := access.ParseAllowedHosts("api.east.example.com:6443, Api.West.example.com ,[2001:db8::1]:6443")
	if err != nil {
		t.Fatal(err)
	}
	for host, want := range map[string]bool{
		"api.east.example.com:6443":     true,
		"API.EAST.example.com:6443":     true,
		"api.east.example.com:6444":     false,
		"api.east.example.com":          false, // no port means 443, and only :6443 was listed
		"api.west.example.com":          true,  // a listed host with no port means port 443
		"api.west.example.com:443":      true,
		"api.west.example.com:8443":     false,
		"[2001:db8::1]:6443":            true,
		"[2001:db8::2]:6443":            false,
		"internal.example.com:6443":     false,
		"api.east.example.com.evil":     false,
		"evilapi.east.example.com:6443": false,
	} {
		if got := list.Allows(host); got != want {
			t.Errorf("Allows(%q) = %v, want %v", host, got, want)
		}
	}
}

func TestAnEmptyAllowListAllowsNothingAndANilOneIsNotAList(t *testing.T) {
	var none *access.AllowedHosts
	if !none.Allows("anything.example.com:443") {
		t.Error("no list at all means no restriction")
	}
	list, err := access.ParseAllowedHosts("a.example.com")
	if err != nil || list.Allows("b.example.com") {
		t.Errorf("%v", err)
	}
}

func TestTheAllowListRefusesWhatIsNotAHostAndPort(t *testing.T) {
	for _, bad := range []string{"", " , ", "https://api.example.com", "api.example.com/path", "*.example.com", "api example.com", "api.example.com:", "api.example.com:99999", "api.example.com:http", "a.example.com,,b.example.com", "user@api.example.com"} {
		if _, err := access.ParseAllowedHosts(bad); err == nil || !strings.Contains(err.Error(), "--allowed-api-hosts") {
			t.Errorf("%q: %v", bad, err)
		}
	}
}
