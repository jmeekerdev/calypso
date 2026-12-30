package confine

import "syscall"

// Offsets of the arguments of socket and socketpair in struct seccomp_data.
const (
	firstArgument  = 16
	secondArgument = 24
	thirdArgument  = 32
)

// Requests of ioctl about network cards, from linux/sockios.h and linux/wireless.h. Those below are about single sockets.
const (
	firstInterfaceRequest = 0x8910
	lastInterfaceRequest  = 0x8bff
)

// socketTypes leaves out the flags that programs can add to the type, from linux/net.h.
const socketTypes = 0xf

type socketKind struct{ family, kind, protocol uint32 }

// allowedSockets leaves out every protocol that Landlock does not check, such as SCTP and Multipath TCP.
var allowedSockets = []socketKind{
	{syscall.AF_UNIX, syscall.SOCK_STREAM, 0},
	{syscall.AF_UNIX, syscall.SOCK_DGRAM, 0},
	{syscall.AF_UNIX, syscall.SOCK_SEQPACKET, 0},
	{syscall.AF_INET, syscall.SOCK_STREAM, 0},
	{syscall.AF_INET, syscall.SOCK_STREAM, syscall.IPPROTO_TCP},
	{syscall.AF_INET, syscall.SOCK_DGRAM, 0},
	{syscall.AF_INET, syscall.SOCK_DGRAM, syscall.IPPROTO_UDP},
	{syscall.AF_INET6, syscall.SOCK_STREAM, 0},
	{syscall.AF_INET6, syscall.SOCK_STREAM, syscall.IPPROTO_TCP},
	{syscall.AF_INET6, syscall.SOCK_DGRAM, 0},
	{syscall.AF_INET6, syscall.SOCK_DGRAM, syscall.IPPROTO_UDP},
}

// interfaceSockets tell programs the addresses of the machine, and when it changes networks.
var interfaceSockets = []socketKind{
	{syscall.AF_NETLINK, syscall.SOCK_RAW, syscall.NETLINK_ROUTE},
	{syscall.AF_NETLINK, syscall.SOCK_DGRAM, syscall.NETLINK_ROUTE},
}

func (s Spec) sockets() []socketKind {
	if s.Interfaces {
		return append(allowedSockets[:len(allowedSockets):len(allowedSockets)], interfaceSockets...)
	}
	return allowedSockets
}

// socketFilter decides about every new socket, and must run only for the calls that create them.
func (s Spec) socketFilter() []syscall.SockFilter {
	var filter []syscall.SockFilter
	for _, socket := range s.sockets() {
		filter = append(filter,
			load(firstArgument), skipUnless(syscall.BPF_JEQ, socket.family, 6),
			load(secondArgument), keepBits(socketTypes), skipUnless(syscall.BPF_JEQ, socket.kind, 3),
			load(thirdArgument), skipUnless(syscall.BPF_JEQ, socket.protocol, 1), result(filterAllow),
		)
	}
	// Kernels without a protocol answer like this, so programs try another one.
	return append(filter, result(filterError|uint32(syscall.EPROTONOSUPPORT)))
}

// requestFilter keeps ioctl from telling hardware addresses, also of access points. It must run only for that call.
func (s Spec) requestFilter() []syscall.SockFilter {
	if s.Interfaces {
		return []syscall.SockFilter{result(filterAllow)}
	}
	return []syscall.SockFilter{
		load(secondArgument),
		skipUnless(syscall.BPF_JGE, firstInterfaceRequest, 2), skipIf(syscall.BPF_JGT, lastInterfaceRequest, 1),
		result(filterError | uint32(syscall.ENOTTY)), result(filterAllow),
	}
}
