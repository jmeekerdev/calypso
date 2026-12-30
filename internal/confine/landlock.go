package confine

import (
	"fmt"
	"syscall"
	"unsafe"
)

// Landlock's interface, from linux/landlock.h. All architectures use the same system call numbers.
const (
	sysLandlockCreate   = 444
	sysLandlockAddRule  = 445
	sysLandlockRestrict = 446

	bindTCP    = 1 << 0
	connectTCP = 1 << 1
	bindUDP    = 1 << 2

	scopeAbstractSockets = 1 << 0
	scopeSignals         = 1 << 1

	permissionNamespaces   = 1 << 0
	permissionCapabilities = 1 << 1

	ruleNetworkPort = 2
	ruleNamespace   = 3
	ruleCapability  = 4
)

// partNamespaces are what browsers use to isolate web pages. Without one for mounts, files stay as they are.
const partNamespaces = syscall.CLONE_NEWUSER | syscall.CLONE_NEWPID | syscall.CLONE_NEWNET | syscall.CLONE_NEWIPC

// ruleset matches struct landlock_ruleset_attr. Whatever it handles is denied unless a rule allows it.
type ruleset struct {
	files, network, scoped                uint64
	quietFiles, quietNetwork, quietScoped uint64
	permissions                           uint64
}

// rule allows something. The kernel reads as much of the values as belongs to the kind.
type rule struct {
	kind   uintptr
	values [3]uint64
}

// rules forbid new namespaces, and signals and abstract sockets of other programs.
func (s Spec) rules() (ruleset, []rule) {
	set := ruleset{scoped: scopeAbstractSockets | scopeSignals, permissions: permissionNamespaces}
	var allowed []rule
	if s.IsolatesParts {
		// Inside a new namespace a program has all capabilities, most of which only help to attack the kernel.
		set.permissions |= permissionCapabilities
		allowed = append(allowed, rule{ruleNamespace, [3]uint64{permissionNamespaces, partNamespaces}},
			rule{ruleCapability, [3]uint64{permissionCapabilities, s.capabilities() | 1<<capSysAdmin | 1<<capSysChroot}})
	}
	switch {
	case s.Client && !s.Server:
		set.network = bindTCP | bindUDP
		// A client's own port is chosen by the kernel, which port 0 stands for.
		allowed = append(allowed, rule{ruleNetworkPort, [3]uint64{bindUDP, 0}})
	case s.Server && !s.Client:
		// UDP servers need to send replies, which cannot be told from other datagrams.
		set.network = connectTCP
	}
	return set, allowed
}

func (s Spec) landlock() error {
	set, allowed := s.rules()
	fd, _, code := syscall.RawSyscall(sysLandlockCreate, uintptr(unsafe.Pointer(&set)), unsafe.Sizeof(set), 0)
	if code != 0 {
		return fmt.Errorf("create access rules: %w", code)
	}
	defer func() { _ = syscall.Close(int(fd)) }()
	for _, rule := range allowed {
		if _, _, code := syscall.RawSyscall6(sysLandlockAddRule, fd, rule.kind, uintptr(unsafe.Pointer(&rule.values)), 0, 0, 0); code != 0 {
			return fmt.Errorf("add access rule: %w", code)
		}
	}
	if _, _, code := syscall.RawSyscall(sysLandlockRestrict, fd, 0, 0); code != 0 {
		return fmt.Errorf("apply access rules: %w", code)
	}
	return nil
}
