// Command application stands in place of an isolated program. It asks the daemon to start the real one, and behaves as if it was that.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"sync"

	"github.com/jmeekerdev/calypso/internal/application"
	"github.com/jmeekerdev/calypso/internal/busfilter"
	"github.com/jmeekerdev/calypso/internal/devshell"
	"github.com/jmeekerdev/calypso/internal/layout"
	"github.com/jmeekerdev/calypso/internal/pipewire"
	"github.com/jmeekerdev/calypso/internal/sockets"
	"github.com/jmeekerdev/calypso/internal/terminal"
	"github.com/jmeekerdev/calypso/internal/wayland"
)

// notStarted is what shells return for programs that they cannot start.
const notStarted = 126

func main() {
	program := filepath.Base(os.Args[0])
	status, err := run(program, os.Args[1:])
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", program, err)
		if status == 0 {
			status = notStarted
		}
	}
	os.Exit(status)
}

func run(program string, arguments []string) (int, error) {
	signals := make(chan os.Signal, 1)
	for _, number := range application.Signals {
		signal.Notify(signals, number)
	}
	output, finish, err := relay(os.Stdout, os.Stderr)
	if err != nil {
		return 0, err
	}
	defer finish()
	source, err := openInput(os.Stdin)
	if err != nil {
		return 0, err
	}
	defer source.close()
	named, files, err := application.Named(arguments)
	if err != nil {
		return 0, err
	}
	defer application.CloseAll(files)
	folder, current := application.Current()
	defer application.CloseAll(current)
	client := application.Client{Path: layout.Socket, Accept: accept, Attach: source.attach, Connect: connect}
	return client.Run(application.Request{
		Program: program, Arguments: arguments, Environment: application.Harmless(os.Environ()), Files: named, Folder: folder,
		Shell: os.Getenv(devshell.Variable), Terminal: terminal.Of(os.Stdin, os.Stdout, os.Stderr),
	}, [application.Streams]*os.File{source.reader, output[0], output[1]}, signals, append(files, current...)...)
}

// relay keeps our own output away from the application, because it may be a terminal, from which one could also read.
func relay(targets ...io.Writer) (writers []*os.File, finish func(), err error) {
	var copies sync.WaitGroup
	for _, target := range targets {
		reader, writer, problem := os.Pipe()
		if err = errors.Join(err, problem); problem != nil {
			continue
		}
		writers = append(writers, writer)
		copies.Go(func() {
			defer func() { _ = reader.Close() }()
			_, _ = io.Copy(target, reader)
		})
	}
	finish = func() {
		application.CloseAll(writers)
		copies.Wait()
	}
	if err != nil {
		finish()
	}
	return writers, finish, err
}

// accept lets the application connect to whatever the user has. Only the desktop must be able to isolate it.
func accept(o application.Offer, listeners map[string]*os.File) (accepted []string, end func(), err error) {
	var ends []func()
	end = func() {
		for _, f := range ends {
			f()
		}
	}
	runtimeDir := os.Getenv("XDG_RUNTIME_DIR")
	use := func(name, address string, accept func(*os.File) (func(), error)) error {
		if address == "" || listeners[name] == nil {
			return nil
		}
		f, err := accept(listeners[name])
		if err == nil {
			accepted, ends = append(accepted, name), append(ends, f)
		}
		return err
	}
	display := wayland.Address(os.Getenv("WAYLAND_DISPLAY"), runtimeDir)
	if err := use(application.Display, display, func(listener *os.File) (func(), error) {
		return wayland.Accept(display, o.Application, o.Instance, listener)
	}); err != nil {
		return nil, nil, err
	}
	bus := busfilter.Address(os.Getenv("DBUS_SESSION_BUS_ADDRESS"), runtimeDir)
	err = use(application.Bus, bus, func(listener *os.File) (func(), error) { return busfilter.Serve(bus, o.BusNames, listener) })
	sound := pipewire.Address(runtimeDir)
	err = errors.Join(err, use(application.Sound, sound, func(listener *os.File) (func(), error) {
		end, err := pipewire.Accept(sound, pipewire.Application{
			Name: o.Application, Instance: o.Instance, Plays: o.Plays, Records: o.Records, AsksToRecord: o.AsksToRecord,
		}, listener)
		if err != nil || !o.AsksToRecord {
			return end, err
		}
		stop, err := pipewire.Answer(sound, o.Instance, func() bool {
			allowed, err := mayRecord(bus)
			if err != nil {
				fmt.Fprintf(os.Stderr, "%s: ask about the microphone: %v\n", o.Application, err)
			}
			return allowed
		})
		if err != nil {
			end()
			return nil, err
		}
		return func() { stop(); end() }, nil
	}))
	for name, path := range o.UserSockets {
		err = errors.Join(err, use(name, filepath.Join(runtimeDir, path), func(listener *os.File) (func(), error) {
			return sockets.Serve(listener, sockets.To(filepath.Join(runtimeDir, path)))
		}))
	}
	if err != nil {
		// Most programs can do without these.
		fmt.Fprintf(os.Stderr, "%s: %v\n", o.Application, err)
	}
	return accepted, end, nil
}
