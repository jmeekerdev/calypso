// Package layout names the paths that the daemon, the starter and the portal agree on.
package layout

import "github.com/jmeekerdev/calypso/internal/brand"

// Dir has our own programs. On NixOS, they will be in the store instead.
var Dir = "/usr/lib/" + brand.Name

// Application is the program that stands in place of those that are started with isolation.
var Application = Dir + "/run"

// Dialog shows a question or the file picker.
const Dialog = "/usr/bin/quickadapt-dialog"

// Confine is the argument with which the daemon starts itself to isolate a program.
const Confine = "confine"

// UsersDir has a directory in memory for everyone who is logged in, which only they can enter.
const UsersDir = "/run/user"

// ResolverFile tells programs which name servers there are.
const ResolverFile = "/etc/resolv.conf"

// What belongs to the daemon. Only root can enter the directories.
var (
	RuntimeDir = "/run/" + brand.Name
	StateDir   = "/var/lib/" + brand.Name
	// NextRoot is an empty directory on which the view of a program is built.
	NextRoot = RuntimeDir + "/root"
	// Socket is where the daemon is asked to start applications. Everyone can reach it.
	Socket = "/run/" + brand.Name + ".sock"
	// ApplicationData has the data of each application for each user, and ApplicationRuntime what is needed while it runs.
	ApplicationData    = StateDir + "/data"
	ApplicationRuntime = RuntimeDir + "/applications"
	// PermissionStore has what each person has decided about the permissions of their applications.
	PermissionStore = StateDir + "/permissions"
)

const (
	// ApplicationPrograms has a directory for each isolated application with its real programs.
	ApplicationPrograms = "/applications"
	// ApplicationNames is a file next to them with the names that the application may have on the message bus.
	ApplicationNames = "names"
)

// Paths that an application sees.
const (
	ApplicationHome    = "/home/user"
	ApplicationDisplay = "/run/wayland.sock"
	ApplicationBus     = "/run/bus.sock"
	ApplicationSound   = "/run/pipewire.sock"
	// ApplicationX11 is where programs look for the first X server.
	ApplicationX11 = "/tmp/.X11-unix/X0"
	// ApplicationFiles has what a person lets the application use of their own files.
	ApplicationFiles = "/run/open"
)
