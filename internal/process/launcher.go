package process

import (
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"slices"
	"syscall"

	"github.com/jmeekerdev/calypso/internal/layout"
	"github.com/jmeekerdev/calypso/internal/mounts"
)

// ownProgram is the daemon itself, even after its file was replaced by an update.
const ownProgram = "/proc/self/exe"

// waitPidfd is P_PIDFD of linux/wait.h.
const waitPidfd = 3

// Launcher starts applications.
type Launcher struct {
	Groups Groups
	Log    func(format string, args ...any)
}

// Running is an application that ends as a whole when its main process does.
type Running struct {
	name    string
	command *exec.Cmd
	group   group
	// view is the pidfd of the main process, through which its view can be entered.
	view *os.File
	// terminal is the other end of the one that the application has, if any.
	terminal *os.File
	log      func(format string, args ...any)
}

// Launch returns once the application runs. If any step of its isolation fails, it does not.
func (l Launcher) Launch(a Application) (*Running, error) {
	group, err := l.Groups.create(a.Name)
	if err != nil {
		return nil, err
	}
	r := &Running{name: a.Name, group: group, log: l.Log}
	if err := r.start(a); err != nil {
		return nil, errors.Join(err, group.kill(), group.remove())
	}
	return r, nil
}

// start starts a copy of the daemon, which isolates itself and then becomes the application.
func (r *Running) start(a Application) error {
	specReader, specWriter, err := os.Pipe()
	if err != nil {
		return err
	}
	resultReader, resultWriter, err := resultSockets()
	if err != nil {
		return errors.Join(err, specReader.Close(), specWriter.Close())
	}
	defer func() { _ = resultReader.Close() }()
	directory, err := r.group.open()
	if err != nil {
		return errors.Join(err, specReader.Close(), specWriter.Close(), resultWriter.Close())
	}
	pidfd := -1
	r.command = ownCopy(append([]*os.File{specReader, resultWriter}, a.inherited()...), &syscall.SysProcAttr{
		Setsid: true, Cloneflags: a.Spec.Namespaces(), UseCgroupFD: true, CgroupFD: int(directory.Fd()), PidFD: &pidfd,
	})
	r.command.Stdout, r.command.Stderr = a.Output, a.Errors
	if a.Input != nil {
		r.command.Stdin = a.Input
	}
	err = r.command.Start()
	// The copy has its own references to these.
	_, _, _ = specReader.Close(), resultWriter.Close(), directory.Close()
	if err != nil {
		return errors.Join(err, specWriter.Close())
	}
	r.view = os.NewFile(uintptr(pidfd), "pidfd")
	if r.terminal, err = a.Spec.Send(specWriter, resultReader); err != nil {
		_ = r.command.Process.Kill()
		_ = r.command.Wait() // The copy always fails here, and has already told why.
		return errors.Join(err, r.view.Close())
	}
	return nil
}

// resultSockets can pass on files, unlike a pipe.
func resultSockets() (reader *net.UnixConn, writer *os.File, err error) {
	pair, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM|syscall.SOCK_CLOEXEC, 0)
	if err != nil {
		return nil, nil, err
	}
	ours, writer := os.NewFile(uintptr(pair[0]), "result"), os.NewFile(uintptr(pair[1]), "result")
	connection, err := net.FileConn(ours)
	if err = errors.Join(err, ours.Close()); err != nil {
		return nil, nil, errors.Join(err, writer.Close())
	}
	return connection.(*net.UnixConn), writer, nil
}

// ownCopy gets no variables, which could tell applications about the daemon.
func ownCopy(files []*os.File, attributes *syscall.SysProcAttr) *exec.Cmd {
	command := exec.Command(ownProgram, layout.Confine)
	command.Dir, command.Env, command.ExtraFiles, command.SysProcAttr = "/", []string{}, files, attributes
	return command
}

// End waits for the main process. The problem says why it has ended if it did not exit by itself.
func (r *Running) End() (result syscall.WaitStatus, problem error) {
	err := r.command.Wait()
	if err := errors.Join(r.group.kill(), r.group.remove(), r.view.Close()); err != nil {
		r.log("%s: %v", r.name, err)
	}
	if r.command.ProcessState == nil {
		return 0, err
	}
	result = r.command.ProcessState.Sys().(syscall.WaitStatus)
	if result.Signaled() {
		problem = fmt.Errorf("ended by signal: %s", result.Signal())
	}
	return result, problem
}

// Terminal returns the other end of the application's terminal to whoever connects it with the user, or nothing.
func (r *Running) Terminal() *os.File { return r.terminal }

// Stopped waits until the main process stops, which is true, or ends.
func (r *Running) Stopped() bool {
	// The number stays valid, because End may close the original meanwhile.
	pidfd, err := r.duplicate()
	if err != nil {
		return false
	}
	defer func() { _ = syscall.Close(pidfd) }()
	for {
		_, _, code := syscall.Syscall6(syscall.SYS_WAITID, waitPidfd, uintptr(pidfd), 0, syscall.WSTOPPED, 0, 0)
		if code != syscall.EINTR {
			return code == 0
		}
	}
}

func (r *Running) duplicate() (fd int, err error) {
	raw, err := r.view.SyscallConn()
	if err != nil {
		return -1, err
	}
	problem := raw.Control(func(original uintptr) {
		number, _, code := syscall.Syscall(syscall.SYS_FCNTL, original, syscall.F_DUPFD_CLOEXEC, 0)
		if fd = int(number); code != 0 {
			err = code
		}
	})
	return fd, errors.Join(problem, err)
}

// Signal reaches only the main process.
func (r *Running) Signal(number syscall.Signal) { _ = r.command.Process.Signal(number) }

// Kill ends all processes of the application.
func (r *Running) Kill() { _ = r.group.kill() }

// Show makes more files visible while it runs.
func (r *Running) Show(files map[string]mounts.Lent) error {
	return mounts.Within(r.view, func() error {
		for path, file := range files {
			if err := file.Show(path); err != nil {
				return err
			}
		}
		return nil
	})
}

func (a Application) inherited() (files []*os.File) {
	if a.Socket != nil {
		files = append(files, a.Socket)
	}
	for _, lent := range a.Lent {
		files = append(files, lent.Mount.File())
	}
	return slices.Clip(files)
}
