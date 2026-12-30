// Command portal lets applications ask for files, links and settings of their user. It runs in the background of every desktop.
// Called xdg-open, it opens a file or link like applications do.
package main

import (
	"fmt"
	"os"
	"path/filepath"
)

func main() {
	run := serve
	if filepath.Base(os.Args[0]) == opener {
		run = func() error { return open(os.Args[1:]) }
	}
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", filepath.Base(os.Args[0]), err)
		os.Exit(1)
	}
}
