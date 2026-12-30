package pipewire

import (
	"errors"
	"net"
	"os"
	"path/filepath"
)

// Open connects to PipeWire with the rights of an application, which gets the connection as a file.
// The returned function makes PipeWire cut the connection off, no matter who has it by then.
func Open(address, dir string, a Application) (file *os.File, end func(), err error) {
	folder, err := os.MkdirTemp(dir, "pipewire-")
	if err != nil {
		return nil, nil, err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(folder)) }()
	at := &net.UnixAddr{Name: filepath.Join(folder, "socket"), Net: "unix"}
	listener, err := net.ListenUnix("unix", at)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = listener.Close() }()
	passed, err := listener.File()
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = passed.Close() }()
	stop, err := Accept(address, a, passed)
	if err != nil {
		return nil, nil, err
	}
	socket, err := net.DialUnix("unix", nil, at)
	if err != nil {
		stop()
		return nil, nil, err
	}
	file, err = socket.File()
	// Another open copy would hide from PipeWire that the application has ended, and leave a camera on.
	if err = errors.Join(err, socket.Close()); err != nil {
		stop()
		return nil, nil, err
	}
	return file, stop, nil
}
