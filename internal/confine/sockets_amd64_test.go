package confine

import (
	"fmt"
	"strings"
	"syscall"
	"testing"
	"unsafe"
)

type socketAttempt struct{ call, family, kind, protocol uintptr }

const (
	callSocket = 41
	callPair   = 53
)

// usualSockets are what programs need, as numbers so that they do not depend on the filter's own list.
var usualSockets = map[string]socketAttempt{
	"local stream":       {callSocket, 1, 1, 0},
	"local datagram":     {callSocket, 1, 2, 0},
	"local packets":      {callSocket, 1, 5, 0},
	"local pair":         {callPair, 1, 1, 0},
	"local with flags":   {callSocket, 1, 1 | syscall.SOCK_CLOEXEC | syscall.SOCK_NONBLOCK, 0},
	"tcp":                {callSocket, 2, 1, 0},
	"tcp by number":      {callSocket, 2, 1, 6},
	"udp":                {callSocket, 2, 2, 0},
	"udp by number":      {callSocket, 2, 2, 17},
	"tcp over ipv6":      {callSocket, 10, 1, 6},
	"udp over ipv6":      {callSocket, 10, 2, 17},
	"tcp with high bits": {callSocket, 1<<32 | 2, 1, 0},
}

// routeSockets tell programs the addresses of the machine and when they change.
var routeSockets = map[string]socketAttempt{
	"routes":          {callSocket, 16, 3, 0},
	"routes datagram": {callSocket, 16, 2, 0},
}

// Requests that every program may make.
const (
	fionread = 0x541b
	tcgets   = 0x5401
)

// interfaceRequests are about the interface lo, which every network has.
var interfaceRequests = map[string]uintptr{
	"names": 0x8912, "hardware address": 0x8927, "index": 0x8933, "address": 0x8915, "hardware address with high bits": 1<<32 | 0x8927,
}

// ask sends a request about the interface lo to a new socket.
func ask(request uintptr) syscall.Errno {
	socket, err := syscall.Socket(syscall.AF_INET, syscall.SOCK_DGRAM, 0)
	if err != nil {
		return syscall.EPERM
	}
	defer func() { _ = syscall.Close(socket) }()
	argument := [40]byte{'l', 'o'}
	_, _, code := syscall.Syscall(syscall.SYS_IOCTL, uintptr(socket), request, uintptr(unsafe.Pointer(&argument)))
	return code
}

var forbiddenSockets = map[string]socketAttempt{
	"unspecified":        {callSocket, 0, 1, 0},
	"amateur radio":      {callSocket, 3, 5, 0},
	"kernel keys":        {callSocket, 15, 3, 2},
	"packet":             {callSocket, 17, 3, 0x300},
	"rds":                {callSocket, 21, 5, 0},
	"can":                {callSocket, 29, 3, 1},
	"tipc":               {callSocket, 30, 1, 0},
	"tipc pair":          {callPair, 30, 1, 0},
	"bluetooth":          {callSocket, 31, 3, 1},
	"rxrpc":              {callSocket, 33, 2, 2},
	"kernel crypto":      {callSocket, 38, 5, 0},
	"nfc":                {callSocket, 39, 5, 1},
	"virtual machine":    {callSocket, 40, 1, 0},
	"kcm":                {callSocket, 41, 2, 0},
	"smc":                {callSocket, 43, 1, 0},
	"xdp":                {callSocket, 44, 3, 0},
	"unknown family":     {callSocket, 99, 1, 0},
	"connections":        {callSocket, 16, 3, 4},
	"firewall":           {callSocket, 16, 3, 12},
	"device events":      {callSocket, 16, 3, 15},
	"generic netlink":    {callSocket, 16, 3, 16},
	"netlink crypto":     {callSocket, 16, 3, 21},
	"raw":                {callSocket, 2, 3, 1},
	"ping":               {callSocket, 2, 2, 1},
	"ping over ipv6":     {callSocket, 10, 2, 58},
	"old packet":         {callSocket, 2, 10, 0x300},
	"sctp":               {callSocket, 2, 1, 132},
	"sctp as default":    {callSocket, 2, 5, 0},
	"l2tp":               {callSocket, 2, 2, 115},
	"smc over ipv4":      {callSocket, 2, 1, 256},
	"multipath":          {callSocket, 2, 1, 262},
	"multipath and ipv6": {callSocket, 10, 1, 262},
}

// probeSockets reports whether the filter let each socket through, even if the kernel lacks that kind.
func probeSockets() {
	for name, request := range map[string]uintptr{"harmless": fionread, "terminal": tcgets} {
		fmt.Printf("request %s=%v\n", name, ask(request) != syscall.EPERM && ask(request) != syscall.ENOSYS)
	}
	for name, request := range interfaceRequests {
		fmt.Printf("request %s=%v\n", name, ask(request) != syscall.ENOTTY)
	}
	for _, sockets := range []map[string]socketAttempt{usualSockets, routeSockets, forbiddenSockets} {
		for name, s := range sockets {
			var pair [2]int32
			code := s.try(&pair)
			fmt.Printf("socket %s=%v\n", name, code != syscall.EPROTONOSUPPORT)
		}
	}
}

func TestOnlyOrdinarySocketsExist(t *testing.T) {
	for name, spec := range map[string]Spec{
		"offline": {},
		"client":  {Client: true},
		"server":  {Server: true},
		"aware":   {Client: true, Interfaces: true},
		"browser": {Client: true, Application: Application{IsolatesParts: true}},
	} {
		t.Run(name, func(t *testing.T) {
			output := run(t, spec)
			check := func(sockets map[string]socketAttempt, allowed bool) {
				for name := range sockets {
					if want := fmt.Sprintf("socket %s=%v\n", name, allowed); !strings.Contains(output, want) {
						t.Errorf("no %q", want)
					}
				}
			}
			check(usualSockets, true)
			check(routeSockets, spec.Interfaces)
			check(forbiddenSockets, false)
			for name := range interfaceRequests {
				if want := fmt.Sprintf("request %s=%v\n", name, spec.Interfaces); !strings.Contains(output, want) {
					t.Errorf("no %q", want)
				}
			}
			for _, want := range []string{"request harmless=true\n", "request terminal=true\n"} {
				if !strings.Contains(output, want) {
					t.Errorf("no %q", want)
				}
			}
		})
	}
}

func (s socketAttempt) try(pair *[2]int32) syscall.Errno {
	number, _, code := syscall.RawSyscall6(s.call, s.family, s.kind, s.protocol, uintptr(unsafe.Pointer(pair)), 0, 0)
	if code != 0 {
		return code
	}
	if s.call == callPair {
		_, _ = syscall.Close(int(pair[0])), syscall.Close(int(pair[1]))
		return 0
	}
	_ = syscall.Close(int(number))
	return 0
}
