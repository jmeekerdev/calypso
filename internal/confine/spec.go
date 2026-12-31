// Package confine starts a program so that it reaches only what its policy allows.
//
// The daemon starts a copy of itself in new namespaces. The copy builds the program's own view of the filesystem,
// gives up all rights that the program does not have, and then becomes the program.
package confine

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"runtime"
	"syscall"

	"github.com/jmeekerdev/calypso/internal/network"
	"github.com/jmeekerdev/calypso/internal/terminal"
)

// Files that the copy inherits, after standard input, output and error.
const (
	specFile   = 3
	resultFile = 4
	socketFile = 5 // Only if the program listens. The files that are lent to it follow.
	// firstSocket is where programs expect a socket that somebody else has opened for them.
	firstSocket = 3
)

// hostName is what programs take for the name of the machine.
const hostName = "localhost"

// Spec is what a program is and may do.
type Spec struct {
	Command     []string `json:"command"`
	Environment []string `json:"environment"`
	UID         uint32   `json:"uid"`
	GID         uint32   `json:"gid"`
	// Client and Server allow connecting and listening. Without both, the program has a network of its own.
	Client bool `json:"client"`
	Server bool `json:"server"`
	// Interfaces allows asking about network cards, their addresses and changes of the network.
	Interfaces bool `json:"interfaces"`
	// Listens tells that the program gets a socket from the daemon.
	Listens bool `json:"listens"`
	Application
}

// Application is what only programs that people start need.
type Application struct {
	// Graphics allows drawing with the graphics card.
	Graphics bool `json:"graphics"`
	// Sound shows what leads programs that know only ALSA to PipeWire.
	Sound bool `json:"sound"`
	// IsolatesParts allows the program to put parts of itself into namespaces with even fewer rights.
	IsolatesParts bool `json:"isolatesParts"`
	// Shown are files and directories that the program finds at other places than they are.
	Shown []Shown `json:"shown"`
	// Settings are the files and directories in /etc that the program sees.
	Settings []string `json:"settings"`
	// Closure is a file that lists what the program sees of /nix/store.
	Closure string `json:"closure"`
	// Packages of the distribution are all that the program sees of /usr, with those that they need. Without any, it sees all of /usr. The same packages decide what it sees of /opt.
	Packages []string `json:"packages,omitempty"`
	// Store lists more of it, which is known only when the program starts.
	Store []string `json:"store,omitempty"`
	// Files are made for this program, by their paths.
	Files map[string]string `json:"files"`
	// Lent are files of others, each of which comes as an open copy of its mount.
	Lent []Lent `json:"lent"`
	// Terminal tells which files of the program are a terminal of its own, if any.
	Terminal *terminal.Streams `json:"terminal,omitempty"`
	// Proxy is an address in the program's own network, at which somebody outside listens, if any.
	Proxy string `json:"proxy,omitempty"`
	// Home is where the program starts.
	Home string `json:"home"`
}

// Shown can be written if its permissions allow it.
type Shown struct {
	Source    string `json:"source"`
	Target    string `json:"target"`
	Directory bool   `json:"directory"`
}

// Lent is where the program finds a file or directory of somebody else.
type Lent struct {
	Path      string `json:"path"`
	Directory bool   `json:"directory"`
	// Covers means that it takes the place of something in what was lent before.
	Covers bool `json:"covers,omitempty"`
}

// Namespaces returns what the copy must not share with the daemon.
func (s Spec) Namespaces() uintptr {
	flags := uintptr(syscall.CLONE_NEWNS | syscall.CLONE_NEWIPC | syscall.CLONE_NEWUTS)
	if !s.networked() {
		flags |= syscall.CLONE_NEWNET
	}
	return flags
}

func (s Spec) networked() bool { return s.Client || s.Server }

// Send tells the copy what to become. It returns once the program runs or could not be started.
func (s Spec) Send(spec io.WriteCloser, result *net.UnixConn) (Opened, error) {
	if err := errors.Join(json.NewEncoder(spec).Encode(s), spec.Close()); err != nil {
		return Opened{}, err
	}
	opened, err := s.receiveOpened(result)
	if err == nil {
		// The other end closes by itself when the program starts.
		var problem []byte
		if problem, err = io.ReadAll(result); err == nil && len(problem) > 0 {
			err = errors.New(string(problem))
		}
	}
	if err != nil {
		return Opened{}, errors.Join(err, opened.Close())
	}
	return opened, nil
}

// Main is the program of the copy. It returns only on failure.
func Main() {
	// Several of the rights below belong to a thread, and the thread that starts the program passes on its own.
	runtime.LockOSThread()
	syscall.CloseOnExec(specFile)
	syscall.CloseOnExec(resultFile)
	err := become(os.NewFile(specFile, "spec"))
	_, _ = fmt.Fprint(os.NewFile(resultFile, "result"), err)
	os.Exit(1)
}

// check refuses root, because nothing here is meant to take its rights away.
func (s Spec) check() error {
	if s.UID == 0 || s.GID == 0 {
		return errors.New("isolated programs cannot run as root")
	}
	return nil
}

func (s Spec) goHome() error {
	if s.Home == "" {
		return nil
	}
	return syscall.Chdir(s.Home)
}

func become(spec io.ReadCloser) error {
	var s Spec
	if err := errors.Join(json.NewDecoder(spec).Decode(&s), spec.Close()); err != nil {
		return fmt.Errorf("read what to start: %w", err)
	}
	if err := s.check(); err != nil {
		return err
	}
	s.keepFiles()
	if !s.networked() {
		if err := network.EnableLoopback(); err != nil {
			return err
		}
	}
	if err := syscall.Sethostname([]byte(hostName)); err != nil {
		return fmt.Errorf("hide the name of the machine: %w", err)
	}
	if err := s.enterView(); err != nil {
		return err
	}
	for _, step := range []func() error{s.goHome, s.openForOthers, s.restrict} {
		if err := step(); err != nil {
			return err
		}
	}
	if s.Listens {
		if err := syscall.Dup3(socketFile, firstSocket, 0); err != nil {
			return fmt.Errorf("pass on the socket: %w", err)
		}
	}
	return fmt.Errorf("start %s: %w", s.Command[0], syscall.Exec(s.Command[0], s.Command, s.Environment))
}
