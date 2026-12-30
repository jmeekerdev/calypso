// Package mounts changes what a process sees in its filesystem.
package mounts

import (
	"errors"
	"fmt"
	"os"
	"syscall"
)

// Restricted forbids everything that data does not need.
const Restricted = syscall.MS_NOSUID | syscall.MS_NODEV | syscall.MS_NOEXEC

// At mounts a filesystem and creates the directory for it if necessary.
func At(source, path, kind string, flags uintptr, options string) error {
	// Mount points inside the new root already exist and cannot be created.
	if err := os.MkdirAll(path, 0o755); err != nil {
		return err
	}
	if err := syscall.Mount(source, path, kind, flags, options); err != nil {
		return fmt.Errorf("mount %s: %w", path, err)
	}
	return nil
}

// Bind shows a file or directory at a second place that already exists.
func Bind(source, path string) error {
	if err := syscall.Mount(source, path, "", syscall.MS_BIND, ""); err != nil {
		return fmt.Errorf("show %s at %s: %w", source, path, err)
	}
	return nil
}

// Protect makes one mount of data read-only without affecting others of the same filesystem.
func Protect(path string) error { return remount(path, syscall.MS_RDONLY|Restricted) }

// ProtectPrograms is Protect for a mount with programs that must still run.
func ProtectPrograms(path string) error {
	return remount(path, syscall.MS_RDONLY|syscall.MS_NOSUID|syscall.MS_NODEV)
}

func remount(path string, flags uintptr) error {
	if err := syscall.Mount("", path, "", syscall.MS_REMOUNT|syscall.MS_BIND|flags, ""); err != nil {
		return fmt.Errorf("protect %s: %w", path, err)
	}
	return nil
}

// Pivot makes a mount the root of every process that uses the current one, and then lets go of the old root.
func Pivot(root string) error {
	if err := syscall.Chdir(root); err != nil {
		return err
	}
	if err := syscall.PivotRoot(".", "."); err != nil {
		return errors.Join(fmt.Errorf("change the root: %w", err), syscall.Chdir("/"))
	}
	// The old root is now on top of the new one, at the same place.
	if err := syscall.Unmount(".", syscall.MNT_DETACH); err != nil {
		return fmt.Errorf("detach the old root: %w", err)
	}
	return syscall.Chdir("/")
}
