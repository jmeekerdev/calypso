package confine

import (
	"runtime"
	"syscall"
	"unsafe"
)

// Results of a filter, from linux/seccomp.h.
const (
	filterAllow = 0x7fff0000
	filterKill  = 0x80000000
	filterError = 0x00050000
)

// Offsets in struct seccomp_data.
const (
	callNumber       = 0
	callArchitecture = 4
	thirdArgument    = 32
)

// multipathTCP is a protocol that Landlock does not check, so programs must use plain TCP instead.
const multipathTCP = 262

func load(offset uint32) syscall.SockFilter {
	return syscall.SockFilter{Code: syscall.BPF_LD | syscall.BPF_W | syscall.BPF_ABS, K: offset}
}

func result(value uint32) syscall.SockFilter {
	return syscall.SockFilter{Code: syscall.BPF_RET | syscall.BPF_K, K: value}
}

// skipIf jumps over the next instructions if the comparison holds.
func skipIf(comparison uint16, value uint32, count int) syscall.SockFilter {
	return syscall.SockFilter{Code: syscall.BPF_JMP | comparison | syscall.BPF_K, Jt: uint8(count), K: value}
}

// skipUnless jumps over the next instructions if the comparison does not hold.
func skipUnless(comparison uint16, value uint32, count int) syscall.SockFilter {
	return syscall.SockFilter{Code: syscall.BPF_JMP | comparison | syscall.BPF_K, Jf: uint8(count), K: value}
}

// callFilter returns the program that the kernel runs before every system call.
func callFilter() []syscall.SockFilter {
	filter := []syscall.SockFilter{
		load(callArchitecture), skipIf(syscall.BPF_JEQ, auditArchitecture, 1), result(filterKill),
		load(callNumber), skipUnless(syscall.BPF_JEQ, syscall.SYS_SOCKET, 4),
		load(thirdArgument), skipUnless(syscall.BPF_JEQ, multipathTCP, 1), result(filterError | uint32(syscall.EPROTONOSUPPORT)),
		load(callNumber),
	}
	filter = append(filter, skipIf(syscall.BPF_JGE, foreignCalls, len(deniedCalls)+1))
	for i, call := range deniedCalls {
		filter = append(filter, skipIf(syscall.BPF_JEQ, call, len(deniedCalls)-i))
	}
	return append(filter, result(filterAllow), result(filterError|uint32(syscall.EPERM)))
}

func filterSystemCalls() error {
	filter := callFilter()
	program := syscall.SockFprog{Len: uint16(len(filter)), Filter: &filter[0]}
	err := prctl("filter system calls", prSetSeccomp, seccompFilter, uintptr(unsafe.Pointer(&program)))
	runtime.KeepAlive(filter)
	return err
}
