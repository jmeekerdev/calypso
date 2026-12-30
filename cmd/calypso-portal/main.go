// Command calypso-portal lets isolated applications ask for files, links and settings of their user. It runs in the background of a desktop.
// Called xdg-open, it opens a file or link like applications do.
package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

func main() {
	name := filepath.Base(os.Args[0])
	if err := run(name, os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", name, err)
		os.Exit(1)
	}
}

func run(name string, arguments []string) error {
	if name == opener {
		return open(arguments)
	}
	if len(arguments) != 1 {
		return errors.New("usage: " + name + " PROGRAM-FOR-DIALOGS")
	}
	return serve(arguments[0])
}
