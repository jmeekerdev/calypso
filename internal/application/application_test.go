package application

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
)

// serve plays the daemon for one connection.
func serve(t *testing.T, answer func(Connection) error) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "socket")
	listener, err := net.ListenUnix("unixpacket", &net.UnixAddr{Name: path, Net: "unixpacket"})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		socket, err := listener.AcceptUnix()
		if err == nil {
			c := NewConnection(socket)
			err = errors.Join(answer(c), c.Close())
		}
		done <- err
	}()
	t.Cleanup(func() {
		_ = listener.Close()
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
	return path
}

func nowhere(t *testing.T) *os.File {
	t.Helper()
	file, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = file.Close() })
	return file
}

// playInit writes to the output, waits for a signal and then reports the end.
func playInit(t *testing.T, c Connection, signals chan<- os.Signal) error {
	var r Request
	files, err := c.Expect(&r, 2)
	if err != nil {
		return err
	}
	if r.Program != "notes" || !slices.Equal(r.Arguments, []string{"a b"}) {
		t.Errorf("got %+v", r)
	}
	_, err = files[0].WriteString("written by " + r.Program)
	CloseAll(files)
	err = errors.Join(err, c.Send(Offer{Application: "notes", Instance: "app-1", Sockets: []string{Display, Bus}}, nowhere(t), nowhere(t)))
	var decision Decision
	if _, problem := c.Expect(&decision, 0); problem != nil || !slices.Equal(decision.Sockets, []string{Bus}) {
		t.Errorf("got %+v, %v", decision, problem)
	}
	signals <- syscall.SIGTERM
	err = errors.Join(err, c.Send(Started{}))
	var signal Signal
	if _, problem := c.Expect(&signal, 0); problem != nil || signal.Number != syscall.SIGTERM {
		t.Errorf("got %+v, %v", signal, problem)
	}
	return errors.Join(err, c.Send(Ended{Status: 7}))
}

func TestApplicationRunsWithSignalsAndOutput(t *testing.T) {
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	signals, shown := make(chan os.Signal, 1), ""
	client := Client{
		Path: serve(t, func(c Connection) error { return playInit(t, c, signals) }),
		Accept: func(o Offer, sockets map[string]*os.File) ([]string, func(), error) {
			if shown = o.Application; sockets[Display] == nil || sockets[Bus] == nil {
				t.Errorf("sockets %v", sockets)
			}
			return []string{Bus}, func() { shown += " ended" }, nil
		},
	}
	status, err := client.Run(Request{Program: "notes", Arguments: []string{"a b"}}, writer, nowhere(t), signals)
	if err != nil || status != 7 || shown != "notes ended" {
		t.Errorf("got %d, %v, shown %q", status, err, shown)
	}
	text := make([]byte, 100)
	if n, _ := reader.Read(text); string(text[:n]) != "written by notes" {
		t.Errorf("output %q", text[:n])
	}
}

func TestRefusalIsReported(t *testing.T) {
	path := serve(t, func(c Connection) error {
		var r Request
		files, err := c.Expect(&r, 2)
		CloseAll(files)
		return errors.Join(err, c.Send(Started{Error: "not for you"}))
	})
	if _, err := (Client{Path: path}).Run(Request{}, nowhere(t), nowhere(t), nil); err == nil || err.Error() != "not for you" {
		t.Errorf("got %v", err)
	}
}

func TestLongArgumentsAreRefusedBeforeSending(t *testing.T) {
	err := Connection{}.Send(Request{Arguments: []string{strings.Repeat("x", largestMessage)}})
	if err == nil || !strings.Contains(err.Error(), "too long") {
		t.Errorf("got %v", err)
	}
}

func TestOnlyHarmlessVariablesArePassedOn(t *testing.T) {
	got := Harmless([]string{"LANG=de", "LC_ALL=C", "SSH_AUTH_SOCK=/x", "WAYLAND_DISPLAY=wayland-1", "TOKEN=LANG=", "LD_PRELOAD=/x", "XCURSOR_SIZE=24"})
	if !slices.Equal(got, []string{"LANG=de", "LC_ALL=C", "XCURSOR_SIZE=24"}) {
		t.Errorf("got %q", got)
	}
}

func TestPermissionsAreManagedThroughInit(t *testing.T) {
	path := serve(t, func(c Connection) error {
		var r Request
		if _, err := c.Expect(&r, 0); err != nil || r.Manage == nil || *r.Manage.Change != (Change{Application: "notes"}) {
			t.Errorf("got %+v, %v", r, err)
		}
		return c.Send(Managed{Applications: []Permissions{{Application: "notes"}}})
	})
	if list, err := (Client{Path: path}).Manage(&Change{Application: "notes"}); err != nil || len(list) != 1 || list[0].Application != "notes" {
		t.Errorf("got %+v, %v", list, err)
	}
}
