package applications

import (
	"slices"

	"github.com/jmeekerdev/calypso/internal/application"
	"github.com/jmeekerdev/calypso/internal/confine"
	"github.com/jmeekerdev/calypso/internal/layout"
	"github.com/jmeekerdev/calypso/internal/policy"
)

const (
	// xServer starts Xwayland, and shows its windows like those of other programs.
	xServer = "/usr/bin/xwayland-satellite"
	// x11Name is the socket for one application, whose server therefore is always the first one.
	x11Name    = "x11"
	x11Display = ":0"
)

// usesX11 is false without a desktop, because the server is a program of that.
func usesX11(p policy.Application, at places) bool {
	return p.Allows(policy.X11) && slices.Contains(at.accepted, application.Display)
}

// x11Spec isolates the X server like the application, but it sees neither its data nor the network.
func x11Spec(s confine.Spec, at places) confine.Spec {
	// It has been tested with OpenGL ES only. Without the permission, the server draws with the processor.
	drawing := "none"
	if s.Graphics {
		drawing = "es"
	}
	return confine.Spec{
		Command: []string{xServer, x11Display, "-listenfd", "3", "-glamor", drawing}, UID: s.UID, GID: s.GID, Listens: true,
		// It creates files in its runtime directory. Nobody else sees them there.
		Environment: []string{"PATH=" + layout.ProgramPath, "HOME=/", "XDG_RUNTIME_DIR=/tmp", "WAYLAND_DISPLAY=" + layout.ApplicationDisplay},
		Application: confine.Application{
			Graphics: s.Graphics, Files: s.Files, Settings: basicSettings, Closure: s.Closure, Packages: s.Packages,
			Shown: []confine.Shown{{Source: at.sockets.path(application.Display), Target: layout.ApplicationDisplay}},
		},
	}
}
