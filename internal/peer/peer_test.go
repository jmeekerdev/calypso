package peer

import (
	"net"
	"os"
	"path/filepath"
	"testing"
)

func TestPeerIsTheProcessAtTheOtherEnd(t *testing.T) {
	path := filepath.Join(t.TempDir(), "socket")
	listener, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	client, err := net.Dial("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = client.Close() }()
	server, err := listener.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = server.Close() }()
	p, err := Of(server)
	if err != nil {
		t.Skip(err) // Needs a recent kernel.
	}
	defer func() { _ = p.Process.Close() }()
	if p.PID != os.Getpid() || p.UID != uint32(os.Getuid()) {
		t.Errorf("got %+v", p)
	}
}
