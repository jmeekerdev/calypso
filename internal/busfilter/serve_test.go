package busfilter

import (
	"io"
	"net"
	"os"
	"path/filepath"
	"testing"

	"github.com/jmeekerdev/calypso/internal/dbus"
)

// answers are what the bus in these tests says, which knows a portal and somebody hidden.
var answers = map[string]dbus.Message{
	"Hello": {Signature: "s", Body: []any{":1.7"}}, "AddMatch": {},
	"ListNames":    {Signature: "as", Body: []any{[]any{driver, portal, ours, "org.kde.kwalletd"}}},
	"GetNameOwner": {Signature: "s", Body: []any{":1.2"}},
}

func listen(t *testing.T, name string) (path string, listener *net.UnixListener) {
	t.Helper()
	path = filepath.Join(t.TempDir(), name)
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	return path, listener
}

// fakeBus sends a signal of the portal before anyone is ready for it, and gives a file to whoever calls the portal.
func fakeBus(t *testing.T, listener *net.UnixListener) {
	socket, err := listener.AcceptUnix()
	if err != nil {
		return
	}
	s := dbus.NewStream(socket)
	defer func() { _ = s.Close() }()
	send := func(m dbus.Message, files ...*os.File) {
		p, err := dbus.Pack(m)
		if err != nil {
			t.Error(err)
		}
		p.Files = files
		_ = s.Send(p)
	}
	if err := s.Admit("12ab"); err != nil {
		t.Error(err)
	}
	for {
		p, err := s.Receive()
		if err != nil {
			return
		}
		reply, known := answers[p.Member]
		reply.Kind, reply.ReplyTo, reply.Serial, reply.Sender, reply.Destination = dbus.Reply, p.Serial, 9, driver, ":1.7"
		switch {
		case p.Member == "AddMatch":
			send(dbus.Message{Kind: dbus.Signal, Path: "/", Interface: "x.Y", Member: "Early", Serial: 8, Sender: ":1.2"})
			send(reply)
		case known:
			send(reply)
		default:
			reader, writer, err := os.Pipe()
			if err != nil {
				t.Error(err)
				return
			}
			_, _ = io.WriteString(writer, "content")
			_ = writer.Close()
			reply.Sender, reply.Signature, reply.Body = ":1.2", "h", []any{dbus.File(0)}
			send(reply, reader)
			_ = reader.Close()
		}
	}
}

// behindFilter returns the application's end of a connection to the fake bus.
func behindFilter(t *testing.T) *dbus.Stream {
	t.Helper()
	bus, listener := listen(t, "bus")
	go fakeBus(t, listener)
	path, own := listen(t, "own")
	file, err := own.File()
	if err != nil {
		t.Fatal(err)
	}
	end, err := Serve(bus, nil, file)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(end)
	_ = file.Close()
	socket, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	return dbus.NewStream(socket)
}

func TestApplicationsReachPortalsThroughTheFilter(t *testing.T) {
	s := behindFilter(t)
	defer func() { _ = s.Close() }()
	if identity, err := s.Join(); err != nil || identity != "12ab" {
		t.Fatalf("identity %q, %v", identity, err)
	}
	call := func(serial uint32, destination, member string) dbus.Packet {
		t.Helper()
		if err := s.Send(dbus.Packet{Message: dbus.Message{Kind: dbus.Call, Path: "/", Member: member, Destination: destination, Serial: serial}}); err != nil {
			t.Fatal(err)
		}
		return receive(t, s)
	}
	if p := call(1, driver, "Hello"); p.ReplyTo != 1 || firstText(p) != ":1.7" {
		t.Errorf("welcome %+v", p)
	}
	if p := receive(t, s); p.Member != "Early" {
		t.Errorf("got %+v instead of the signal", p)
	}
	if p := call(2, "org.kde.kwalletd", "Open"); p.Kind != dbus.Failure || p.ReplyTo != 2 {
		t.Errorf("a hidden program answers %+v", p)
	}
	checkFile(t, call(3, ":1.2", "OpenFile"))
}

func checkFile(t *testing.T, p dbus.Packet) {
	t.Helper()
	defer p.Close()
	if len(p.Files) != 1 || p.ReplyTo != 3 {
		t.Fatalf("the portal answers %+v", p)
	}
	if text, err := io.ReadAll(p.Files[0]); err != nil || string(text) != "content" {
		t.Errorf("the file has %q, %v", text, err)
	}
}

func receive(t *testing.T, s *dbus.Stream) dbus.Packet {
	t.Helper()
	p, err := s.Receive()
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestAddress(t *testing.T) {
	dir := t.TempDir()
	if got := Address("", dir); got != "" {
		t.Errorf("found %q without a bus", got)
	}
	if err := os.WriteFile(filepath.Join(dir, "bus"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for address, want := range map[string]string{
		"unix:path=/run/user/1/bus,guid=1": "/run/user/1/bus", "tcp:host=x;unix:guid=1,path=/a%20b": "/a b", "": filepath.Join(dir, "bus"), "unix:abstract=x": "",
	} {
		if got := Address(address, dir); got != want {
			t.Errorf("%q leads to %q", address, got)
		}
	}
}
