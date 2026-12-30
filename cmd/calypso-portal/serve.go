package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/jmeekerdev/calypso/internal/application"
	"github.com/jmeekerdev/calypso/internal/busfilter"
	"github.com/jmeekerdev/calypso/internal/dbus"
	"github.com/jmeekerdev/calypso/internal/dialog"
	"github.com/jmeekerdev/calypso/internal/layout"
	"github.com/jmeekerdev/calypso/internal/menu"
	"github.com/jmeekerdev/calypso/internal/pipewire"
	"github.com/jmeekerdev/calypso/internal/portal"
	"github.com/jmeekerdev/calypso/internal/watch"
)

// serve shows questions with a program for dialogs.
func serve(dialogProgram string) error {
	home, runtimeDir := os.Getenv("HOME"), os.Getenv("XDG_RUNTIME_DIR")
	if home == "" || runtimeDir == "" {
		return errors.New("this runs only in the session of a user")
	}
	config, cache := directory("XDG_CONFIG_HOME", home, ".config"), directory("XDG_CACHE_HOME", home, ".cache")
	directories := menu.Directories(os.Getenv)
	dialogs := &dialog.Opener{Program: dialogProgram, Directory: runtimeDir}
	desktop := portal.Known(os.Getenv("XDG_CURRENT_DESKTOP"))
	p := &portal.Portal{
		Desktop: desktop,
		Share:   application.Client{Path: layout.Socket}.Share, Unknown: isStarter,
		Running: application.Client{Path: layout.Socket}.Running, Manage: application.Client{Path: layout.Socket}.Manage,
		Open: func(ctx context.Context) (portal.Dialog, error) { return dialogs.Open(ctx) },
		Connect: func(a pipewire.Application) (*os.File, func(), error) {
			return pipewire.Open(pipewire.Address(runtimeDir), runtimeDir, a)
		},
		Cameras: "/dev/video[0-9]*",
		Start:   func(command, variables []string) error { return start(home, command, variables) },
		Entries: func() []menu.Entry { return menu.Read(directories) }, Choices: menu.Choices(config, directories),
		Home: home, Copies: filepath.Join(cache, "opened"), Log: log,
	}
	bus, err := dbus.Connect(address(runtimeDir), p.Handle)
	if err != nil {
		return err
	}
	p.Bus, bus.Signals = bus, p.Notice
	if err := errors.Join(p.Clean(), follow(p, filepath.Join(config, desktop.Appearance))); err != nil {
		log("%v", err)
	}
	ended := make(chan error, 1)
	go func() { ended <- bus.Serve() }()
	if err := join(bus); err != nil {
		return errors.Join(err, bus.Close())
	}
	return fmt.Errorf("the message bus is gone: %w", <-ended)
}

// join follows the signals before anybody can call, so that none is missed.
func join(bus *dbus.Connection) error {
	ctx := context.Background()
	if _, err := bus.Greet(ctx); err != nil {
		return err
	}
	for _, rule := range portal.Rules() {
		if err := bus.Follow(ctx, rule); err != nil {
			return err
		}
	}
	return bus.Own(ctx, layout.Portal)
}

func address(runtimeDir string) string {
	return busfilter.Address(os.Getenv("DBUS_SESSION_BUS_ADDRESS"), runtimeDir)
}

func directory(variable, home, usual string) string {
	if path := os.Getenv(variable); filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(home, usual)
}

// isStarter recognizes the program that stands in place of isolated ones, also one from before an update.
func isStarter(pid int) bool {
	path, err := os.Readlink(fmt.Sprintf("/proc/%d/exe", pid))
	return err != nil || strings.TrimSuffix(filepath.Base(path), " (deleted)") == layout.Starter
}

// start gives the program a session of its own, so that it stays when this one ends.
func start(home string, words, variables []string) error {
	command := exec.Command(words[0], words[1:]...)
	command.Dir, command.Env = home, append(os.Environ(), variables...)
	command.Stdout, command.Stderr = os.Stdout, os.Stderr
	command.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := command.Start(); err != nil {
		return err
	}
	go func() { _ = command.Wait() }()
	return nil
}

// follow keeps to what the desktop writes into a file.
func follow(p *portal.Portal, path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	changes, err := watch.Files(path)
	if err != nil {
		return err
	}
	read := func() {
		data, _ := os.ReadFile(path) // Without it, the desktop is dark.
		p.SetAppearance(portal.Appearance{Light: p.IsLight(string(data))})
	}
	read()
	go func() {
		for range changes {
			read()
		}
	}()
	return nil
}

func log(format string, args ...any) { fmt.Printf("portal: "+format+"\n", args...) }
