package terminal

import (
	"bufio"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"
)

func create(t *testing.T, size Size) (user, program *os.File) {
	t.Helper()
	user, program, err := Create(size, uint32(os.Getuid()), uint32(os.Getgid()))
	if err != nil {
		t.Skipf("this machine does not allow the test: %v", err)
	}
	t.Cleanup(func() { _, _ = user.Close(), program.Close() })
	return user, program
}

func settings(t *testing.T, file *os.File) syscall.Termios {
	t.Helper()
	before, err := Raw(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := Restore(file, before); err != nil {
		t.Fatal(err)
	}
	return before
}

func TestSizeIsThatOfTheUser(t *testing.T) {
	want := Size{Rows: 30, Columns: 100, Width: 800, Height: 600}
	_, program := create(t, want)
	if got, err := SizeOf(program); err != nil || got != want {
		t.Errorf("got %+v, %v", got, err)
	}
	reader, _, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := SizeOf(reader); err == nil {
		t.Error("a pipe is a terminal")
	}
}

// screen plays the person: what is typed goes to keys, and what they would see comes from the lines.
func screen(t *testing.T, keys *os.File) (lines <-chan string) {
	t.Helper()
	seen := make(chan string, 100)
	go func() {
		for reader := bufio.NewScanner(keys); reader.Scan(); {
			seen <- strings.TrimRight(reader.Text(), "\r")
		}
	}()
	return seen
}

func expect(t *testing.T, lines <-chan string, want string) {
	t.Helper()
	for deadline := time.After(10 * time.Second); ; {
		select {
		case line := <-lines:
			if strings.Contains(line, want) {
				return
			}
		case <-deadline:
			t.Fatalf("%q did not appear", want)
		}
	}
}

func TestKeysReachTheProgramAndTheTerminalIsLeftAsItWas(t *testing.T) {
	person, user := create(t, Size{Rows: 24, Columns: 80})
	ours, program := create(t, Size{})
	before := settings(t, user)
	command := exec.Command("/bin/sh", "-c", `trap 'echo interrupted; exit 3' INT; echo "size $(stty size 2>/dev/null)"; read -r word; echo "heard $word"; while :; do sleep 0.1; done`)
	command.Stdin, command.Stdout, command.Stderr = program, program, program
	command.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	_ = program.Close()
	// The relay takes over its files, while the test still needs that of the user.
	fd, err := syscall.Dup(int(user.Fd()))
	if err != nil {
		t.Fatal(err)
	}
	relay, err := Connect(os.NewFile(uintptr(fd), "user"), ours)
	if err != nil {
		t.Fatal(err)
	}
	lines := screen(t, person)
	if size, err := SizeOf(ours); err != nil || size.Columns != 80 {
		t.Errorf("the program has the size %+v, %v", size, err)
	}
	_, _ = person.WriteString("hello\r")
	expect(t, lines, "heard hello")
	_, _ = person.WriteString("\x03")
	expect(t, lines, "interrupted")
	_ = command.Wait()
	relay.Finish()
	if command.ProcessState.ExitCode() != 3 {
		t.Errorf("ended with %v", command.ProcessState)
	}
	if after := settings(t, user); after != before {
		t.Errorf("the settings were %+v and are %+v", before, after)
	}
}
