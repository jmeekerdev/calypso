package sockets_test

import (
	"io"
	"net"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jmeekerdev/calypso/internal/sockets"
)

func listen(t *testing.T) (string, *net.UnixListener) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "socket")
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	return path, listener
}

// serve returns the path at which an application connects, and what stops that.
func serve(t *testing.T, connect func(*net.UnixConn)) (path string, end func()) {
	t.Helper()
	path, listener := listen(t)
	file, err := listener.File()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	if end, err = sockets.Serve(file, connect); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(end)
	return path, end
}

func dial(t *testing.T, path string) *net.UnixConn {
	t.Helper()
	socket, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = socket.Close() })
	return socket
}

func TestBothDirectionsPassUntilTheirEnd(t *testing.T) {
	outside, listener := listen(t)
	go func() {
		socket, err := listener.AcceptUnix()
		if err != nil {
			return
		}
		defer func() { _ = socket.Close() }()
		// The answer comes only after the end of the question.
		question, _ := io.ReadAll(socket)
		_, _ = socket.Write(append([]byte("re: "), question...))
	}()
	inside, _ := serve(t, sockets.To(outside))
	socket := dial(t, inside)
	if _, err := socket.Write([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	if err := socket.CloseWrite(); err != nil {
		t.Fatal(err)
	}
	if got, err := io.ReadAll(socket); string(got) != "re: hello" || err != nil {
		t.Errorf("got %q, %v", got, err)
	}
}

func TestWithoutSomebodyOutsideTheConnectionEndsSlowly(t *testing.T) {
	inside, listener := listen(t)
	socket := dial(t, inside)
	accepted, err := listener.AcceptUnix()
	if err != nil {
		t.Fatal(err)
	}
	synctest.Test(t, func(t *testing.T) {
		started := time.Now()
		sockets.To("/nonexistent")(accepted)
		if passed := time.Since(started); passed != time.Second {
			t.Errorf("it took %v", passed)
		}
	})
	if n, err := socket.Read(make([]byte, 1)); n != 0 || err != io.EOF {
		t.Errorf("got %d, %v", n, err)
	}
}

func TestOnlySocketsAreServed(t *testing.T) {
	file, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	if _, err := sockets.Serve(file, func(*net.UnixConn) {}); err == nil {
		t.Error("something else was served")
	}
}
