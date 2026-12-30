// Package process starts isolated programs for the daemon, each in a control group of its own.
package process

import (
	"os"

	"github.com/jmeekerdev/calypso/internal/confine"
	"github.com/jmeekerdev/calypso/internal/mounts"
)

// Application is a program that a person has started and that is isolated from everything else of that person.
type Application struct {
	// Name is never used twice.
	Name string
	Spec confine.Spec
	// Input is what it reads, or nothing if it is missing.
	Input *os.File
	// Output and Errors are where it writes.
	Output, Errors *os.File
	// Socket is one on which it listens, if its Spec says so.
	Socket *os.File
	// Lent has a copy for each entry in the Spec.
	Lent []mounts.Lent
}
