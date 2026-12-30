package applications

import (
	"slices"
	"testing"

	"github.com/jmeekerdev/calypso/internal/application"
	"github.com/jmeekerdev/calypso/internal/devshell"
	"github.com/jmeekerdev/calypso/internal/policy"
	"github.com/jmeekerdev/calypso/internal/terminal"
)

func TestOnlyDeclaredApplicationsIsolateTheirParts(t *testing.T) {
	for _, want := range []bool{false, true} {
		p := policy.Application{Name: "browser", Permissions: []policy.Permission{policy.NetworkClient}}
		if want {
			p.Permissions = append(p.Permissions, policy.InnerSandbox)
		}
		if got := spec(p, application.Request{Program: "browser"}, places{}).IsolatesParts; got != want {
			t.Errorf("with %q: %v", p.Permissions, got)
		}
	}
}

func TestOnlyDeclaredApplicationsGetATerminal(t *testing.T) {
	r := application.Request{Program: "notes", Terminal: &terminal.Streams{Input: true}}
	for _, permissions := range [][]policy.Permission{nil, {policy.Terminal}} {
		s := spec(policy.Application{Permissions: permissions}, r, places{shared: "/shared"})
		described := slices.Contains(s.Environment, "TERMINFO_DIRS=/shared/share/terminfo")
		if want := permissions != nil; (s.Terminal != nil) != want || described != want {
			t.Errorf("%v: got %+v", permissions, s)
		}
	}
}

func TestOnlyDeclaredApplicationsReachTheProxy(t *testing.T) {
	for _, permissions := range [][]policy.Permission{nil, {policy.NetworkHosts}} {
		p := policy.Application{Permissions: permissions}
		s := spec(p, application.Request{}, places{shell: devshell.Shell{Variables: map[string]string{"https_proxy": "http://x"}}})
		want := permissions != nil
		uses := slices.Contains(s.Environment, "https_proxy=http://127.0.0.1:3128") && slices.Contains(s.Environment, "HTTP_PROXY=http://127.0.0.1:3128")
		if (s.Proxy != "") != want || uses != want || slices.Contains(s.Settings, "ssl/certs") != want {
			t.Errorf("%v: got %+v", permissions, s)
		}
		if s.Client || s.Server || slices.Contains(s.Settings, "resolv.conf") {
			t.Errorf("%v: it has a network of its own: %+v", permissions, s)
		}
	}
}
