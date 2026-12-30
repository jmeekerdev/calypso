package applications

import (
	"slices"
	"strings"
	"testing"

	"github.com/jmeekerdev/calypso/internal/application"
	"github.com/jmeekerdev/calypso/internal/confine"
	"github.com/jmeekerdev/calypso/internal/policy"
)

func TestX11NeedsThePermissionAndADesktop(t *testing.T) {
	at := places{id: 1048600, sockets: &sockets{dir: "/run/x"}, accepted: []string{application.Display}}
	allowed := policy.Application{Name: "old", Permissions: []policy.Permission{policy.X11}}
	for _, tc := range []struct {
		p        policy.Application
		accepted []string
		want     bool
	}{{allowed, at.accepted, true}, {allowed, nil, false}, {policy.Application{Name: "new"}, at.accepted, false}} {
		at.accepted = tc.accepted
		s := spec(tc.p, application.Request{Program: "old"}, at)
		if got := slices.Contains(s.Environment, "DISPLAY=:0"); got != tc.want {
			t.Errorf("%s with %q: X11 is %v", tc.p.Name, tc.accepted, got)
		}
		if got := slices.Contains(s.Shown, confine.Shown{Source: "/run/x/x11", Target: "/tmp/.X11-unix/X0"}); got != tc.want {
			t.Errorf("%s with %q: the socket is there: %v", tc.p.Name, tc.accepted, got)
		}
	}
}

func TestXServerHasOnlyTheScreen(t *testing.T) {
	at := places{id: 1048600, data: "/data", runtime: "/runtime", sockets: &sockets{dir: "/run/x"}, accepted: []string{application.Display, application.Bus}}
	p := policy.Application{Name: "old", Permissions: []policy.Permission{policy.X11, policy.NetworkClient, policy.GPUGraphics}}
	s := x11Spec(spec(p, application.Request{Program: "old", Environment: []string{"LANG=de"}}, at), at)
	if !slices.Equal(s.Shown, []confine.Shown{{Source: "/run/x/display", Target: "/run/wayland.sock"}}) {
		t.Errorf("shown %+v", s.Shown)
	}
	if s.UID != 1048600 || s.GID != 1048600 || s.Client || s.Server || !s.Graphics || !s.Listens {
		t.Errorf("rights %+v", s)
	}
	if strings.Contains(strings.Join(s.Environment, " "), "LANG") {
		t.Errorf("environment %q", s.Environment)
	}
}

func TestHelpersFollowWhatTheApplicationHas(t *testing.T) {
	p := policy.Application{Name: "old", Permissions: []policy.Permission{policy.X11}}
	for _, tc := range []struct {
		p        policy.Application
		accepted []string
		want     string
	}{
		{p, []string{application.Display, application.Sound}, "x11 sound"}, {p, []string{application.Sound}, "sound"},
		{policy.Application{}, []string{application.Display}, ""},
	} {
		at := places{sockets: &sockets{dir: "/run/x"}, accepted: tc.accepted, soundServer: policy.Program{Path: "/store/pipewire-pulse"}}
		var names []string
		for _, h := range helpers(tc.p, spec(tc.p, application.Request{}, at), at) {
			names = append(names, h.name)
		}
		if got := strings.Join(names, " "); got != tc.want {
			t.Errorf("%q: got %q, want %q", tc.accepted, got, tc.want)
		}
	}
}
