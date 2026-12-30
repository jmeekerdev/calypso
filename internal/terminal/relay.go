package terminal

import (
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"
)

// pause is how long to wait for a stop, which the kernel leaves out if no shell could continue the program.
const pause = 100 * time.Millisecond

// Relay connects the user's terminal with that of a program.
type Relay struct {
	user, program *os.File
	before        syscall.Termios
	copied        chan struct{}
	resized       chan os.Signal
}

// Connect copies in both directions until Finish. It takes over both files.
func Connect(user, program *os.File) (*Relay, error) {
	before, err := Raw(user)
	if err != nil {
		_, _ = user.Close(), program.Close()
		return nil, err
	}
	r := &Relay{user: user, program: program, before: before, copied: make(chan struct{}), resized: make(chan os.Signal, 1)}
	signal.Notify(r.resized, syscall.SIGWINCH)
	r.resize() // It may have changed since the program was asked for.
	go func() {
		for range r.resized {
			r.resize()
		}
	}()
	go func() { _, _ = io.Copy(program, user) }()
	go func() {
		defer close(r.copied)
		_, _ = io.Copy(user, program) // It ends with an error once no program has the terminal anymore.
	}()
	return r, nil
}

func (r *Relay) resize() {
	if size, err := SizeOf(r.user); err == nil {
		_ = Resize(r.program, size)
	}
}

// Suspend gives the terminal back to the shell, and returns once the user continues the program.
func (r *Relay) Suspend() {
	continued := make(chan os.Signal, 1)
	signal.Notify(continued, syscall.SIGCONT)
	defer signal.Stop(continued)
	_ = Restore(r.user, r.before)
	_ = syscall.Kill(0, syscall.SIGTSTP)
	select {
	case <-continued:
	case <-time.After(pause):
	}
	_, _ = Raw(r.user)
	r.resize()
}

// Finish waits for the last output of the program, which must have ended, and leaves the user's terminal as it was.
func (r *Relay) Finish() {
	<-r.copied
	signal.Stop(r.resized)
	close(r.resized)
	_ = Restore(r.user, r.before)
	_, _ = r.user.Close(), r.program.Close()
}
