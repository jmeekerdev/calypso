package applications

import (
	"path/filepath"
	"slices"

	"github.com/jmeekerdev/calypso/internal/application"
	"github.com/jmeekerdev/calypso/internal/confine"
	"github.com/jmeekerdev/calypso/internal/layout"
)

// playsPulse tells whether programs for PulseAudio find a server.
func playsPulse(at places) bool {
	return at.soundServer.Path != "" && slices.Contains(at.accepted, application.Sound)
}

// soundSpec isolates the server for programs that know only PulseAudio like the application, but it does not even see its data.
func soundSpec(s confine.Spec, at places) confine.Spec {
	return confine.Spec{
		Command: []string{at.soundServer.Path}, UID: s.UID, GID: s.GID, Listens: true,
		Environment: []string{
			"PATH=" + layout.ProgramPath, "HOME=/", "LISTEN_FDS=1", "PULSE_RUNTIME_PATH=" + filepath.Dir(at.sound),
			"XDG_RUNTIME_DIR=/run", "PIPEWIRE_REMOTE=" + layout.ApplicationSound,
		},
		Application: confine.Application{
			Files: s.Files, Settings: soundServerSettings, Closure: at.soundServer.Closure, Packages: at.soundServer.Packages,
			// It has its own socket already, but refuses to start if there is nothing at that path.
			Shown: []confine.Shown{{Source: at.sockets.path(application.Sound), Target: layout.ApplicationSound}, {Source: at.sound, Target: at.sound}},
		},
	}
}
