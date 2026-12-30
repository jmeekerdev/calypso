package policy_test

import (
	"os"
	"path/filepath"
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
		policy.NetworkClient: false, policy.AudioPlayback: false, policy.GPUGraphics: false, policy.OpenLinks: false,
	} {
		if got := permission.Asks(); got != want {
			t.Errorf("%s: got %v", permission, got)
		}
	}
}

func TestWrongPoliciesAreRefused(t *testing.T) {
	path := filepath.Join(t.TempDir(), "policy.json")
	for content, want := range map[string]bool{
		`{"applications": [{"name": "notes", "package": "/a", "permissions": ["gpu.graphics"], "users": ["ann"]}]}`: true,
		`{}`: true, ``: false,
		`{"soundServer": {"path": "/bin/pipewire-pulse", "closure": "/paths"}}`: true,
		`{"soundServer": {"path": "pipewire-pulse"}}`:                           false,
		`{"soundServer": {"path": "/bin/pipewire-pulse", "closure": "paths"}}`:  false,
		`{"shared": "/a"}`: true, `{"shared": "a"}`: false,
		`{"applications": [{"name": "notes", "package": "/a", "closure": "/paths"}]}`:                                                                     true,
		`{"applications": [{"name": "notes", "package": "/a", "closure": "paths"}]}`:                                                                      false,
		`{"applications": [{"name": "notes", "package": "/a", "packages": ["notes", "gtk4"]}], "soundServer": {"path": "/usr/bin/x", "packages": ["x"]}}`: true,
		`{"applications": [{"name": "notes", "package": "/a", "packages": ["../notes"]}]}`:                                                                false,
		`{"applications": [{"name": "notes", "package": "/a", "packages": [""]}]}`:                                                                        false,
		`{"applications": [{"name": "notes", "package": "/a", "packages": ["notes"], "closure": "/paths"}]}`:                                              false,
		`{"soundServer": {"path": "/usr/bin/x", "packages": ["x"], "closure": "/paths"}}`:                                                                 false,
		`{"applications": [{"name": "notes", "package": "a"}]}`:                                                                                           false,
		`{"applications": [{"name": "../notes", "package": "/a"}]}`:                                                                                       false,
		`{"applications": [{"name": "", "package": "/a"}]}`:                                                                                               false,
		`{"applications": [{"name": "a", "package": "/a"}, {"name": "a", "package": "/b"}]}`:                                                              false,
		`{"applications": [{"name": "notes", "package": "/a", "permissions": ["everything"]}]}`:                                                           false,
		`{"applications": [{"name": "notes", "package": "/a", "sockets": ["hub/x.sock"]}]}`:                                                               true,
		`{"applications": [{"name": "notes", "package": "/a", "sockets": ["../x.sock"]}]}`:                                                                false,
		`{"applications": [{"name": "notes", "package": "/a", "sockets": ["/run/x.sock"]}]}`:                                                              false,
		`{"applications": [{"name": "notes", "package": "/a", "sockets": ["hub//x.sock"]}]}`:                                                              false,
		`{"applications": [{"name": "notes", "package": "/a", "sockets": ["."]}]}`:                                                                        false,
		`{"applications": [{"name": "notes", "package": "/a", "sockets": [""]}]}`:                                                                         false,
		`{"applications": [{"name": "notes", "package": "/a", "folders": ["Downloads"]}]}`:                                                                true,
		`{"applications": [{"name": "notes", "package": "/a", "folders": ["."]}]}`:                                                                        false,
		`{"applications": [{"name": "notes", "package": "/a", "folders": ["../bob"]}]}`:                                                                   false,
		`{"applications": [{"name": "notes", "package": "/a", "readable": [".gitconfig", ".config/a", ".config/b"]}]}`:                                    true,
		`{"applications": [{"name": "notes", "package": "/a", "readable": ["."]}]}`:                                                                       false,
		`{"applications": [{"name": "notes", "package": "/a", "readable": ["/etc"]}]}`:                                                                    false,
		`{"applications": [{"name": "notes", "package": "/a", "readable": ["a"], "folders": ["a/b"]}]}`:                                                   false,
		`{"applications": [{"name": "notes", "package": "/a", "readable": ["a/b"], "folders": ["a"]}]}`:                                                   false,
		`{"applications": [{"name": "notes", "package": "/a", "readable": ["a", "a/b"]}]}`:                                                                false,
		`{"applications": [{"name": "notes", "package": "/a", "readable": ["a", "a"]}]}`:                                                                  false,
		`{"applications": [{"name": "notes", "package": "/a", "readable": ["a"], "folders": ["ab"]}]}`:                                                    true,
		`{"applications": [{"name": "notes", "package": "/a", "user": ["ann"]}]}`:                                                                         false,
		`{"applications": [{"name": "notes", "package": "/a", "permissions": ["network.client"], "localPorts": [80]}]}`:                                   true,
		`{"applications": [{"name": "notes", "package": "/a", "permissions": ["network.client"], "localPorts": [0]}]}`:                                    false,
		`{"applications": [{"name": "notes", "package": "/a", "permissions": ["network.client"], "localPorts": [65536]}]}`:                                false,
		`{"applications": [{"name": "notes", "package": "/a", "permissions": ["network.server"], "localPorts": [80]}]}`:                                   false,
		`{"applications": [{"name": "notes", "package": "/a", "permissions": ["network.client", "network.interfaces"]}]}`:                                 true,
		`{"applications": [{"name": "notes", "package": "/a", "permissions": ["network.server", "network.interfaces"]}]}`:                                 true,
		`{"applications": [{"name": "notes", "package": "/a", "permissions": ["network.interfaces"]}]}`:                                                   false,
		`{"applications": [{"name": "notes", "package": "/a", "permissions": ["network.hosts"], "hosts": ["a.org", "*.b.org:22"]}]}`:                      true,
		`{"applications": [{"name": "notes", "package": "/a", "permissions": ["network.hosts"]}]}`:                                                        true,
		`{"applications": [{"name": "notes", "package": "/a", "permissions": ["network.hosts"], "hosts": ["https://a.org"]}]}`:                            false,
		`{"applications": [{"name": "notes", "package": "/a", "hosts": ["a.org"]}]}`:                                                                      false,
		`{"applications": [{"name": "notes", "package": "/a", "permissions": ["network.hosts", "network.client"]}]}`:                                      false,
		`{"applications": [{"name": "notes", "package": "/a", "permissions": ["network.hosts", "network.server"]}]}`:                                      false,
		`{"applications": [{"name": "notes", "package": "/a", "permissions": ["folder.current", "git.write"]}]}`:                                          true,
		`{"applications": [{"name": "notes", "package": "/a", "permissions": ["git.write"]}]}`:                                                            false,
		`{"applications": [{"name": "notes", "package": "/a", "permissions": ["tools.develop"]}], "nixStore": "/b"}`:                                      true,
		`{"applications": [{"name": "notes", "package": "/a"}], "nixStore": "b"}`:                                                                         false,
		`{"applications": [{"name": "notes", "package": "/a", "tools": ["/b"]}]}`:                                                                         true,
		`{"applications": [{"name": "notes", "package": "/a", "tools": ["b"]}]}`:                                                                          false,
		`{"applications": [{"name": "notes", "package": "/a", "tools": ["/b:/c"]}]}`:                                                                      false,
	} {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if p, err := policy.Load(path); (err == nil) != want || err != nil && len(p.Applications) > 0 {
			t.Errorf("%s: got %+v, %v", content, p, err)
		}
	}
}

func TestIDsAvoidThoseOfContainers(t *testing.T) {
	const lastSubordinate, firstForeign = 100000 + 29000*65536 - 1, 2147352576
	if policy.FirstApplicationID <= lastSubordinate || policy.ApplicationGroup >= firstForeign {
		t.Error("NixOS or systemd uses some of the IDs")
	}
}
