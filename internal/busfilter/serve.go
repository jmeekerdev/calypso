package busfilter

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/jmeekerdev/calypso/internal/dbus"
)

const (
	busPath = dbus.ObjectPath("/org/freedesktop/DBus")
	// mostConnections is far above what programs need.
	mostConnections = 64
	changes         = "type='signal',sender='org.freedesktop.DBus',member='NameOwnerChanged'"
)

// Address returns the path of the user's bus, or nothing if there is none.
func Address(address, runtimeDir string) string {
	for entry := range strings.SplitSeq(address, ";") {
		options, ok := strings.CutPrefix(entry, "unix:")
		if !ok {
			continue
		}
		for option := range strings.SplitSeq(options, ",") {
			if path, ok := strings.CutPrefix(option, "path="); ok {
				if path, err := url.PathUnescape(path); err == nil {
					return path
				}
			}
		}
	}
	usual := filepath.Join(runtimeDir, "bus")
	if _, err := os.Stat(usual); address != "" || runtimeDir == "" || err != nil {
		return ""
	}
	return usual
}

// Serve connects the application behind a listening socket with the bus, until the returned function is called.
func Serve(bus string, own []string, listening *os.File) (end func(), err error) {
	listener, err := net.FileListener(listening)
	if err != nil {
		return nil, err
	}
	unix, ok := listener.(*net.UnixListener)
	if !ok {
		return nil, errors.Join(errors.New("the socket for the message bus is of another kind"), listener.Close())
	}
	go func() {
		places := make(chan struct{}, mostConnections)
		for {
			places <- struct{}{}
			socket, err := unix.AcceptUnix()
			if err != nil {
				return
			}
			go func() {
				defer func() { <-places }()
				// The application notices the end of the connection, and there is nobody else to tell.
				_ = connect(bus, own, socket)
			}()
		}
	}()
	return func() { _ = unix.Close() }, nil
}

// link is one connection of the application, and the one to the bus that belongs to it.
type link struct {
	*filter
	application, bus *dbus.Stream
	held             []dbus.Packet // They have arrived before the application was ready for them.
}

func connect(path string, own []string, socket *net.UnixConn) error {
	application := dbus.NewStream(socket)
	defer func() { _ = application.Close() }()
	busSocket, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return err
	}
	l := &link{filter: newFilter(own), application: application, bus: dbus.NewStream(busSocket)}
	defer func() { _ = l.bus.Close() }()
	if err := l.begin(); err != nil {
		return err
	}
	var directions sync.WaitGroup
	directions.Go(func() {
		defer func() { _ = l.bus.Close() }()
		defer application.Release()
		_ = repeat(l.passOutgoing)
	})
	if err = l.releaseHeld(); err == nil {
		err = repeat(l.passIncoming)
	}
	_ = application.Close()
	directions.Wait()
	l.bus.Release()
	return err
}

// repeat returns the first problem, which is usually that one side is gone.
func repeat(step func() error) error {
	for {
		if err := step(); err != nil {
			return err
		}
	}
}

// begin finds out who has the visible names before the application can miss anything from them.
func (l *link) begin() error {
	identity, err := l.bus.Join()
	if err != nil {
		return err
	}
	if err := l.application.Admit(identity); err != nil {
		return err
	}
	hello, err := l.application.Receive()
	if err != nil {
		return err
	}
	hello.Close()
	if hello.Kind != dbus.Call || hello.Member != "Hello" || hello.Destination != driver {
		return errors.New("the application did not introduce itself")
	}
	if l.self, err = l.ask("Hello"); err != nil {
		return err
	}
	if err := l.learnOwners(); err != nil {
		return err
	}
	return l.answer(dbus.Message{
		Kind: dbus.Reply, ReplyTo: hello.Serial, Sender: driver, Destination: l.self, Signature: "s", Body: []any{l.self},
	})
}

func (l *link) learnOwners() error {
	if _, err := l.ask("AddMatch", changes); err != nil {
		return err
	}
	list, err := l.request("ListNames")
	if err != nil {
		return err
	}
	if len(list) != 1 {
		return errors.New("the bus does not tell its names")
	}
	all, _ := list[0].([]any)
	for _, item := range all {
		name, _ := item.(string)
		if name = inside(name); !l.names.visible(name) {
			continue
		}
		owner, err := l.ask("GetNameOwner", outside(name))
		var gone dbus.Error
		if err != nil && !errors.As(err, &gone) {
			return err
		}
		l.setOwner(name, owner)
	}
	return nil
}

// ask returns the text that the bus answers, if it does so with one.
func (l *link) ask(member string, values ...any) (string, error) {
	result, err := l.request(member, values...)
	if err != nil || len(result) == 0 {
		return "", err
	}
	text, _ := result[0].(string)
	return text, nil
}

// request calls a method of the bus before the application does anything.
func (l *link) request(member string, values ...any) ([]any, error) {
	p, err := dbus.Pack(dbus.Message{
		Kind: dbus.Call, Destination: driver, Path: busPath, Interface: driver, Member: member,
		Signature: dbus.Signature(strings.Repeat("s", len(values))), Body: values,
	})
	if err != nil {
		return nil, err
	}
	l.number(&p, false)
	if err := l.bus.Send(p); err != nil {
		return nil, err
	}
	number := p.Serial
	for {
		if p, err = l.bus.Receive(); err != nil {
			return nil, err
		}
		if p.Kind != dbus.Reply && p.Kind != dbus.Failure || p.ReplyTo != number {
			l.held = append(l.held, p)
			continue
		}
		l.takeAnswer(&p)
		result, err := p.Values()
		if err == nil && p.Kind == dbus.Failure {
			err = dbus.Error{Name: p.ErrorName, Text: fmt.Sprint(result...)}
		}
		return result, err
	}
}

func (l *link) answer(m dbus.Message) error {
	m.Quiet, m.Serial = true, 1
	p, err := dbus.Pack(m)
	if err != nil {
		return err
	}
	return l.application.Send(p)
}

func (l *link) passOutgoing() error {
	p, err := l.application.Receive()
	if err != nil {
		return err
	}
	defer p.Close()
	pass, answer := l.outgoing(&p)
	switch {
	case pass:
		return l.bus.Send(p)
	case answer != nil:
		return l.answer(*answer)
	default:
		return nil
	}
}

func (l *link) passIncoming() error {
	p, err := l.bus.Receive()
	if err != nil {
		return err
	}
	return l.deliver(p)
}

func (l *link) releaseHeld() error {
	for _, p := range l.held {
		if err := l.deliver(p); err != nil {
			return err
		}
	}
	l.held = nil
	return nil
}

func (l *link) deliver(p dbus.Packet) error {
	defer p.Close()
	if !l.incoming(&p) {
		return nil
	}
	return l.application.Send(p)
}
