package dbus

import (
	"io"
	"net"
	"os"
	"reflect"
	"strings"
	"syscall"
	"testing"
)

// pair returns two ends of a connection.
func pair(t *testing.T) (one, other *net.UnixConn) {
	t.Helper()
	numbers, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM|syscall.SOCK_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	var ends []*net.UnixConn
	for _, number := range numbers {
		file := os.NewFile(uintptr(number), "socket")
		end, err := net.FileConn(file)
		if err != nil {
			t.Fatal(err)
		}
		_ = file.Close()
		t.Cleanup(func() { _ = end.Close() })
		ends = append(ends, end.(*net.UnixConn))
	}
	return ends[0], ends[1]
}

func TestStreamsPassMessagesOn(t *testing.T) {
	a, b := pair(t)
	from, to := NewStream(a), NewStream(b)
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	p, err := Pack(Message{Kind: Call, Path: "/", Member: "Take", Serial: 3, options: 4, Signature: "sh", Body: []any{"x", File(0)}})
	if err != nil {
		t.Fatal(err)
	}
	plain := p
	p.Files = []*os.File{writer}
	// All messages can arrive at once, but the file belongs to the second one.
	for _, packet := range []Packet{plain, p, plain} {
		if err := from.Send(packet); err != nil {
			t.Fatal(err)
		}
	}
	_ = writer.Close()
	for _, files := range []int{0, 1, 0} {
		checkPacket(t, to, files)
	}
	if text, err := io.ReadAll(reader); err != nil || string(text) != "through" {
		t.Errorf("read %q, %v", text, err)
	}
}

// checkPacket writes to the file that comes along.
func checkPacket(t *testing.T, s *Stream, files int) {
	t.Helper()
	got, err := s.Receive()
	if err != nil || len(got.Files) != files || got.Member != "Take" || got.Serial != 3 || got.options != 4 {
		t.Fatalf("got %+v, %v", got, err)
	}
	if values, err := got.Values(); err != nil || !reflect.DeepEqual(values, []any{"x", File(0)}) {
		t.Errorf("values %v, %v", values, err)
	}
	for _, file := range got.Files {
		_, _ = io.WriteString(file, "through")
	}
	got.Close()
}

func TestStreamsRefuseDishonestMessages(t *testing.T) {
	for name, m := range map[string]Message{"missing file": {Kind: Call, Path: "/", Member: "X", Serial: 1, files: 1}, "no header": {}} {
		a, b := pair(t)
		data, err := m.encode()
		if err != nil {
			t.Fatal(err)
		}
		if name == "no header" {
			data = []byte(strings.Repeat("x", fixedHeader))
		}
		_, _ = a.Write(data)
		if p, err := NewStream(b).Receive(); err == nil {
			t.Errorf("%s: got %+v", name, p)
		}
	}
	a, b := pair(t)
	file, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	data, err := Message{Kind: Call, Path: "/", Member: "X", Serial: 1}.encode()
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		var err error
		for err == nil {
			err = writeWithFiles(a, data, []*os.File{file, file, file})
		}
	}()
	s := NewStream(b)
	for err == nil {
		_, err = s.Receive()
	}
	if s.Release(); !strings.Contains(err.Error(), "too many files") {
		t.Errorf("files that no message mentions: %v", err)
	}
	_ = b.Close()
	<-done
}

// Libraries introduce themselves in different ways.
func TestStreamsAdmitAllLibraries(t *testing.T) {
	for name, test := range map[string]struct{ says, hears string }{
		"libdbus": {"\x00AUTH EXTERNAL 31\r\nNEGOTIATE_UNIX_FD\r\nBEGIN\r\n", "OK 12ab\r\nAGREE_UNIX_FD\r\n"},
		"systemd": {"\x00AUTH EXTERNAL\r\nDATA\r\nNEGOTIATE_UNIX_FD\r\nBEGIN\r\n", "DATA\r\nOK 12ab\r\nAGREE_UNIX_FD\r\n"},
		"glib":    {"\x00AUTH\r\nAUTH EXTERNAL 31\r\nBEGIN\r\n", "REJECTED EXTERNAL\r\nOK 12ab\r\n"},
		"unknown": {"\x00HELP\r\nBEGIN\r\n", "ERROR \"unknown command\"\r\n"},
	} {
		a, b := pair(t)
		_, _ = io.WriteString(a, test.says)
		if err := NewStream(b).Admit("12ab"); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		_ = b.Close()
		if heard, err := io.ReadAll(a); err != nil || string(heard) != test.hears {
			t.Errorf("%s: heard %q, %v", name, heard, err)
		}
	}
	a, b := pair(t)
	_, _ = io.WriteString(a, "GET / HTTP/1.1\r\n")
	if err := NewStream(b).Admit("12ab"); err == nil {
		t.Error("admitted something else")
	}
}
