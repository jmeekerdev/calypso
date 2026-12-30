// Package testsockets gives tests connected sockets without a listener.
package testsockets

import (
	"net"
	"os"
	"syscall"
	"testing"
)

// Pair returns two ends of a connection, of the kind SOCK_STREAM or SOCK_SEQPACKET.
func Pair(t testing.TB, kind int) (one, other *net.UnixConn) {
	t.Helper()
	numbers, err := syscall.Socketpair(syscall.AF_UNIX, kind|syscall.SOCK_CLOEXEC, 0)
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
