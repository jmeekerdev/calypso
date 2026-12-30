package portal

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"syscall"

	"github.com/jmeekerdev/calypso/internal/application"
	"github.com/jmeekerdev/calypso/internal/dbus"
	"github.com/jmeekerdev/calypso/internal/dialog"
	"github.com/jmeekerdev/calypso/internal/pipewire"
	"github.com/jmeekerdev/calypso/internal/policy"
)

// mostCameras is how many connections an application can have. Browsers open one for each of their parts.
const mostCameras = 16

var camera = map[string]method{
	"AccessCamera":       {"a{sv}", (*Portal).accessCamera},
	"OpenPipeWireRemote": {"a{sv}", (*Portal).openCameras},
}

// cameraConnection is one that an application has. PipeWire keeps it until end is called.
type cameraConnection struct {
	caller caller
	end    func()
}

// cameraIsPresent is what applications may know without asking.
func (p *Portal) cameraIsPresent() dbus.Variant {
	found, _ := filepath.Glob(p.Cameras)
	return dbus.BoolVariant(len(found) > 0)
}

// accessCamera asks the user, unless they have decided already.
func (p *Portal) accessCamera(c call) (dbus.Answer, error) {
	return p.ask(c, c.options(0), func(ctx context.Context) (results, error) {
		answer, err := p.cameraAnswer(c.caller)
		allowed := answer == application.Allowed
		if err == nil && answer == application.Unanswered {
			allowed, err = p.askFor(ctx, c.caller, policy.Camera)
		}
		if err == nil && !allowed {
			err = dialog.ErrClosed
		}
		return nil, err
	})
}

// cameraAnswer is always the same for programs without isolation, which can open cameras themselves.
func (p *Portal) cameraAnswer(c caller) (application.Answer, error) {
	if !c.isolated() {
		return application.Allowed, nil
	}
	return p.answerFor(c.shared.Application, policy.Camera)
}

// openCameras gives a connection to PipeWire that shows nothing but cameras.
func (p *Portal) openCameras(c call) (dbus.Answer, error) {
	answer, err := p.cameraAnswer(c.caller)
	if err != nil {
		return dbus.Answer{}, err
	}
	if answer != application.Allowed {
		return dbus.Answer{}, refused("the application may not use the camera")
	}
	p.endUnusedCameras()
	if p.camerasOf(c.caller) >= mostCameras {
		return dbus.Answer{}, refused("the application has too many connections to cameras")
	}
	file, end, err := p.Connect(pipewire.Application{Name: c.caller.shared.Application, Instance: c.caller.shared.Instance, Cameras: true})
	if err != nil {
		return dbus.Answer{}, err
	}
	p.mutex.Lock()
	p.cameras = append(p.cameras, cameraConnection{c.caller, end})
	p.mutex.Unlock()
	return dbus.Answer{Signature: "h", Values: []any{dbus.File(0)}, Files: []*os.File{file}}, nil
}

func (p *Portal) camerasOf(c caller) (count int) {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	for _, connection := range p.cameras {
		if connection.caller.key() == c.key() {
			count++
		}
	}
	return count
}

// endUnusedCameras forgets programs that have ended. Leaving the message bus is no sign of it, because browsers do that at once.
func (p *Portal) endUnusedCameras() {
	p.mutex.Lock()
	connections := p.cameras
	p.cameras = nil
	p.mutex.Unlock()
	var used []cameraConnection
	for _, connection := range connections {
		if p.goesOn(connection.caller) {
			used = append(used, connection)
		} else {
			connection.end()
		}
	}
	p.mutex.Lock()
	defer p.mutex.Unlock()
	p.cameras = append(used, p.cameras...)
}

func (p *Portal) goesOn(c caller) bool {
	if c.isolated() {
		return p.runs(c.shared.Instance)
	}
	return !errors.Is(syscall.Kill(c.pid, 0), syscall.ESRCH)
}
