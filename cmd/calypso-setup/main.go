// Command calypso-setup isolates the applications in /etc/calypso/applications. It runs after each change of them, and pacman runs it after updates.
package main

import (
	"fmt"
	"os"
	"syscall"

	"github.com/jmeekerdev/calypso/internal/setup"
)

func main() {
	if len(os.Args) != 1 {
		log("usage: calypso-setup")
		os.Exit(2)
	}
	// Everyone has to be able to read what it creates in /usr/local.
	syscall.Umask(0o022)
	if err := setup.Run("/", log); err != nil {
		log("%v", err)
		os.Exit(1)
	}
}

func log(format string, args ...any) { fmt.Fprintf(os.Stderr, "calypso-setup: "+format+"\n", args...) }
