// Command calypsod starts isolated applications for the people who use the machine.
package main

import (
	"errors"
	"fmt"
	"net"
	"os"
	"runtime"

	"github.com/jmeekerdev/calypso/internal/accounts"
	"github.com/jmeekerdev/calypso/internal/applications"
	"github.com/jmeekerdev/calypso/internal/confine"
	"github.com/jmeekerdev/calypso/internal/firewall"
	"github.com/jmeekerdev/calypso/internal/layout"
	"github.com/jmeekerdev/calypso/internal/network"
	"github.com/jmeekerdev/calypso/internal/policy"
	"github.com/jmeekerdev/calypso/internal/process"
)

// Some goroutines give up their thread, which must never be the first one, because it represents the daemon in /proc.
func init() { runtime.LockOSThread() }

func main() {
	if len(os.Args) == 2 && os.Args[1] == layout.Confine {
		confine.Main()
	}
	if err := run(); err != nil {
		log("%v", err)
		os.Exit(1)
	}
}

func run() error {
	groups, err := process.OwnGroups()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(layout.NextRoot, 0o700); err != nil {
		return err
	}
	// Before the first application starts.
	wall, err := firewall.Protect(policy.FirstApplicationID, policy.LastApplicationID)
	if err != nil {
		return err
	}
	launcher := process.Launcher{Groups: groups, Log: log}
	server := &applications.Server{
		Policy: func() (policy.Policy, error) { return policy.Load(layout.PolicyFile) },
		UserOf: accounts.SessionUser,
		Account: func(uid uint32) (accounts.User, error) {
			return accounts.Find(layout.AccountsFile, uid)
		},
		Launch: func(a process.Application) (applications.Program, error) {
			running, err := launcher.Launch(a)
			if err != nil {
				return nil, err
			}
			return running, nil
		},
		Owners: process.Owners, OpenPorts: wall.Allow, Log: log,
		HideNetwork: func() error { return network.HideFrom(policy.ApplicationGroup, network.Facts) },
	}
	listener, err := server.Listen()
	if err != nil {
		return err
	}
	if err := ready(); err != nil {
		return errors.Join(err, listener.Close())
	}
	return server.Serve(listener)
}

// ready tells systemd that applications can be started from now on.
func ready() error {
	address := os.Getenv("NOTIFY_SOCKET")
	if address == "" {
		return nil
	}
	socket, err := net.DialUnix("unixgram", nil, &net.UnixAddr{Name: address, Net: "unixgram"})
	if err != nil {
		return err
	}
	_, err = socket.Write([]byte("READY=1"))
	return errors.Join(err, socket.Close())
}

func log(format string, args ...any) { fmt.Printf(format+"\n", args...) }
