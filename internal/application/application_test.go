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

func nowheres(t *testing.T) [Streams]*os.File {
	return [Streams]*os.File{nowhere(t), nowhere(t), nowhere(t)}
}

// playInit writes to the output, waits for a signal and then reports the end.
func playInit(t *testing.T, c Connection, signals chan<- os.Signal) error {
	var r Request
	files, err := c.Expect(&r, Streams)
	if err != nil {
		return err
	}
	if r.Program != "notes" || !slices.Equal(r.Arguments, []string{"a b"}) {
		t.Errorf("got %+v", r)
	}
	_, err = files[1].WriteString("written by " + r.Program)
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
	status, err := client.Run(Request{Program: "notes", Arguments: []string{"a b"}}, [Streams]*os.File{nowhere(t), writer, nowhere(t)}, signals)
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
		files, err := c.Expect(&r, Streams)
		CloseAll(files)
		return errors.Join(err, c.Send(Started{Error: "not for you"}))
	})
	if _, err := (Client{Path: path}).Run(Request{}, nowheres(t), nil); err == nil || err.Error() != "not for you" {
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

// person notes what an application asks of them.
type person struct{ notes []string }

func (p *person) Suspend() { p.notes = append(p.notes, "suspended") }
func (p *person) Finish()  { p.notes = append(p.notes, "finished") }

// start answers a request and skips to the beginning of the application.
func start(c Connection, started Started, files ...*os.File) error {
	var r Request
	received, err := c.Expect(&r, Streams)
	CloseAll(received)
	var decision Decision
	err = errors.Join(err, c.Send(Offer{}))
	_, problem := c.Expect(&decision, 0)
	return errors.Join(err, problem, c.Send(started, files...))
}

func attachTo(t *testing.T, answer func(Connection) error) (p *person, attached int, err error) {
	p = &person{}
	client := Client{
		Path:   serve(t, answer),
		Accept: func(Offer, map[string]*os.File) ([]string, func(), error) { return nil, func() {}, nil },
		Attach: func(terminal *os.File) (Attachment, error) {
			if attached++; terminal != nil {
				p.notes = append(p.notes, "terminal")
			}
			return p, nil
		},
	}
	_, err = client.Run(Request{}, nowheres(t), nil)
	return p, attached, err
}

func TestAStoppedApplicationContinuesWithTheUser(t *testing.T) {
	other := nowhere(t)
	p, _, err := attachTo(t, func(c Connection) error {
		err := errors.Join(start(c, Started{Terminal: true, Input: true}, other), c.Send(Ended{Stopped: true}))
		var signal Signal
		if _, problem := c.Expect(&signal, 0); problem != nil || signal.Number != syscall.SIGCONT {
			t.Errorf("got %+v, %v", signal, problem)
		}
		return errors.Join(err, c.Send(Ended{}))
	})
	if want := []string{"terminal", "suspended", "finished"}; err != nil || !slices.Equal(p.notes, want) {
		t.Errorf("got %q, %v", p.notes, err)
	}
}

func TestInputIsReadOnlyForThoseThatMay(t *testing.T) {
	for _, allowed := range []bool{false, true} {
		_, attached, err := attachTo(t, func(c Connection) error {
			return errors.Join(start(c, Started{Input: allowed}), c.Send(Ended{}))
		})
		if err != nil || (attached == 1) != allowed {
			t.Errorf("allowed %v: attached %d times, %v", allowed, attached, err)
		}
	}
	if _, attached, err := attachTo(t, func(c Connection) error { return start(c, Started{Terminal: true}) }); err == nil || attached > 0 {
		t.Error("a missing terminal goes unnoticed")
	}
}

func TestTheProxyRunsUntilTheApplicationEnds(t *testing.T) {
	other := nowhere(t)
	for _, tc := range []struct {
		started Started
		files   []*os.File
		problem error
		want    []string
	}{
		{Started{Proxy: &Proxy{Hosts: []string{"a.org"}}}, []*os.File{other}, nil, []string{"a.org", "ended"}},
		{Started{Terminal: true, Proxy: &Proxy{}}, []*os.File{other, other}, nil, []string{"ended"}},
		{Started{Proxy: &Proxy{Hosts: []string{"a.org"}}}, []*os.File{other}, errors.New("broken"), []string{"a.org"}},
		{Started{Terminal: true, Proxy: &Proxy{}}, []*os.File{other}, nil, nil}, {Started{}, []*os.File{other}, nil, nil},
	} {
		var notes []string
		client := Client{
			Path: serve(t, func(c Connection) error {
				err := start(c, tc.started, tc.files...)
				_ = c.Send(Ended{}) // The other side may have given up.
				return err
			}),
			Accept: func(Offer, map[string]*os.File) ([]string, func(), error) { return nil, func() {}, nil },
			Attach: func(*os.File) (Attachment, error) { return &person{}, nil },
			Connect: func(_ *os.File, allowed []string) (func(), error) {
				notes = append(notes, allowed...)
				return func() { notes = append(notes, "ended") }, tc.problem
			},
		}
		_, err := client.Run(Request{}, nowheres(t), nil)
		if ran := slices.Contains(tc.want, "ended"); (err == nil) != ran || !slices.Equal(notes, tc.want) {
			t.Errorf("%+v: got %q, %v", tc.started, notes, err)
		}
	}
}
