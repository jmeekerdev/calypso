// Package dialog asks people something. Another program shows the questions, and has no part in what follows from the answers.
package dialog

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

const (
	// SocketVariable tells the program where to ask what to show.
	SocketVariable = "DIALOG_SOCKET"
	// startTime is how long the program may take to connect.
	startTime = 30 * time.Second
	// largestAnswer leaves room for a choice of many files.
	largestAnswer = 1 << 20
)

// ErrClosed means that the person has closed the window without an answer.
var ErrClosed = errors.New("the dialog was closed")

// Conversation exchanges questions and answers, which are lines of JSON.
type Conversation interface {
	Ask(question, answer any) error
}

// Opener starts a program for each dialog.
type Opener struct {
	Program   string
	Directory string // For sockets, which only the user can enter.
	last      atomic.Int64
}

// Dialog is one window.
type Dialog struct {
	socket  *net.UnixConn
	answers *bufio.Scanner
	stop    func()
}

// Open returns once the program is ready to show something. The window closes with the context.
func (o *Opener) Open(ctx context.Context) (*Dialog, error) {
	path := filepath.Join(o.Directory, fmt.Sprintf("dialog-%d-%d.sock", os.Getpid(), o.last.Add(1)))
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return nil, err
	}
	defer func() { _ = listener.Close() }()
	command := exec.Command(o.Program)
	command.Env = append(os.Environ(), SocketVariable+"="+path)
	command.Stdout, command.Stderr = os.Stdout, os.Stderr
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := errors.Join(listener.SetDeadline(time.Now().Add(startTime)), command.Start()); err != nil {
		return nil, fmt.Errorf("show a dialog: %w", err)
	}
	ended := make(chan struct{})
	go func() {
		_ = command.Wait()
		close(ended)
		_ = listener.Close() // It will not connect anymore.
	}()
	kill := func() { _ = syscall.Kill(-command.Process.Pid, syscall.SIGKILL) }
	unfollow := context.AfterFunc(ctx, kill)
	stop := sync.OnceFunc(func() {
		unfollow()
		select {
		case <-ended:
		default:
			kill()
			<-ended
		}
	})
	socket, err := listener.AcceptUnix()
	if err != nil {
		stop()
		return nil, fmt.Errorf("the program for dialogs did not start: %w", errors.Join(ctx.Err(), err))
	}
	d := &Dialog{socket: socket, answers: bufio.NewScanner(socket), stop: stop}
	d.answers.Buffer(nil, largestAnswer)
	return d, nil
}

// Ask sends a question and waits for the answer.
func (d *Dialog) Ask(question, answer any) error {
	if err := json.NewEncoder(d.socket).Encode(question); err != nil {
		return ErrClosed
	}
	if !d.answers.Scan() {
		return ErrClosed
	}
	return json.Unmarshal(d.answers.Bytes(), answer)
}

// Close removes the window.
func (d *Dialog) Close() {
	_ = d.socket.Close()
	d.stop()
}
