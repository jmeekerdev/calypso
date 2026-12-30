package mounts

import (
	"fmt"
	"os"
	"runtime"
	"syscall"
	"unsafe"
)

// System calls that are too new for the syscall package. All architectures use the same numbers.
const (
	sysOpenTree     = 428
	sysMoveMount    = 429
	openTreeClone   = 1
	moveMountByFile = 4
)

// Enter makes the calling thread see another view from now on. It can never go back, so it must be locked to its goroutine.
func Enter(namespace *os.File) error {
	if err := syscall.Unshare(syscall.CLONE_FS); err != nil {
		return err
	}
	if _, _, code := syscall.Syscall(sysSetns, namespace.Fd(), syscall.CLONE_NEWNS, 0); code != 0 {
		return code
	}
	return nil
}

// apart runs a function on a thread that nothing else uses, because it cannot leave the view it enters.
func apart(work func() error) error {
	result := make(chan error)
	go func() {
		runtime.LockOSThread() // The thread ends with the goroutine.
		result <- work()
	}()
	return <-result
}

// Detached is a copy of a mount that is not visible anywhere yet.
type Detached struct{ file *os.File }

// Close releases the copy. It stays mounted wherever it was attached.
func (d Detached) Close() error { return d.file.Close() }

func (d Detached) attach(path string) error {
	name, err := syscall.BytePtrFromString(path)
	if err != nil {
		return err
	}
	empty, directory := byte(0), currentDirectory
	_, _, code := syscall.Syscall6(sysMoveMount, d.file.Fd(), uintptr(unsafe.Pointer(&empty)),
		uintptr(directory), uintptr(unsafe.Pointer(name)), moveMountByFile, 0)
	if code != 0 {
		return fmt.Errorf("attach mount %s: %w", path, code)
	}
	return nil
}

func clone(file *os.File) (Detached, error) {
	empty := byte(0)
	fd, _, code := syscall.Syscall(sysOpenTree, file.Fd(), uintptr(unsafe.Pointer(&empty)), openTreeClone|emptyPath|syscall.O_CLOEXEC)
	if code != 0 {
		return Detached{}, fmt.Errorf("copy the mount of %s: %w", file.Name(), code)
	}
	return Detached{file: os.NewFile(fd, file.Name())}, nil
}

func (d Detached) change(a attributes) error {
	empty := byte(0)
	_, _, code := syscall.Syscall6(sysMountSetattr, d.file.Fd(), uintptr(unsafe.Pointer(&empty)), emptyPath, uintptr(unsafe.Pointer(&a)), unsafe.Sizeof(a), 0)
	if code != 0 {
		return fmt.Errorf("change the mount of %s: %w", d.file.Name(), code)
	}
	return nil
}
