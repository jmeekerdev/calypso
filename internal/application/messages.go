package application

import (
	"slices"
	"strings"
	"syscall"

	"github.com/jmeekerdev/calypso/internal/terminal"
)

// Messages follow in this order: Request, Offer, Decision, Started, any number of Signals, and Ended.
// Instead of an Offer, the daemon can also send Started with an error at once.

// Streams is the number of files for input, output and errors.
const Streams = 3

// Request names what to start. It comes with files for input, output and errors, and one for each of Files, and those of Folder.
type Request struct {
	// Manage replaces all else, comes without files and is answered with Managed.
	Manage *Manage `json:"manage,omitempty"`
	// Share replaces all else, too, and is answered with Shared.
	Share       *Share     `json:"share,omitempty"`
	Program     string     `json:"program"`
	Arguments   []string   `json:"arguments"`
	Environment []string   `json:"environment"`
	Files       []Argument `json:"files"`
	// Folder is the current one, which only some applications get.
	Folder *Folder `json:"folder,omitempty"`
	// Shell is the file that describes the shell of "nix develop" in which the program is started, if it is one.
	Shell string `json:"shell,omitempty"`
	// Terminal tells which of input, output and errors are one, or is missing if there is none.
	Terminal *terminal.Streams `json:"terminal,omitempty"`
}

// Names of the sockets in an Offer, through which the application reaches the desktop, the message bus of its user and PipeWire.
const (
	Display = "display"
	Bus     = "bus"
	Sound   = "sound"
)

// Offer comes with a listening socket for each name, on which others can let the application connect.
type Offer struct {
	Application string `json:"application"`
	// Instance is another one each time.
	Instance string   `json:"instance"`
	Sockets  []string `json:"sockets"`
	// UserSockets are the paths in the user's runtime directory to which some of the sockets lead, by their names.
	UserSockets map[string]string `json:"userSockets,omitempty"`
	// BusNames are those that the application may have on the message bus.
	BusNames []string `json:"busNames"`
	// Plays and Records allow using speakers and the microphone.
	Plays   bool `json:"plays"`
	Records bool `json:"records"`
	// AsksToRecord means that the user decides once the application wants to record.
	AsksToRecord bool `json:"asksToRecord"`
	// Remembered are the paths of files that the application may use since an earlier time.
	Remembered []string `json:"remembered"`
	Error      string   `json:"error,omitempty"`
}

// Decision starts the application. It comes with an open file for each of Files.
type Decision struct {
	// Sockets are those on which somebody listens.
	Sockets []string `json:"sockets"`
	// Files are those of the remembered ones that are still there.
	Files []string `json:"files"`
}

// Started tells whether it runs. It comes with the other end of the terminal and the socket of the proxy, if the application has them.
type Started struct {
	// Terminal tells whether it has one, and Input whether it reads what comes from elsewhere.
	Terminal bool `json:"terminal,omitempty"`
	Input    bool `json:"input,omitempty"`
	// Proxy is what the application may reach in this way, or missing if it cannot.
	Proxy *Proxy `json:"proxy,omitempty"`
	Error string `json:"error,omitempty"`
}

// Proxy names the hosts that need no question.
type Proxy struct {
	Hosts []string `json:"hosts"`
}

// Signal is passed on to the application.
type Signal struct {
	Number syscall.Signal `json:"number"`
}

// Signals are those that ask a program to end, which are the only ones that are passed on.
var Signals = []syscall.Signal{syscall.SIGHUP, syscall.SIGINT, syscall.SIGQUIT, syscall.SIGTERM}

// Ended tells how it ended.
type Ended struct {
	// Stopped means that it has not ended, but waits for the signal to continue.
	Stopped bool   `json:"stopped,omitempty"`
	Status  int    `json:"status"`
	Problem string `json:"problem,omitempty"`
}

// harmless variables describe the language, the look and the desktop. All others stay outside, because they may hold secrets.
var harmless = []string{
	"COLORTERM", "DESKTOP_STARTUP_ID", "LANG", "LANGUAGE", "NO_COLOR", "TERM", "TZ",
	"XCURSOR_SIZE", "XCURSOR_THEME", "XDG_ACTIVATION_TOKEN", "XDG_CURRENT_DESKTOP", "XDG_SESSION_DESKTOP",
}

// Harmless returns the variables that an application may know.
func Harmless(environment []string) (kept []string) {
	for _, variable := range environment {
		name, _, _ := strings.Cut(variable, "=")
		if slices.Contains(harmless, name) || strings.HasPrefix(name, "LC_") {
			kept = append(kept, variable)
		}
	}
	return kept
}
