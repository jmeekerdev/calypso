package confine

import (
	"fmt"
	"os"
	"syscall"

	"github.com/jmeekerdev/calypso/internal/terminal"
)

// openTerminal creates it inside, where the program finds it by its name, and returns the other end.
func (s Spec) openTerminal() (*os.File, error) {
	user, program, err := terminal.Create(s.Terminal.Size, s.UID, s.GID)
	if err != nil {
		return nil, err
	}
	if err := terminal.Control(program); err != nil {
		return nil, err
	}
	for number, used := range []bool{s.Terminal.Input, s.Terminal.Output, s.Terminal.Errors} {
		if !used {
			continue
		}
		if err := syscall.Dup3(int(program.Fd()), number, 0); err != nil {
			return nil, fmt.Errorf("pass on the terminal: %w", err)
		}
	}
	return user, program.Close()
}
