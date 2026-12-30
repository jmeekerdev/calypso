package applications

import (
	"testing"

	"github.com/jmeekerdev/calypso/internal/application"
	"github.com/jmeekerdev/calypso/internal/policy"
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
