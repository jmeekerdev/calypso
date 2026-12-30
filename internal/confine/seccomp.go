package confine

import (
	"fmt"
	"runtime"
	"slices"
	"syscall"
	"unsafe"
)

// Results of a filter, from linux/seccomp.h.
const (
	filterAllow = 0x7fff0000
	filterKill  = 0x80000000
	filterError = 0x00050000

	setFilter  = 1
	logRefused = 1 << 1
)

// sysSeccomp can also ask for a log, which prctl cannot.
const sysSeccomp = 317

// Offsets in struct seccomp_data.
const (
	callNumber       = 0
	callArchitecture = 4
)

func load(offset uint32) syscall.SockFilter {
	return syscall.SockFilter{Code: syscall.BPF_LD | syscall.BPF_W | syscall.BPF_ABS, K: offset}
}

func result(value uint32) syscall.SockFilter {
	return syscall.SockFilter{Code: syscall.BPF_RET | syscall.BPF_K, K: value}
}

// keepBits clears all other bits of the loaded value.
func keepBits(bits uint32) syscall.SockFilter {
	return syscall.SockFilter{Code: syscall.BPF_ALU | syscall.BPF_AND | syscall.BPF_K, K: bits}
}

// skipIf jumps over the next instructions if the comparison holds.
func skipIf(comparison uint16, value uint32, count int) syscall.SockFilter {
	return syscall.SockFilter{Code: syscall.BPF_JMP | comparison | syscall.BPF_K, Jt: uint8(count), K: value}
}

// skipUnless jumps over the next instructions if the comparison does not hold.
func skipUnless(comparison uint16, value uint32, count int) syscall.SockFilter {
	return syscall.SockFilter{Code: syscall.BPF_JMP | comparison | syscall.BPF_K, Jf: uint8(count), K: value}
}

// callFilter returns the program that the kernel runs before a system call. It remembers which calls always pass.
func (s Spec) callFilter() []syscall.SockFilter {
	sockets, requests := s.socketFilter(), s.requestFilter()
	filter := []syscall.SockFilter{
		load(callArchitecture), skipIf(syscall.BPF_JEQ, auditArchitecture, 1), result(filterKill),
		load(callNumber), skipIf(syscall.BPF_JEQ, syscall.SYS_SOCKET, 1), skipUnless(syscall.BPF_JEQ, syscall.SYS_SOCKETPAIR, len(sockets)),
	}
	filter = append(filter, sockets...)
	filter = append(filter, skipUnless(syscall.BPF_JEQ, syscall.SYS_IOCTL, len(requests)))
	filter = append(filter, requests...)
	for _, call := range s.calls() {
		filter = append(filter, skipUnless(syscall.BPF_JEQ, call, 1), result(filterAllow))
	}
	// Programs know this answer from older kernels, and then do without the call.
	return append(filter, result(filterError|uint32(syscall.ENOSYS)))
}

func (s Spec) calls() []uint32 {
	if s.IsolatesParts {
		return slices.Concat(allowedCalls, partCalls)
	}
	return allowedCalls
}

// filterSystemCalls lets the kernel log what it refuses, so that a program that fails tells why.
func (s Spec) filterSystemCalls() error {
	filter := s.callFilter()
	program := syscall.SockFprog{Len: uint16(len(filter)), Filter: &filter[0]}
	_, _, code := syscall.RawSyscall(sysSeccomp, setFilter, logRefused, uintptr(unsafe.Pointer(&program)))
	runtime.KeepAlive(filter)
	if code != 0 {
		return fmt.Errorf("filter system calls: %w", code)
	}
	return nil
}
