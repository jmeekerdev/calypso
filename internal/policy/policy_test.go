package policy_test

import (
	"testing"

	"github.com/jmeekerdev/calypso/internal/policy"
)

func TestApplicationsWithoutUsersAreForEveryone(t *testing.T) {
	for _, tc := range []struct {
		users []string
		want  bool
	}{{nil, true}, {[]string{"ann"}, true}, {[]string{"bob"}, false}} {
		if got := (policy.Application{Users: tc.users}).IsFor("ann"); got != tc.want {
			t.Errorf("for %q: got %v", tc.users, got)
		}
	}
}

func TestOnlyDeclaredPermissionsAreAllowed(t *testing.T) {
	a := policy.Application{Permissions: []policy.Permission{policy.Camera}}
	if !a.Allows(policy.Camera) || a.Allows(policy.Microphone) {
		t.Errorf("%+v allows something else", a)
	}
}

func TestPermissionsAboutPrivacyAsk(t *testing.T) {
	for permission, want := range map[policy.Permission]bool{
		policy.Microphone: true, policy.Camera: true, policy.Location: true, policy.ScreenCapture: true,
		policy.NetworkClient: false, policy.AudioPlayback: false, policy.GPUGraphics: false,
	} {
		if got := permission.Asks(); got != want {
			t.Errorf("%s: got %v", permission, got)
		}
	}
}
