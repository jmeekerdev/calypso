package applications

import (
	"errors"
	"os"
	"slices"
	"sync"
	"syscall"
	"unsafe"

	"github.com/jmeekerdev/calypso/internal/application"
	"github.com/jmeekerdev/calypso/internal/confine"
	"github.com/jmeekerdev/calypso/internal/policy"
	"github.com/jmeekerdev/calypso/internal/process"
)

// mostStarts keeps an application that makes a helper crash from doing so forever.
const mostStarts = 5

// helper is a server that works for one running application, with no more rights than that.
type helper struct {
	name, socket string
	spec         confine.Spec
}

// helpers returns those that the application may need.
func helpers(p policy.Application, s confine.Spec, at places) (list []helper) {
	if usesX11(p, at) {
		list = append(list, helper{"x11", x11Name, x11Spec(s, at)})
	}
	if slices.Contains(at.accepted, application.Sound) {
		list = append(list, helper{"sound", soundName, soundSpec(s, at)})
	}
	return list
}

// serveHelpers creates the sockets of all helpers. The returned function stops them.
func (s *Server) serveHelpers(a start, list []helper, at places) (stop func(), err error) {
	var stops []func()
	stop = func() {
		for _, f := range stops {
			f()
		}
	}
	for _, h := range list {
		socket, err := at.sockets.listenForOthers(h.socket)
		if err != nil {
			stop()
			return nil, err
		}
		stops = append(stops, s.serveHelper(process.Application{Name: a.name + "-" + h.name, User: a.user.Name, Spec: h.spec}, socket))
	}
	return stop, nil
}

// serveHelper starts a helper once the application connects to its socket, which few do.
func (s *Server) serveHelper(a process.Application, socket *os.File) (stop func()) {
	stopping := make(chan struct{})
	var finished sync.WaitGroup
	finished.Go(func() {
		// Without a helper, connections must fail instead of waiting forever.
		defer func() { _ = socket.Close() }()
		for range mostStarts {
			if awaitClient(socket) != nil {
				return // The application has ended.
			}
			if err := contained(func() error { return s.runHelper(a, socket, stopping) }); err != nil {
				s.Log("%s: %v", a.Name, err)
				return
			}
		}
		s.Log("%s: it has ended too often", a.Name)
	})
	return func() {
		close(stopping)
		_ = socket.Close()
		finished.Wait()
	}
}

// runHelper returns when the helper has ended, by itself or because it has to stop.
func (s *Server) runHelper(a process.Application, socket *os.File, stopping <-chan struct{}) error {
	null, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	a.Output, a.Errors, a.Socket = null, null, socket
	program, err := s.Launch(a)
	if err := errors.Join(err, null.Close()); err != nil {
		return err
	}
	ended := make(chan struct{})
	go func() {
		select {
		case <-stopping:
			program.Kill()
		case <-ended:
		}
	}()
	_, _ = program.End()
	close(ended)
	return nil
}

// awaitClient returns when somebody wants to connect, and leaves it to others to accept that.
func awaitClient(socket *os.File) error {
	raw, err := socket.SyscallConn()
	if err != nil {
		return err
	}
	return raw.Read(func(descriptor uintptr) bool {
		poll := struct {
			descriptor     int32
			events, result int16
		}{descriptor: int32(descriptor), events: pollIn}
		count, _, _ := syscall.Syscall(syscall.SYS_POLL, uintptr(unsafe.Pointer(&poll)), 1, 0)
		return count == 1
	})
}

const pollIn = 1
