package wayland

import (
	"bytes"
	"encoding/binary"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/jmeekerdev/calypso/internal/brand"
)

// desktop answers like a real one, first to the question what it offers and then to the wish for a context.
func desktop(t *testing.T, offers string, answer []byte) (address string, asked <-chan []byte, files <-chan []int) {
	t.Helper()
	address = filepath.Join(t.TempDir(), "wayland")
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: address, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	requests, descriptors := make(chan []byte, 1), make(chan []int, 1)
	go func() {
		socket, err := listener.AcceptUnix()
		if err != nil {
			return
		}
		defer func() { _ = socket.Close() }()
		if _, err := io.ReadFull(socket, make([]byte, 24)); err != nil {
			return
		}
		_, _ = socket.Write(bytes.Join([][]byte{
			message(registry, registryGlobal, number(1), text("wl_compositor"), number(6)),
			message(registry, registryGlobal, number(23), text(offers), number(1)), message(listed, 0, number(0)),
		}, nil))
		data, rights := make([]byte, 4096), make([]byte, 64)
		n, size, _, _, err := socket.ReadMsgUnix(data, rights)
		if err != nil {
			return
		}
		messages, _ := syscall.ParseSocketControlMessage(rights[:size])
		received, _ := syscall.ParseUnixRights(&messages[0])
		requests <- data[:n]
		descriptors <- received
		_, _ = socket.Write(answer)
	}()
	return address, requests, descriptors
}

func openNull(t *testing.T) *os.File {
	t.Helper()
	file, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = file.Close() })
	return file
}

func TestDesktopAcceptsUntilTheEnd(t *testing.T) {
	address, asked, files := desktop(t, manager, message(accepted, 0, number(0)))
	end, err := Accept(address, "notes", "app-1", openNull(t))
	if err != nil {
		t.Fatal(err)
	}
	request := <-asked
	if binary.NativeEndian.Uint32(request) != registry || binary.NativeEndian.Uint32(request[8:]) != 23 {
		t.Errorf("bound something else: %x", request[:12])
	}
	for _, want := range []string{"notes\x00", "app-1\x00", brand.Engine + "\x00"} {
		if !bytes.Contains(request, []byte(want)) {
			t.Errorf("no %q in %q", want, request)
		}
	}
	received := <-files
	if len(received) != 2 {
		t.Fatalf("got %d files", len(received))
	}
	alive := os.NewFile(uintptr(received[1]), "alive")
	end()
	if n, err := alive.Read(make([]byte, 1)); n != 0 || err != io.EOF {
		t.Errorf("the desktop does not notice the end: %d, %v", n, err)
	}
}

func TestDesktopsWithoutIsolationAreRefused(t *testing.T) {
	address, _, _ := desktop(t, "wl_shm", nil)
	if _, err := Accept(address, "notes", "app-1", openNull(t)); err == nil || !strings.Contains(err.Error(), "cannot isolate") {
		t.Errorf("got %v", err)
	}
}

func TestErrorsOfTheDesktopAreReported(t *testing.T) {
	address, _, _ := desktop(t, manager, message(display, displayError, number(contexts), number(1), text("bad socket")))
	if _, err := Accept(address, "notes", "app-1", openNull(t)); err == nil || !strings.Contains(err.Error(), "bad socket") {
		t.Errorf("got %v", err)
	}
}

func TestTextFillsWholeNumbers(t *testing.T) {
	for value, want := range map[string]int{"abc": 8, "abcd": 12, "": 8} {
		if got := len(text(value)); got != want {
			t.Errorf("%q takes %d bytes, want %d", value, got, want)
		}
	}
}

func TestAddressOfTheDesktop(t *testing.T) {
	for name, want := range map[string]string{"": "", "wayland-1": "/run/user/5/wayland-1", "/other": "/other"} {
		if got := Address(name, "/run/user/5"); got != want {
			t.Errorf("%q: got %q", name, got)
		}
	}
}
