package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/jmeekerdev/calypso/internal/application"
	"github.com/jmeekerdev/calypso/internal/dbus"
	"github.com/jmeekerdev/calypso/internal/layout"
)

// opener is how programs call the command that opens files and links.
const opener = "xdg-open"

// open asks the service, also from inside of an isolated application, and waits for the decision.
func open(arguments []string) error {
	if len(arguments) != 1 || strings.HasPrefix(arguments[0], "-") {
		return errors.New("usage: " + opener + " FILE|LINK")
	}
	bus, err := dbus.Connect(address(os.Getenv("XDG_RUNTIME_DIR")), nil)
	if err != nil {
		return err
	}
	defer func() { _ = bus.Close() }()
	responses := make(chan uint32, 1)
	bus.Signals = func(m dbus.Message) {
		if m.Member == "Response" && len(m.Body) == 2 {
			code, _ := m.Body[0].(uint32)
			responses <- code
		}
	}
	ended := make(chan error, 1)
	go func() { ended <- bus.Serve() }()
	if err := ask(bus, arguments[0]); err != nil {
		return err
	}
	select {
	case code := <-responses:
		if code > 1 {
			return errors.New("it could not be opened")
		}
		return nil
	case err := <-ended:
		return err
	}
}

// ask listens for the decision before it can come.
func ask(bus *dbus.Connection, target string) error {
	ctx := context.Background()
	if _, err := bus.Greet(ctx); err != nil {
		return err
	}
	if err := bus.Follow(ctx, "type='signal',sender='"+layout.PublicPortal+"',interface='org.freedesktop.portal.Request'"); err != nil {
		return err
	}
	call, err := request(target)
	if err != nil {
		return err
	}
	_, err = bus.Call(ctx, call)
	return err
}

func request(target string) (dbus.Message, error) {
	call := dbus.Message{
		Destination: layout.PublicPortal, Path: "/org/freedesktop/portal/desktop", Interface: "org.freedesktop.portal.OpenURI",
		Member: "OpenURI", Signature: "ssa{sv}", Body: []any{"", target, []any{}},
	}
	path, isFile := application.FromLink(target)
	if !isFile {
		if strings.Contains(target, ":") {
			if _, err := os.Stat(target); err != nil {
				return call, nil
			}
		}
		path = target
	}
	path, err := filepath.EvalSymlinks(path)
	if err != nil {
		return call, err
	}
	file, err := os.Open(path)
	if err != nil {
		return call, err
	}
	call.Member, call.Signature, call.Body, call.Files = "OpenFile", "sha{sv}", []any{"", dbus.File(0), []any{}}, []*os.File{file}
	return call, nil
}
