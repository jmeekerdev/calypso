// Package portal lets applications ask for something outside of their isolation. People decide about it in dialogs.
//
// It implements the interfaces of the XDG desktop portal, which most toolkits know. The filter for the message bus leads isolated applications to it.
package portal

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync"

	"github.com/jmeekerdev/calypso/internal/application"
	"github.com/jmeekerdev/calypso/internal/crash"
	"github.com/jmeekerdev/calypso/internal/dbus"
	"github.com/jmeekerdev/calypso/internal/dialog"
	"github.com/jmeekerdev/calypso/internal/layout"
	"github.com/jmeekerdev/calypso/internal/menu"
	"github.com/jmeekerdev/calypso/internal/pipewire"
	"github.com/jmeekerdev/calypso/internal/policy"
)

const (
	desktopPath = dbus.ObjectPath("/org/freedesktop/portal/desktop")
	prefix      = "org.freedesktop.portal."
	busName     = "org.freedesktop.DBus"
)

// Bus is what the service needs of the message bus.
type Bus interface {
	Identify(ctx context.Context, sender string) (dbus.Caller, error)
	Call(ctx context.Context, m dbus.Message) ([]any, error)
	// Await is like Call, but a person may take their time.
	Await(ctx context.Context, m dbus.Message) ([]any, error)
	Tell(destination string, path dbus.ObjectPath, name, member string, signature dbus.Signature, values ...any) error
}

// Dialog is a window that is open.
type Dialog interface {
	dialog.Conversation
	Close()
}

// Portal answers calls. All its functions must be set.
type Portal struct {
	Bus Bus
	Desktop
	// Share asks the daemon which application a process stands for, and gives files to it.
	Share func(pid int, paths []string) (application.Shared, error)
	// Unknown tells whether a process stands for an application that the daemon does not know, because it is about to start or has ended.
	Unknown func(pid int) bool
	Open    func(ctx context.Context) (Dialog, error)
	// Running describes an application by the name of its instance, and Manage changes what the user allows.
	Running func(instance string) (application.Shared, error)
	Manage  func(change *application.Change) ([]application.Permissions, error)
	// Connect opens a restricted connection to PipeWire, which the returned function cuts off.
	Connect func(a pipewire.Application) (file *os.File, end func(), err error)
	// Cameras is a pattern for their files.
	Cameras string
	// Start runs a program that goes on without the service.
	Start func(command, variables []string) error
	// Entries are the applications in the menu, and Choices the files that say which of them opens what.
	Entries func() []menu.Entry
	Choices []string
	// Home is where people have their files, and Copies a directory for those that applications show to others.
	Home, Copies string
	Log          func(format string, args ...any)

	mutex         sync.Mutex // Protects the fields below.
	requests      map[dbus.ObjectPath]*request
	folders       map[string]string // Where each application was last.
	appearance    Appearance
	notifications notifications
	sessions      map[dbus.ObjectPath]*session
	microphones   microphones
	hosts         hostQuestions
	cameras       []cameraConnection
}

// caller is who has made a call.
type caller struct {
	sender string
	pid    int
	// shared is empty for programs without isolation, which can do everything themselves.
	shared application.Shared
}

func (c caller) isolated() bool { return c.shared.Application != "" }

// key is the same for all connections of an application.
func (c caller) key() string {
	if c.isolated() {
		return c.shared.Application
	}
	return c.sender
}

// uses tells whether the caller has a permission. Without isolation, it has all.
func (c caller) uses(p policy.Permission) bool {
	for _, granted := range c.shared.Granted {
		if granted == p {
			return true
		}
	}
	return !c.isolated()
}

func (p *Portal) identify(ctx context.Context, sender string) (caller, error) {
	who, err := p.Bus.Identify(ctx, sender)
	if err != nil {
		return caller{}, err
	}
	if int(who.UID) != os.Getuid() {
		return caller{}, refused("this is somebody else's session")
	}
	c := caller{sender: sender, pid: int(who.PID)}
	if c.shared, err = p.Share(c.pid, nil); err != nil {
		return caller{}, err
	}
	// Taking an application for a program without isolation would be the only dangerous mistake here.
	if !c.isolated() && p.Unknown(c.pid) {
		return caller{}, refused("the application is not known")
	}
	return c, nil
}

func refused(text string) error { return dbus.Error{Name: prefix + "Error.NotAllowed", Text: text} }

func invalid(text string) error {
	return dbus.Error{Name: prefix + "Error.InvalidArgument", Text: text}
}

// call is what a method gets.
type call struct {
	dbus.Message
	caller caller
}

func (c call) text(index int) string { return c.Body[index].(string) }

func (c call) options(index int) map[string]any { return dbus.Options(c.Body[index]) }

// method is one that applications can call. The signature is checked before.
type method struct {
	arguments dbus.Signature
	run       func(p *Portal, c call) (dbus.Answer, error)
}

type service struct {
	version uint32
	methods map[string]method
	// numbers are its other properties.
	numbers map[string]uint32
	// states are properties that can change.
	states map[string]func(*Portal) dbus.Variant
}

func (s service) properties(p *Portal) map[string]dbus.Variant {
	values := map[string]dbus.Variant{"version": dbus.Uint32Variant(s.version)}
	for name, number := range s.numbers {
		values[name] = dbus.Uint32Variant(number)
	}
	for name, state := range s.states {
		values[name] = state(p)
	}
	return values
}

var services = map[string]service{
	"FileChooser":   {4, fileChooser, nil, nil},
	"OpenURI":       {5, openURI, nil, nil},
	"Notification":  {1, notification, nil, nil},
	"Settings":      {2, settings, nil, nil},
	"ProxyResolver": {1, proxies, nil, nil},
	// Version 4 would let applications share the same thing again without a question.
	"ScreenCast": {3, screenCast, map[string]uint32{"AvailableSourceTypes": wholeScreen | oneWindow, "AvailableCursorModes": hiddenPointer | drawnPointer | separatePointer}, nil},
	"Camera":     {1, camera, nil, map[string]func(*Portal) dbus.Variant{"IsCameraPresent": (*Portal).cameraIsPresent}},
	"Screenshot": {2, screenshot, nil, nil},
	// Toolkits rely on these two when they use portals.
	"NetworkMonitor": {3, network, nil, nil},
}

// Handle answers one call. A crash is logged and must not end the service, which all applications share.
func (p *Portal) Handle(m dbus.Message) (answer dbus.Answer, err error) {
	if problem := crash.Contain(func() error {
		answer, err = p.handle(m)
		return nil
	}); problem != nil {
		p.Log("%s of %s: %v", m.Member, m.Sender, problem)
		return dbus.Answer{}, errors.New("this has failed")
	}
	if after := answer.After; after != nil {
		answer.After = func() {
			if problem := crash.Contain(func() error { after(); return nil }); problem != nil {
				p.Log("%s of %s: %v", m.Member, m.Sender, problem)
			}
		}
	}
	return answer, err
}

func (p *Portal) handle(m dbus.Message) (dbus.Answer, error) {
	c, err := p.identify(context.Background(), m.Sender)
	if err != nil {
		return dbus.Answer{}, err
	}
	switch m.Interface {
	case busName + ".Peer":
		if m.Member == "Ping" {
			return dbus.Answer{}, nil
		}
	case busName + ".Properties":
		return p.readProperties(m)
	case introspectable:
		return describe(m)
	case requestInterface:
		return p.closeRequest(m)
	case sessionInterface:
		return p.closeSession(m)
	case layout.Microphone:
		return p.answerMicrophone(m, c)
	case layout.Hosts:
		return p.answerHost(m, c)
	}
	return p.runMethod(call{m, c})
}

func (p *Portal) runMethod(c call) (dbus.Answer, error) {
	name, _ := strings.CutPrefix(c.Interface, prefix)
	found, exists := services[name].methods[c.Member]
	switch {
	case c.Path != desktopPath || c.Interface != prefix+name || !exists:
		return dbus.Answer{}, dbus.Error{Name: busName + ".Error.UnknownMethod", Text: "there is no method " + c.Interface + "." + c.Member}
	case c.Signature != found.arguments:
		return dbus.Answer{}, invalid(c.Member + " has the arguments " + string(found.arguments))
	default:
		return found.run(p, c)
	}
}

func (p *Portal) readProperties(m dbus.Message) (dbus.Answer, error) {
	name := ""
	if len(m.Body) > 0 {
		name, _ = m.Body[0].(string)
	}
	for short, s := range services {
		if name != prefix+short {
			continue
		}
		values := s.properties(p)
		if m.Member == "GetAll" && m.Signature == "s" {
			return one("a{sv}", dbus.Properties(values))
		}
		if m.Member == "Get" && m.Signature == "ss" {
			if value, found := values[m.Body[1].(string)]; found {
				return one("v", value)
			}
		}
	}
	return dbus.Answer{}, dbus.Error{Name: busName + ".Error.InvalidArgs", Text: "there is no such property"}
}

func one(signature dbus.Signature, value any) (dbus.Answer, error) {
	return dbus.Answer{Signature: signature, Values: []any{value}}, nil
}

// Rules are the signals that Notice needs.
func Rules() []string {
	return []string{
		"type='signal',sender='" + busName + "',member='NameOwnerChanged',arg2=''",
		"type='signal',sender='" + notifier + "',interface='" + notifier + "'",
		"type='signal',sender='" + recorder + "'",
		"type='signal',interface='" + backendSession + "'",
	}
}

// Notice takes a signal. It does not wait for anything.
func (p *Portal) Notice(m dbus.Message) {
	switch {
	case m.Interface == busName && m.Member == "NameOwnerChanged" && m.Signature == "sss":
		p.forget(m.Body[0].(string))
	case m.Interface == notifier:
		p.noticeNotification(m)
	case strings.HasPrefix(m.Interface, recorder), m.Interface == backendSession:
		p.noticeRecording(m)
	}
}
