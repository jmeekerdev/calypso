package applications

import (
	"cmp"
	"path/filepath"
	"slices"

	"github.com/jmeekerdev/calypso/internal/application"
	"github.com/jmeekerdev/calypso/internal/confine"
	"github.com/jmeekerdev/calypso/internal/devshell"
	"github.com/jmeekerdev/calypso/internal/layout"
	"github.com/jmeekerdev/calypso/internal/policy"
	"github.com/jmeekerdev/calypso/internal/runtimedir"
)

// places are what an application has on this machine.
type places struct {
	id            uint32
	data, runtime string
	// accepted names those sockets on which somebody listens.
	sockets  *sockets
	accepted []string
	// sound is where programs for PulseAudio connect.
	sound string
	// soundServer is the program that serves them, if there is one.
	soundServer policy.Program
	// shared has icons and the like, or is empty if they are in /usr.
	shared string
	// folder is where the application starts, or empty if that is its own home.
	folder string
	// shell has the tools of the project.
	shell devshell.Shell
}

// usePortals tells GTK, Qt, xdg-open and libnotify to ask the user's desktop for files, links, settings and notifications.
var usePortals = []string{"GTK_USE_PORTAL=1", "GDK_DEBUG=portals", "QT_QPA_PLATFORMTHEME=xdgdesktopportal", "NIXOS_XDG_OPEN_USE_PORTAL=1", "NOTIFY_FORCE_PORTAL=1"}

// useProxy is what most programs in a terminal know. They reach their own servers without it.
var useProxy = []string{
	"http_proxy=http://" + layout.ApplicationProxy, "https_proxy=http://" + layout.ApplicationProxy, "no_proxy=localhost,127.0.0.1,::1",
	"HTTP_PROXY=http://" + layout.ApplicationProxy, "HTTPS_PROXY=http://" + layout.ApplicationProxy, "NO_PROXY=localhost,127.0.0.1,::1",
	"NODE_USE_ENV_PROXY=1",
}

// ways lead the application to each socket.
var ways = map[string]struct {
	target      string
	environment []string
}{
	application.Display: {layout.ApplicationDisplay, []string{"WAYLAND_DISPLAY=" + layout.ApplicationDisplay, "XDG_SESSION_TYPE=wayland"}},
	application.Bus:     {layout.ApplicationBus, append([]string{"DBUS_SESSION_BUS_ADDRESS=unix:path=" + layout.ApplicationBus}, usePortals...)},
	application.Sound:   {layout.ApplicationSound, []string{"PIPEWIRE_REMOTE=" + layout.ApplicationSound}},
}

// spec tells how to isolate an application.
func spec(p policy.Application, r application.Request, at places) confine.Spec {
	runtimeDir := runtimedir.Path(at.id)
	s := confine.Spec{
		Command: append([]string{filepath.Join(p.Root(), programs, r.Program)}, r.Arguments...), UID: at.id, GID: at.id,
		Environment: slices.Concat(application.Harmless(r.Environment), systemEnvironment(p, at.shared, at.shell.Variables),
			[]string{"HOME=" + layout.ApplicationHome, "USER=user", "LOGNAME=user", "XDG_RUNTIME_DIR=" + runtimeDir}),
		Client: p.Allows(policy.NetworkClient), Server: p.Allows(policy.NetworkServer), Interfaces: p.Allows(policy.NetworkInterfaces),
		Application: confine.Application{
			Graphics:      p.Allows(policy.GPUGraphics) || p.Allows(policy.GPUCompute),
			IsolatesParts: p.Allows(policy.InnerSandbox),
			Home:          cmp.Or(at.folder, layout.ApplicationHome), Settings: settings(p), Closure: p.Closure, Packages: p.Packages, Store: at.shell.Paths, Files: ownFiles(p, at.id),
			Shown: []confine.Shown{
				{Source: at.data, Target: layout.ApplicationHome, Directory: true}, {Source: at.runtime, Target: runtimeDir, Directory: true},
			},
		},
	}
	if p.Allows(policy.NetworkHosts) {
		s.Proxy, s.Environment = layout.ApplicationProxy, append(s.Environment, useProxy...)
	}
	if p.Allows(policy.Terminal) {
		s.Terminal = r.Terminal
		if at.shared != "" {
			s.Environment = append(s.Environment, "TERMINFO_DIRS="+filepath.Join(at.shared, "share/terminfo"))
		}
	}
	for _, name := range at.accepted {
		way, ok := ways[name]
		if !ok {
			continue // It is one of the user, which is shown elsewhere.
		}
		s.Shown = append(s.Shown, confine.Shown{Source: at.sockets.path(name), Target: way.target})
		s.Environment = append(s.Environment, way.environment...)
	}
	s.Shown = append(s.Shown, showUserSockets(p, at)...)
	if playsPulse(at) {
		// The path is the same outside, because the sound server recognizes its socket by it.
		s.Shown = append(s.Shown, confine.Shown{Source: at.sound, Target: at.sound})
		s.Environment = append(s.Environment, "PULSE_SERVER=unix:"+at.sound)
	}
	if usesX11(p, at) {
		s.Shown = append(s.Shown, confine.Shown{Source: at.sockets.path(x11Name), Target: layout.ApplicationX11})
		s.Environment = append(s.Environment, "DISPLAY="+x11Display)
	}
	s.Environment = withShell(s.Environment, at.shell.Variables)
	return s
}
