// Command calypso-setup isolates the applications in /etc/calypso/applications. It runs after each change of them, and pacman runs it after updates.
// With the argument "remove", it takes everything back, which happens before Calypso itself is removed.
package main

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"syscall"

	"github.com/jmeekerdev/calypso/internal/firewall"
	"github.com/jmeekerdev/calypso/internal/setup"
)

func main() {
	// Everyone has to be able to read what it creates in /usr/local.
	syscall.Umask(0o022)
	var err error
	switch arguments := os.Args[1:]; {
	case len(arguments) == 0:
		err = setup.Run("/", log)
	case slices.Equal(arguments, []string{"remove"}):
		err = errors.Join(setup.Remove("/"), firewall.RemoveUnused())
	default:
		log("usage: calypso-setup [remove]")
		os.Exit(2)
	}
	if err != nil {
		log("%v", err)
		os.Exit(1)
	}
}

func log(format string, args ...any) { fmt.Fprintf(os.Stderr, "calypso-setup: "+format+"\n", args...) }
