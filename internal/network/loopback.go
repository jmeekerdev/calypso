// Package network prepares the network for programs, and hides what they should not know about it.
package network

import (
	"fmt"
	"syscall"
	"unsafe"
)

const loopback = "lo"

// interfaceFlags matches struct ifreq in linux/if.h when it carries flags.
type interfaceFlags struct {
	name  [syscall.IFNAMSIZ]byte
	flags uint16
	_     [22]byte
}

// EnableLoopback turns on the network interface that local programs use to reach each other.
func EnableLoopback() error {
	socket, err := syscall.Socket(syscall.AF_INET, syscall.SOCK_DGRAM|syscall.SOCK_CLOEXEC, 0)
	if err != nil {
		return err
	}
	defer func() { _ = syscall.Close(socket) }()
	request := interfaceFlags{flags: syscall.IFF_UP}
	copy(request.name[:syscall.IFNAMSIZ-1], loopback)
	_, _, code := syscall.Syscall(syscall.SYS_IOCTL, uintptr(socket), syscall.SIOCSIFFLAGS, uintptr(unsafe.Pointer(&request)))
	if code != 0 {
		return fmt.Errorf("turn on the interface %s: %w", loopback, code)
	}
	return nil
}
