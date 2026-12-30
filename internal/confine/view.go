package confine

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/jmeekerdev/calypso/internal/layout"
	"github.com/jmeekerdev/calypso/internal/mounts"
)

const cgroupPath = "/sys/fs/cgroup"

// sharedDevices are harmless and expected by many programs.
var sharedDevices = []string{"null", "zero", "full", "random", "urandom", "tty"}

var deviceLinks = map[string]string{
	"fd": "/proc/self/fd", "stdin": "/proc/self/fd/0", "stdout": "/proc/self/fd/1", "stderr": "/proc/self/fd/2", "ptmx": "pts/ptmx",
}

// systemDirectories have programs and settings, and no data of anybody. Which of them exist depends on the distribution.
var systemDirectories = []string{"/bin", "/etc", "/lib", "/lib32", "/lib64", "/nix/store", "/sbin", "/usr"}

// systemLinks are how NixOS finds its present programs and graphics drivers.
var systemLinks = []string{"/run/current-system", "/run/opengl-driver", "/run/opengl-driver-32"}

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
		showSystem, s.mountKernelFiles, mountDevices, s.showGraphics, mountEmpty, showSystemLinks, s.showResolver, s.show, s.showLent, protectData, s.storeFiles, s.finish,
	} {
		if err := step(root); err != nil {
			return err
		}
	}
	return mounts.Pivot(root)
}

// showSystem starts with nothing, so that whatever else a machine has stays hidden.
func showSystem(root string) error {
	if err := mounts.At("tmpfs", root, "tmpfs", syscall.MS_NOSUID|syscall.MS_NODEV, "mode=0755,size=1m"); err != nil {
		return err
	}
	for _, path := range systemDirectories {
		information, err := os.Lstat(path)
		switch {
		case errors.Is(err, os.ErrNotExist):
		case err != nil:
			return err
		case !information.IsDir():
			err = copyLink(path, root+path)
		default:
			err = errors.Join(os.MkdirAll(root+path, 0o755), mounts.Bind(path, root+path), mounts.ProtectPrograms(root+path))
		}
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

func showSystemLinks(root string) error {
	for _, path := range systemLinks {
		if err := copyLink(path, root+path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

func copyLink(path, copied string) error {
	target, err := os.Readlink(path)
	if err != nil {
		return err
	}
	return os.Symlink(target, copied)
}

// kernelControls are the parts of /proc that belong to the machine and not to a process.
var kernelControls = []string{"sys", "sysrq-trigger", "irq", "bus", "fs"}

func (s Spec) mountKernelFiles(root string) error {
	return errors.Join(
		mounts.At("proc", root+"/proc", "proc", mounts.Restricted, "hidepid=invisible"),
		mounts.At("sysfs", root+"/sys", "sysfs", mounts.Restricted, ""),
		mounts.At("cgroup2", root+cgroupPath, "cgroup2", mounts.Restricted, ""),
		s.protectProcesses(root+"/proc"), mounts.Protect(root+"/sys"), mounts.Protect(root+cgroupPath),
	)
}

// protectProcesses leaves processes writable if the program needs that to set up namespaces for its parts.
func (s Spec) protectProcesses(proc string) error {
	if !s.IsolatesParts {
		return mounts.Protect(proc)
	}
	for _, name := range kernelControls {
		path := filepath.Join(proc, name)
		if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err := errors.Join(mounts.Bind(path, path), mounts.Protect(path)); err != nil {
			return err
		}
	}
	return nil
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

// showResolver keeps the list of name servers visible if it is only a link into /run, which is hidden.
func (s Spec) showResolver(root string) error {
	target, err := filepath.EvalSymlinks(layout.ResolverFile)
	if !s.networked() || err != nil || !strings.HasPrefix(target, "/run/") {
		return nil // Without a list, programs ask the machine itself.
	}
	path := root + target
	return errors.Join(os.MkdirAll(filepath.Dir(path), 0o755), os.WriteFile(path, nil, 0o600), mounts.Bind(target, path), mounts.Protect(path))
}
