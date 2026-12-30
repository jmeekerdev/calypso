// Package layout names the paths that the daemon, the starter and the portal agree on.
package layout

import "github.com/jmeekerdev/calypso/internal/brand"

// Starter is the program that stands in place of those that are started with isolation.
var Starter = brand.Name + "-run"

// Portal is what our portal is called on the message bus. The desktop has its own, under the public name.
var Portal = "local." + brand.Name + ".Portal"

// Microphone is an interface that our portal has for whoever starts applications.
var Microphone = "local." + brand.Name + ".Microphone"

// Hosts is the same for the proxy, which asks about hosts.
var Hosts = "local." + brand.Name + ".Hosts"

// PublicPortal is the name that toolkits know. The filter leads isolated applications from there to ours.
const PublicPortal = "org.freedesktop.portal.Desktop"

// Confine is the argument with which the daemon starts itself to isolate a program.
const Confine = "confine"

// UsersDir has a directory in memory for everyone who is logged in, which only they can enter.
const UsersDir = "/run/user"

// AccountsFile lists the users of the machine.
const AccountsFile = "/etc/passwd"

// PolicyFile says which applications are isolated. Changes count from the next start of an application.
var PolicyFile = "/etc/" + brand.Name + "/policy.json"

// ConfigDir has a file for each isolated application, from which calypso-setup creates the policy.
var ConfigDir = "/etc/" + brand.Name + "/applications"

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
	// ProgramPath is where the system has its programs.
	ProgramPath = "/usr/bin:/bin"
	// DataPath has their icons, themes and the like.
	DataPath = "/usr/share"
)

// Paths that an application sees.
const (
	ApplicationHome    = "/home/user"
	ApplicationDisplay = "/run/wayland.sock"
	ApplicationBus     = "/run/bus.sock"
	ApplicationSound   = "/run/pipewire.sock"
	// ApplicationX11 is where programs look for the first X server.
	ApplicationX11 = "/tmp/.X11-unix/X0"
	// ApplicationSockets has those of the user that it may use. Links in its runtime directory lead there.
	ApplicationSockets = "/run/sockets"
	// ApplicationProxy is where it reaches other hosts, in a network of its own.
	ApplicationProxy = "127.0.0.1:3128"
	// ApplicationFiles has what a person lets the application use of their own files.
	ApplicationFiles = "/run/open"
)
