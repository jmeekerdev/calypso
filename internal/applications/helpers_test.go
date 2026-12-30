package applications

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/jmeekerdev/calypso/internal/application"
	"github.com/jmeekerdev/calypso/internal/confine"
	"github.com/jmeekerdev/calypso/internal/mounts"
	"github.com/jmeekerdev/calypso/internal/policy"
	"github.com/jmeekerdev/calypso/internal/process"
)

// helperProgram accepts one connection, and ends when it is killed.
type helperProgram struct {
	killed chan struct{}
	once   *sync.Once
}

func (p helperProgram) End() (syscall.WaitStatus, error) {
	<-p.killed
	return 0, nil
}
func (p helperProgram) Signal(syscall.Signal)             {}
func (p helperProgram) Opened() confine.Opened            { return confine.Opened{} }
func (p helperProgram) Stopped() bool                     { return false }
func (p helperProgram) Show(map[string]mounts.Lent) error { return nil }
func (p helperProgram) Kill()                             { p.once.Do(func() { close(p.killed) }) }

func helperSocket(t *testing.T) (path string, socket *os.File) {
	t.Helper()
	path = filepath.Join(t.TempDir(), soundName)
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	listener.SetUnlinkOnClose(false)
	if socket, err = listener.File(); err != nil {
		t.Fatal(err)
	}
	_ = listener.Close()
	return path, socket
}

func TestHelperStartsWithTheFirstConnection(t *testing.T) {
	path, socket := helperSocket(t)
	started := make(chan helperProgram, mostStarts)
	s := Server{Log: t.Logf, Launch: func(a process.Application) (Program, error) {
		listener, err := net.FileListener(a.Socket)
		if err != nil {
			return nil, err
		}
		connection, err := listener.Accept()
		if err != nil {
			return nil, err
		}
		p := helperProgram{make(chan struct{}), &sync.Once{}}
		started <- p
		return p, errors.Join(connection.Close(), listener.Close())
	}}
	stop := s.serveHelper(process.Application{}, socket)
	select {
	case <-started:
		t.Fatal("started without need")
	case <-time.After(20 * time.Millisecond):
	}
	connect := func() {
		if _, err := net.Dial("unix", path); err != nil {
			t.Fatal(err)
		}
	}
	connect()
	(<-started).Kill() // It starts again after a crash.
	connect()
	last := <-started
	stop()
	<-last.killed
	if _, err := net.Dial("unix", path); err == nil {
		t.Error("somebody still listens")
	}
}

func TestHelperStopsWithoutAnyConnection(t *testing.T) {
	_, socket := helperSocket(t)
	(&Server{Log: t.Logf}).serveHelper(process.Application{}, socket)()
}

func TestSoundServerHasOnlySound(t *testing.T) {
	at := places{id: 1048600, data: "/data", runtime: "/runtime", sockets: &sockets{dir: "/run/x"}, accepted: []string{application.Sound}, sound: "/run/x/native", soundServer: policy.Program{Path: "/store/pipewire-pulse"}}
	own := sampleSpec(at)
	if !slices.Contains(own.Environment, "PULSE_SERVER=unix:/run/x/native") {
		t.Errorf("the application does not know where to connect: %q", own.Environment)
	}
	s := soundSpec(own, at)
	if !slices.Equal(s.Command, []string{"/store/pipewire-pulse"}) {
		t.Errorf("starts %q", s.Command)
	}
	if len(s.Shown) != 2 || s.Shown[0].Source != "/run/x/sound" || s.UID != 1048600 || s.Client || s.Graphics || !s.Listens {
		t.Errorf("rights %+v", s)
	}
	if strings.Contains(strings.Join(s.Environment, " "), "LANG") {
		t.Errorf("environment %q", s.Environment)
	}
}

func TestWithoutASoundServerThereIsOnlyPipeWire(t *testing.T) {
	at := places{sockets: &sockets{dir: "/run/x"}, accepted: []string{application.Sound}, sound: "/run/x/native"}
	s := sampleSpec(at)
	if list := helpers(policy.Application{}, s, at); len(list) != 0 || slices.Contains(s.Environment, "PULSE_SERVER=unix:/run/x/native") {
		t.Errorf("offers what nobody serves: %+v", list)
	}
	if !slices.Contains(s.Environment, "PIPEWIRE_REMOTE=/run/pipewire.sock") {
		t.Errorf("environment %q", s.Environment)
	}
}

func TestNobodyWaitsForAHelperThatKeepsCrashing(t *testing.T) {
	path, socket := helperSocket(t)
	var problems []string
	starts := 0
	s := Server{Log: func(format string, args ...any) { problems = append(problems, fmt.Sprintf(format, args...)) }}
	s.Launch = func(process.Application) (Program, error) {
		starts++
		p := helperProgram{make(chan struct{}), &sync.Once{}}
		p.Kill()
		return p, nil
	}
	connection, err := net.Dial("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	stop := s.serveHelper(process.Application{Name: "app-old-1-x11"}, socket)
	if err := connection.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Read(make([]byte, 1)); err == nil || errors.Is(err, os.ErrDeadlineExceeded) {
		t.Errorf("the application still waits: %v", err)
	}
	stop()
	if starts != mostStarts || len(problems) != 1 || !strings.Contains(problems[0], "app-old-1-x11") {
		t.Errorf("%d starts, problems %q", starts, problems)
	}
}
