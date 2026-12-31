package confine

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"

	"github.com/jmeekerdev/calypso/internal/layout"
	"github.com/jmeekerdev/calypso/internal/mounts"
)

// sharedDevices are harmless and expected by many programs.
var sharedDevices = []string{"null", "zero", "full", "random", "urandom", "tty"}

var deviceLinks = map[string]string{
	"fd": "/proc/self/fd", "stdin": "/proc/self/fd/0", "stdout": "/proc/self/fd/1", "stderr": "/proc/self/fd/2", "ptmx": "pts/ptmx",
}

// systemDirectories have programs, and no data or settings of anybody. Which of them exist depends on the distribution.
var systemDirectories = []string{"/bin", "/lib", "/lib32", "/lib64", "/sbin", "/usr"}

// driverLinks are how programs on NixOS find the drivers of the graphics card.
var driverLinks = []string{"/run/opengl-driver", "/run/opengl-driver-32"}

// enterView replaces the root with one that has the system's files, but no data and devices of others.
func (s Spec) enterView() error {
	if err := syscall.Mount("", "/", "", syscall.MS_REC|syscall.MS_PRIVATE, ""); err != nil {
		return fmt.Errorf("separate mounts: %w", err)
	}
	// Until then, the program's control group would be visible as part of all others.
	if err := syscall.Unshare(syscall.CLONE_NEWCGROUP); err != nil {
		return fmt.Errorf("separate control groups: %w", err)
	}
	root := layout.NextRoot
	for _, step := range []func(string) error{
		s.showSystem, s.showStore, s.showSettings, s.mountKernelFiles, mountDevices, mountEmpty, s.showGraphics, s.show, s.showLent, protectData, s.storeFiles,
		mounts.ProtectPrograms,
	} {
		if err := step(root); err != nil {
			return err
		}
	}
	return mounts.Pivot(root)
}

// showSystem starts with nothing, so that whatever else a machine has stays hidden.
func (s Spec) showSystem(root string) error {
	if err := mounts.At("tmpfs", root, "tmpfs", syscall.MS_NOSUID|syscall.MS_NODEV, "mode=0755,size=1m"); err != nil {
		return err
	}
	for _, path := range systemDirectories {
		if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
			continue
		}
		if path == sharedDir && len(s.Packages) > 0 {
			continue
		}
		if err := showProtected(path, root+path); err != nil {
			return err
		}
	}
	if len(s.Packages) > 0 {
		return s.showPackages(root)
	}
	return nil
}

// showProtected shows a file, directory or link at a place that does not exist yet, and nobody can write there.
func showProtected(source, target string) error {
	information, err := os.Lstat(source)
	if err != nil {
		return err
	}
	switch {
	case information.Mode().Type() == os.ModeSymlink:
		return copyLink(source, target)
	case information.IsDir():
		err = os.MkdirAll(target, 0o755)
	default:
		err = os.WriteFile(target, nil, 0o600)
	}
	return errors.Join(err, mounts.Bind(source, target), mounts.ProtectPrograms(target))
}

func copyLink(path, copied string) error {
	target, err := os.Readlink(path)
	if err != nil {
		return err
	}
	return os.Symlink(target, copied)
}

func mountDevices(root string) error {
	dev := root + "/dev"
	if err := mounts.At("tmpfs", dev, "tmpfs", syscall.MS_NOSUID|syscall.MS_NOEXEC, "mode=0755,size=64k"); err != nil {
		return err
	}
	for _, name := range sharedDevices {
		path := filepath.Join(dev, name)
		if err := errors.Join(os.WriteFile(path, nil, 0o600), mounts.Bind("/dev/"+name, path)); err != nil {
			return err
		}
	}
	for name, target := range deviceLinks {
		if err := os.Symlink(target, filepath.Join(dev, name)); err != nil {
			return err
		}
	}
	return errors.Join(
		mounts.At("devpts", dev+"/pts", "devpts", syscall.MS_NOSUID|syscall.MS_NOEXEC, "newinstance,mode=0620,ptmxmode=0666"),
		mounts.At("tmpfs", dev+"/shm", "tmpfs", mounts.Restricted, "mode=1777"),
	)
}

// mountEmpty hides all data. What the program may see of it is added later.
func mountEmpty(root string) error {
	return errors.Join(
		mounts.At("tmpfs", root+"/run", "tmpfs", mounts.Restricted, "mode=0755"),
		mounts.At("tmpfs", root+"/tmp", "tmpfs", syscall.MS_NOSUID|syscall.MS_NODEV, "mode=1777"),
		mounts.At("tmpfs", root+"/var", "tmpfs", mounts.Restricted, "mode=0755"),
		mounts.At("tmpfs", root+"/home", "tmpfs", mounts.Restricted, "mode=0755"),
		mounts.At("tmpfs", root+"/root", "tmpfs", mounts.Restricted, "mode=0700"),
	)
}

// protectData makes writing anywhere else an error, because such data would be lost.
func protectData(root string) error {
	return errors.Join(mounts.Protect(root+"/var"), mounts.Protect(root+"/home"), mounts.Protect(root+"/root"))
}
