package confine

import (
	"fmt"
	"syscall"
	"unsafe"

	"github.com/jmeekerdev/calypso/internal/policy"
)

// Options of prctl, from linux/prctl.h.
const (
	prDropBounding   = 24
	prSetNoNewPrivs  = 38
	prAmbient        = 47
	prAmbientRaise   = 2
	capabilityFormat = 0x20080522
)

// Capabilities, from linux/capability.h.
const (
	capNetBindService = 10
	capSysChroot      = 18
	capSysAdmin       = 21
	lastCapability    = 63
)

func (s Spec) capabilities() uint64 {
	var allowed uint64
	if s.Server {
		allowed |= 1 << capNetBindService // For ports below 1024.
	}
	return allowed
}

// restrict gives up every right that the program does not have. All of it applies to this thread only.
func (s Spec) restrict() error {
	// Only root can do this, so it comes before the change of user.
	if err := dropBounding(s.capabilities()); err != nil {
		return err
	}
	if err := s.changeUser(); err != nil {
		return err
	}
	return s.limit()
}

func (s Spec) limit() error {
	if err := setCapabilities(s.capabilities()); err != nil {
		return err
	}
	if err := prctl("forbid new privileges", prSetNoNewPrivs, 1, 0); err != nil {
		return err
	}
	if err := s.landlock(); err != nil {
		return err
	}
	return s.filterSystemCalls()
}

func dropBounding(allowed uint64) error {
	for capability := range uintptr(lastCapability + 1) {
		if allowed&(1<<capability) != 0 {
			continue
		}
		// The kernel does not know the highest numbers.
		if _, _, code := syscall.RawSyscall(syscall.SYS_PRCTL, prDropBounding, capability, 0); code != 0 && code != syscall.EINVAL {
			return fmt.Errorf("drop capability %d: %w", capability, code)
		}
	}
	return nil
}

// changeUser avoids the functions of the syscall package, which change all threads and not only this one.
func (s Spec) changeUser() error {
	if err := prctl("keep capabilities", syscall.PR_SET_KEEPCAPS, 1, 0); err != nil {
		return err
	}
	groups := []uint32{policy.ApplicationGroup}
	if _, _, code := syscall.RawSyscall(syscall.SYS_SETGROUPS, uintptr(len(groups)), uintptr(unsafe.Pointer(&groups[0])), 0); code != 0 {
		return fmt.Errorf("set groups: %w", code)
	}
	gid, uid := uintptr(s.GID), uintptr(s.UID)
	if _, _, code := syscall.RawSyscall(syscall.SYS_SETRESGID, gid, gid, gid); code != 0 {
		return fmt.Errorf("set group: %w", code)
	}
	if _, _, code := syscall.RawSyscall(syscall.SYS_SETRESUID, uid, uid, uid); code != 0 {
		return fmt.Errorf("set user: %w", code)
	}
	return nil
}

// capabilitySet matches struct __user_cap_data_struct.
type capabilitySet struct{ effective, permitted, inheritable uint32 }

// setCapabilities also passes them on to the program, whose user would otherwise lose them.
func setCapabilities(allowed uint64) error {
	header := struct {
		version uint32
		pid     int32
	}{version: capabilityFormat}
	var sets [2]capabilitySet
	for i := range sets {
		part := uint32(allowed >> (32 * i))
		sets[i] = capabilitySet{effective: part, permitted: part, inheritable: part}
	}
	_, _, code := syscall.RawSyscall(syscall.SYS_CAPSET, uintptr(unsafe.Pointer(&header)), uintptr(unsafe.Pointer(&sets)), 0)
	if code != 0 {
		return fmt.Errorf("set capabilities: %w", code)
	}
	for capability := range uintptr(lastCapability + 1) {
		if allowed&(1<<capability) == 0 {
			continue
		}
		if err := prctl("pass on capabilities", prAmbient, prAmbientRaise, capability); err != nil {
			return err
		}
	}
	return nil
}

func prctl(purpose string, option, first, second uintptr) error {
	if _, _, code := syscall.RawSyscall6(syscall.SYS_PRCTL, option, first, second, 0, 0, 0); code != 0 {
		return fmt.Errorf("%s: %w", purpose, code)
	}
	return nil
}
