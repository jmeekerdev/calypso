package main

import (
	"io"
	"os"

	"github.com/jmeekerdev/calypso/internal/application"
	"github.com/jmeekerdev/calypso/internal/terminal"
)

// input keeps our own from the application until the daemon says that it may read it.
type input struct {
	from, reader *os.File
	// writer is missing if ours is a terminal, which the application gets in another way or not at all.
	writer *os.File
}

func openInput(from *os.File) (i input, err error) {
	i.from = from
	if terminal.Is(from) {
		i.reader, err = os.Open(os.DevNull)
		return i, err
	}
	i.reader, i.writer, err = os.Pipe()
	return i, err
}

func (i input) close() { application.CloseAll([]*os.File{i.reader}) }

// attach passes on what the user types, or what another program writes.
func (i input) attach(other *os.File) (application.Attachment, error) {
	if i.writer != nil {
		go func() {
			_, _ = io.Copy(i.writer, i.from)
			_ = i.writer.Close()
		}()
	}
	if other == nil {
		return nothing{}, nil
	}
	// Another open file is needed, because its settings for reading are not those of the shell.
	user, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		_ = other.Close()
		return nil, err
	}
	return terminal.Connect(user, other)
}

// nothing is there to do for an application without a terminal.
type nothing struct{}

func (nothing) Suspend() {}
func (nothing) Finish()  {}
