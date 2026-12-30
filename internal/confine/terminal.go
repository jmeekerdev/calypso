package confine

import (
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"syscall"

	"github.com/jmeekerdev/calypso/internal/terminal"
)

// terminalSent goes before the other end of the terminal. Without it, whatever comes is a problem.
const terminalSent = 0

// openTerminal creates it inside, where the program finds it by its name, and sends the other end to the daemon.
func (s Spec) openTerminal() error {
	if s.Terminal == nil {
		return nil
	}
	user, program, err := terminal.Create(s.Terminal.Size, s.UID, s.GID)
	if err != nil {
		return err
	}
	if err := terminal.Control(program); err != nil {
		return err
	}
	for number, used := range []bool{s.Terminal.Input, s.Terminal.Output, s.Terminal.Errors} {
		if !used {
			continue
		}
		if err := syscall.Dup3(int(program.Fd()), number, 0); err != nil {
			return fmt.Errorf("pass on the terminal: %w", err)
		}
	}
	if err := syscall.Sendmsg(resultFile, []byte{terminalSent}, syscall.UnixRights(int(user.Fd())), nil, 0); err != nil {
		return fmt.Errorf("send the terminal: %w", err)
	}
	return errors.Join(user.Close(), program.Close())
}

// receiveTerminal returns nothing if none is expected.
func receiveTerminal(result *net.UnixConn, expected bool) (*os.File, error) {
	if !expected {
		return nil, nil
	}
	first, rights := make([]byte, 1), make([]byte, syscall.CmsgSpace(4))
	n, size, _, _, err := result.ReadMsgUnix(first, rights)
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, errors.New("the isolation ended without a terminal")
	}
	if first[0] != terminalSent {
		rest, err := io.ReadAll(result)
		return nil, errors.Join(errors.New(string(first)+string(rest)), err)
	}
	messages, err := syscall.ParseSocketControlMessage(rights[:size])
	if err != nil || len(messages) != 1 {
		return nil, errors.Join(errors.New("the terminal is missing"), err)
	}
	files, err := syscall.ParseUnixRights(&messages[0])
	if err != nil || len(files) != 1 {
		return nil, errors.Join(errors.New("the terminal is missing"), err)
	}
	return os.NewFile(uintptr(files[0]), "terminal"), nil
}
