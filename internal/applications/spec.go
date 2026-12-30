package applications

import (
	"fmt"
	"path/filepath"

	"github.com/jmeekerdev/calypso/internal/application"
	"github.com/jmeekerdev/calypso/internal/confine"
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
	soundServer string
}

// usePortals tells GTK, Qt and xdg-open to ask the user's desktop for files, links and settings.
var usePortals = []string{"GTK_USE_PORTAL=1", "GDK_DEBUG=portals", "QT_QPA_PLATFORMTHEME=xdgdesktopportal", "NIXOS_XDG_OPEN_USE_PORTAL=1"}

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
		Command: append([]string{filepath.Join(p.Package, programs, r.Program)}, r.Arguments...), UID: at.id, GID: at.id,
		Environment: append(application.Harmless(r.Environment),
			"PATH="+layout.ProgramPath, "XDG_DATA_DIRS="+layout.DataPath, "HOME="+layout.ApplicationHome, "USER=user", "LOGNAME=user", "XDG_RUNTIME_DIR="+runtimeDir),
		Client: p.Allows(policy.NetworkClient), Server: p.Allows(policy.NetworkServer),
		Application: confine.Application{
			Graphics:      p.Allows(policy.GPUGraphics) || p.Allows(policy.GPUCompute),
			IsolatesParts: p.Allows(policy.InnerSandbox),
			Home:          layout.ApplicationHome, Files: accountFiles(at.id),
			Shown: []confine.Shown{
				{Source: at.data, Target: layout.ApplicationHome, Directory: true}, {Source: at.runtime, Target: runtimeDir, Directory: true},
			},
		},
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
	return s
}

// accountFiles name the application's own account, which no other list has, and nobody else.
func accountFiles(id uint32) map[string]string {
	return map[string]string{
		"/etc/passwd": fmt.Sprintf("root:x:0:0::/root:/nonexistent\nuser:x:%d:%d::%s:/bin/sh\n", id, id, layout.ApplicationHome),
		"/etc/group":  fmt.Sprintf("root:x:0:\nuser:x:%d:\n", id),
	}
}
