// Package peer tells which process is at the other end of a local socket.
package peer

import (
	"errors"
	"net"
	"os"
	"syscall"
	"unsafe"
)

const peerPidfd = 77 // SO_PEERPIDFD

// Peer cannot be mistaken for another process as long as Process, its pidfd, is open.
type Peer struct {
	PID     int
	UID     uint32
	Process *os.File
}

// Of returns the process that has opened a connection.
func Of(connection net.Conn) (p Peer, err error) {
	local, ok := connection.(*net.UnixConn)
	if !ok {
		return p, errors.New("the request does not come from a process of this machine")
	}
	raw, err := local.SyscallConn()
	if err != nil {
		return p, err
	}
	var failed error
	err = raw.Control(func(fd uintptr) {
		var credentials *syscall.Ucred
		if credentials, failed = syscall.GetsockoptUcred(int(fd), syscall.SOL_SOCKET, syscall.SO_PEERCRED); failed != nil {
			return
		}
		p.PID, p.UID = int(credentials.Pid), credentials.Uid
		p.Process, failed = peerProcess(fd)
	})
	return p, errors.Join(err, failed)
}

func peerProcess(socket uintptr) (*os.File, error) {
	var pidfd int32
	size := uint32(unsafe.Sizeof(pidfd))
	_, _, code := syscall.Syscall6(syscall.SYS_GETSOCKOPT, socket, syscall.SOL_SOCKET, peerPidfd,
		uintptr(unsafe.Pointer(&pidfd)), uintptr(unsafe.Pointer(&size)), 0)
	if code != 0 {
		return nil, code
	}
	// Waiting for the end of the process then needs no thread.
	if err := syscall.SetNonblock(int(pidfd), true); err != nil {
		return nil, errors.Join(err, syscall.Close(int(pidfd)))
	}
	return os.NewFile(uintptr(pidfd), "pidfd"), nil
}
