package applications

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/jmeekerdev/calypso/internal/accounts"
	"github.com/jmeekerdev/calypso/internal/application"
	"github.com/jmeekerdev/calypso/internal/devshell"
	"github.com/jmeekerdev/calypso/internal/policy"
)

func TestToolsComeAfterTheApplication(t *testing.T) {
	p := policy.Application{Package: "/a", Tools: []string{"/t", "/u"}}
	shell := map[string]string{"PATH": "/s/bin:/r/bin", "XDG_DATA_DIRS": "/s/share"}
	for _, tc := range []struct {
		shell map[string]string
		want  []string
	}{
		{nil, []string{"PATH=/a/bin:/t/bin:/u/bin:/usr/bin:/bin", "XDG_DATA_DIRS=/a/share:/b/share"}},
		{shell, []string{"PATH=/a/bin:/s/bin:/r/bin:/t/bin:/u/bin:/usr/bin:/bin", "XDG_DATA_DIRS=/a/share:/s/share:/b/share"}},
	} {
		got := systemEnvironment(p, "/b", tc.shell)
		for _, variable := range tc.want {
			if !slices.Contains(got, variable) {
				t.Errorf("%s is not in %q", variable, got)
			}
		}
	}
}

func TestTheShellDoesNotReplaceVariablesOfTheIsolation(t *testing.T) {
	shell := devshell.Shell{Paths: []string{"/nix/store/a-x"}, Variables: map[string]string{
		"CC": "gcc", "USER": "root", "LANG": "C", "XDG_RUNTIME_DIR": "/x", "WAYLAND_DISPLAY": "x", "PATH": "/s/bin",
	}}
	r := application.Request{Environment: []string{"LANG=de", "CC=evil", "SECRET=x"}}
	s := spec(policy.Application{Package: "/a"}, r, places{id: 7, shell: shell, accepted: []string{application.Display}, sockets: &sockets{}})
	values := map[string]string{}
	for _, variable := range s.Environment {
		name, value, _ := strings.Cut(variable, "=")
		if _, twice := values[name]; twice {
			t.Errorf("%s is there twice", name)
		}
		values[name] = value
	}
	if values["CC"] != "gcc" || values["USER"] != "user" || values["LANG"] != "de" || values["XDG_RUNTIME_DIR"] == "/x" || values["WAYLAND_DISPLAY"] == "x" || values["SECRET"] != "" {
		t.Errorf("got %q", s.Environment)
	}
	if !slices.Equal(s.Store, shell.Paths) {
		t.Errorf("got %q", s.Store)
	}
}

func TestTheShellNeedsThePermission(t *testing.T) {
	user := accounts.User{UID: uint32(os.Getuid()), GID: uint32(os.Getgid())}
	develops := policy.Application{Permissions: []policy.Permission{policy.DevelopmentTools}}
	wrong := application.Request{Shell: "/etc/passwd"}
	for _, tc := range []struct {
		start start
		want  bool
	}{
		{start{user: user, request: wrong, nixStore: "/x"}, true}, // It does not even look.
		{start{user: user, application: develops, nixStore: "/x"}, true},
		{start{user: user, application: develops, request: wrong, nixStore: "/x"}, false},
		{start{user: user, application: develops, request: wrong}, false},
	} {
		if got, err := shellOf(tc.start); (err == nil) != tc.want || len(got.Paths) > 0 {
			t.Errorf("%+v: got %+v, %v", tc.start, got, err)
		}
	}
}

// A shell that cannot be read must not lead to an application that lacks half of its tools.
func TestAWrongShellStopsTheStart(t *testing.T) {
	s := strangeServer(t, t.TempDir())
	s.data.dir = filepath.Join(t.TempDir(), "data")
	a := start{application: policy.Application{Name: "agent", Permissions: []policy.Permission{policy.DevelopmentTools}}, request: application.Request{Shell: "/x"}, nixStore: "/x"}
	if _, _, err := s.launch(application.Connection{}, a); err == nil || !strings.Contains(err.Error(), "nix develop") {
		t.Errorf("got %v", err)
	}
}
