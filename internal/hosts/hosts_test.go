package hosts_test

import (
	"strings"
	"testing"

	"github.com/jmeekerdev/calypso/internal/hosts"
)

func TestHostsHaveOneSpelling(t *testing.T) {
	for text, want := range map[string]string{
		"example.org": "example.org", "Example.ORG.": "example.org", "example.org:443": "example.org", "example.org:80": "example.org:80", "example.org:0080": "example.org:80",
		"xn--bcher-kva.example": "xn--bcher-kva.example", "_a.b-c.d": "_a.b-c.d", "192.0.2.1": "192.0.2.1", "[2001:DB8:0::1]": "[2001:db8::1]", "[2001:db8::1]:22": "[2001:db8::1]:22",
		"[::ffff:192.0.2.1]:443": "192.0.2.1",
		"":                       "", ".": "", ":443": "", "a..b": "", "-a": "", "a-": "", "bücher.example": "", "a b": "", "a/b": "", "user@a": "", "a\n": "", "*.a": "", "a:0": "", "a:65536": "", "a:": "", "a:-1": "", "a:x": "",
		"::1": "", "[::1": "", "[fe80::1%lo]": "", "[192.0.2.1]": "", "[a]": "", "[::1]a": "", strings.Repeat("a.", 127) + "aa": "",
	} {
		if got, err := hosts.Canonical(text); got != want || (err == nil) != (want != "") {
			t.Errorf("%q: got %q, %v", text, got, err)
		}
	}
}

func TestPatternsStandForHosts(t *testing.T) {
	patterns := []string{"example.org", "*.example.net", "example.com:8443", "*.example.com:22"}
	for host, want := range map[string]bool{
		"example.org": true, "EXAMPLE.org:443": true, "example.org:80": false, "a.example.org": false, "example.org.evil": false, "evilexample.org": false,
		"a.example.net": true, "b.a.example.net": true, "example.net": false, "evilexample.net": false, "a.example.net:80": false,
		"example.com": false, "example.com:8443": true, "a.example.com:22": true, "a.example.com": false, "*.example.net": false, "": false,
	} {
		if got := hosts.Match(patterns, host); got != want {
			t.Errorf("%q: got %v", host, got)
		}
	}
	if hosts.Match([]string{"*", "*.", ""}, "example.org") {
		t.Error("a wrong pattern stands for something")
	}
}

func TestWrongPatternsAreRefused(t *testing.T) {
	for pattern, want := range map[string]bool{
		"example.org": true, "*.example.org:22": true, "[::1]:80": true, "*": false, "*.": false, "a.*.org": false, "*.*.org": false, "https://example.org": false, "": false,
	} {
		if err := hosts.CheckPattern(pattern); (err == nil) != want {
			t.Errorf("%q: %v", pattern, err)
		}
	}
}

func TestAddressesAreRecognized(t *testing.T) {
	for text, want := range map[string]string{"192.0.2.1:80": "192.0.2.1", "[2001:db8::1]": "2001:db8::1", "example.org": ""} {
		ip, ok := hosts.IP(text)
		if ok != (want != "") || ok && ip.String() != want {
			t.Errorf("%q: got %v, %v", text, ip, ok)
		}
	}
}

func FuzzHosts(f *testing.F) {
	for _, text := range []string{"example.org", "Example.org.:80", "[::1]:22", "[::ffff:1.2.3.4]", "*.a"} {
		f.Add(text)
	}
	f.Fuzz(func(t *testing.T, text string) {
		once, err := hosts.Canonical(text)
		if err != nil {
			return
		}
		if twice, err := hosts.Canonical(once); err != nil || twice != once {
			t.Errorf("%q became %q and then %q, %v", text, once, twice, err)
		}
		if strings.ContainsAny(once, "\n\r /@*%") || !hosts.Match([]string{once}, text) {
			t.Errorf("%q became %q", text, once)
		}
	})
}
