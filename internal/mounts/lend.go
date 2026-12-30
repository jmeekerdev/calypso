package mounts

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

// From linux/mount.h and linux/fcntl.h. All architectures use the same numbers.
const (
	sysMountSetattr   = 442
	emptyPath         = 0x1000 // AT_EMPTY_PATH
	attributeReadOnly = 0x1
	attributeNoSUID   = 0x2
	attributeNoDev    = 0x4
	attributeOwners   = 0x100000 // MOUNT_ATTR_IDMAP
	privateMount      = syscall.MS_PRIVATE
	currentDirectory  = -100 // AT_FDCWD
)

// attributes matches struct mount_attr.
type attributes struct{ set, clear, propagation, owners uint64 }

// Lent is a file or directory that is about to appear in another view.
type Lent struct {
	Mount     Detached
	Directory bool
}

// Lend copies the mounts of open files, each without anything next to it. The files come from a process with the view in the namespace.
// The owners are a user namespace that says who has the files in the copy. There is either a copy or an error for each file.
func Lend(namespace, owners *os.File, files []*os.File) (copies []Lent, problems []error) {
	copies, problems = make([]Lent, len(files)), make([]error, len(files))
	err := Within(namespace, func() error {
		for i, file := range files {
			copies[i], problems[i] = lend(owners, file)
		}
		return nil
	})
	if err != nil {
		for i := range problems {
			problems[i] = err
		}
	}
	return copies, problems
}

func lend(owners, file *os.File) (Lent, error) {
	information, err := file.Stat()
	if err != nil {
		return Lent{}, err
	}
	if !information.IsDir() && !information.Mode().IsRegular() {
		return Lent{}, errors.New("this is neither a file nor a directory")
	}
	copied, err := clone(file)
	if err != nil {
		return Lent{}, err
	}
	a := attributes{set: attributeOwners | attributeNoSUID | attributeNoDev, propagation: privateMount, owners: uint64(owners.Fd())}
	if err := copied.change(a); err != nil {
		return Lent{}, errors.Join(fmt.Errorf("its filesystem cannot show it with another owner: %w", err), copied.Close())
	}
	return Lent{Mount: copied, Directory: information.IsDir()}, nil
}

// Received returns a copy that came as an open file from another process.
func Received(file *os.File) Detached { return Detached{file: file} }

// File is how another process can receive the copy.
func (d Detached) File() *os.File { return d.file }

// Protect makes the copy read-only. Whoever has the original can still change it.
func (d Detached) Protect() error { return d.change(attributes{set: attributeReadOnly}) }

// Within runs a function that sees another view.
func Within(namespace *os.File, work func() error) error {
	return apart(func() error {
		if err := Enter(namespace); err != nil {
			return fmt.Errorf("enter the view: %w", err)
		}
		return work()
	})
}

// Show makes the copy visible at a path in a directory of its own. If another file is there already, it takes its place.
func (l Lent) Show(path string) error {
	present, err := os.Stat(path)
	switch {
	case err == nil && l.is(present):
		return nil
	case err == nil:
		// Programs keep what they have open of it.
		if err := syscall.Unmount(path, syscall.MNT_DETACH); err != nil && err != syscall.EINVAL {
			return fmt.Errorf("take away %s: %w", path, err)
		}
		if err := os.Remove(path); err != nil {
			return err
		}
	case !errors.Is(err, os.ErrNotExist):
		return err
	}
	if err := l.createTarget(path); err != nil {
		return err
	}
	return l.Mount.attach(path)
}

// Cover puts the copy on top of what is at a path. It creates nothing, and does not follow a link there.
func (l Lent) Cover(path string) error { return l.Mount.attach(path) }

func (l Lent) createTarget(path string) error {
	if l.Directory {
		return os.MkdirAll(path, 0o755)
	}
	return errors.Join(os.MkdirAll(filepath.Dir(path), 0o755), os.WriteFile(path, nil, 0o600))
}

func (l Lent) is(present os.FileInfo) bool {
	own, err := l.Mount.file.Stat()
	return err == nil && os.SameFile(own, present)
}
