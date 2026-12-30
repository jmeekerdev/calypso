package confine

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/jmeekerdev/calypso/internal/mounts"
)

// processors tells how many there are and what they share. Programs choose their number of threads by it.
const processors = "/sys/devices/system/cpu"

// kernelFacts are what programs may read in /proc besides processes. The rest identifies the machine or helps to attack it.
var kernelFacts = []string{"cpuinfo", "filesystems", "loadavg", "meminfo", "mounts", "net", "self", "stat", "thread-self", "uptime", "version"}

// kernelSettings are the same for /proc/sys.
var kernelSettings = []string{
	"crypto/fips_enabled", "fs/inotify/max_user_instances", "fs/inotify/max_user_watches", "kernel/cap_last_cap", "kernel/ngroups_max",
	"kernel/osrelease", "kernel/overflowgid", "kernel/overflowuid", "kernel/pid_max", "kernel/random/uuid", "vm/max_map_count", "vm/overcommit_memory",
}

func (s Spec) mountKernelFiles(root string) error {
	proc, sys := root+"/proc", root+"/sys"
	if err := errors.Join(
		mounts.At("proc", proc, "proc", mounts.Restricted, "hidepid=invisible"),
		mounts.At("tmpfs", sys, "tmpfs", mounts.Restricted, "mode=0755,size=64k"),
	); err != nil {
		return err
	}
	if err := errors.Join(hideMachine(root, proc), showKernelSettings(proc)); err != nil {
		return err
	}
	if err := showProtected(processors, root+processors); err != nil {
		return err
	}
	if s.Graphics {
		if err := showGraphicsCards(root); err != nil {
			return err
		}
	}
	if !s.IsolatesParts {
		// Otherwise, a program needs to write about its own processes to set up namespaces for its parts.
		if err := mounts.Protect(proc); err != nil {
			return err
		}
	}
	return mounts.Protect(sys)
}

// isProcess tells whether a name in /proc is the number of a process.
func isProcess(name string) bool { return strings.Trim(name, "0123456789") == "" }

// hideMachine covers whatever is not listed, so that nothing which a new kernel adds is visible.
func hideMachine(root, proc string) error {
	entries, err := os.ReadDir(proc)
	if err != nil {
		return err
	}
	empty := root + "/empty"
	if err := os.WriteFile(empty, nil, 0o444); err != nil {
		return err
	}
	for _, entry := range entries {
		if isProcess(entry.Name()) || slices.Contains(kernelFacts, entry.Name()) {
			continue
		}
		if err := cover(filepath.Join(proc, entry.Name()), entry, empty); err != nil {
			return err
		}
	}
	return os.Remove(empty)
}

func cover(path string, entry os.DirEntry, empty string) error {
	if entry.IsDir() {
		return mounts.At("tmpfs", path, "tmpfs", mounts.Restricted, "mode=0755,size=64k")
	}
	if entry.Type() == os.ModeSymlink {
		return nil // It leads to something else that is visible, or nowhere.
	}
	return errors.Join(mounts.Bind(empty, path), mounts.Protect(path))
}

func showKernelSettings(proc string) error {
	for _, name := range kernelSettings {
		if err := showData("/proc/sys/"+name, filepath.Join(proc, "sys", name)); err != nil {
			return err
		}
	}
	return protectCovers(proc)
}

// protectCovers makes the empty directories read-only, too.
func protectCovers(proc string) error {
	entries, err := os.ReadDir(proc)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() && !isProcess(entry.Name()) {
			if err := mounts.Protect(filepath.Join(proc, entry.Name())); err != nil {
				return err
			}
		}
	}
	return nil
}

// showData shows a file or link at a new place. A kernel without it is fine.
func showData(source, target string) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	if err := showProtected(source, target); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// cardFacts are by what drivers recognize a graphics card. Next to them are serial numbers and what is known about screens.
var cardFacts = []string{"uevent", "vendor", "device", "subsystem_vendor", "subsystem_device", "revision", "config", "subsystem"}

// showGraphicsCards tells about those devices that showGraphics adds.
func showGraphicsCards(root string) error {
	devices, err := filepath.Glob("/sys/class/drm/renderD*")
	if err != nil {
		return err
	}
	for _, device := range devices {
		if err := showGraphicsCard(root, device); err != nil {
			return fmt.Errorf("tell about the graphics card: %w", err)
		}
	}
	return nil
}

func showGraphicsCard(root, device string) error {
	node, err := filepath.EvalSymlinks(device)
	if err != nil {
		return err
	}
	card, err := filepath.EvalSymlinks(node + "/device")
	if err != nil {
		return err
	}
	number, err := os.ReadFile(node + "/dev")
	if err != nil {
		return err
	}
	link := root + "/sys/dev/char/" + strings.TrimSpace(string(number))
	if err := errors.Join(
		showData(node+"/uevent", root+node+"/uevent"), showData(node+"/device", root+node+"/device"),
		os.MkdirAll(filepath.Dir(link), 0o755), os.Symlink(node, link),
	); err != nil {
		return err
	}
	places := []string{card}
	if strings.HasPrefix(filepath.Base(card), "virtio") {
		places = append(places, filepath.Dir(card)) // In a virtual machine, that is the card for drivers.
	}
	for _, place := range places {
		for _, name := range cardFacts {
			if err := showData(filepath.Join(place, name), root+filepath.Join(place, name)); err != nil {
				return err
			}
		}
	}
	return nil
}
