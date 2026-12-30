package process

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const (
	cgroupMount          = "/sys/fs/cgroup"
	cgroupRemoveAttempts = 200
	cgroupRemoveInterval = 10 * time.Millisecond
	// daemonGroup is where systemd puts the daemon itself, next to the groups of the applications.
	daemonGroup = "daemon"
)

// Groups is the directory in which each program gets its own control group. systemd has left it to the daemon.
type Groups struct{ dir string }

// OwnGroups finds the directory from the group of the daemon.
func OwnGroups() (Groups, error) {
	data, err := os.ReadFile("/proc/self/cgroup")
	if err != nil {
		return Groups{}, err
	}
	parent, err := parentGroup(string(data))
	return Groups{filepath.Join(cgroupMount, parent)}, err
}

func parentGroup(membership string) (string, error) {
	path, found := strings.CutPrefix(strings.TrimSpace(membership), "0::")
	if parent, own := filepath.Split(path); found && own == daemonGroup && parent != "/" {
		return filepath.Clean(parent), nil
	}
	return "", fmt.Errorf("the control group %q is not one that systemd has left to the daemon", path)
}

func (g Groups) create(name string) (group, error) {
	created := group{filepath.Join(g.dir, name)}
	return created, os.Mkdir(created.dir, 0o755)
}

type group struct{ dir string }

func (g group) open() (*os.File, error) {
	return os.OpenFile(g.dir, os.O_RDONLY|syscall.O_DIRECTORY, 0)
}

// kill ends every process in the group, whatever they have forked or detached.
func (g group) kill() error {
	return os.WriteFile(filepath.Join(g.dir, "cgroup.kill"), []byte("1"), 0)
}

// remove deletes the group once its last process is gone, which happens shortly after a kill.
func (g group) remove() error {
	var err error
	for range cgroupRemoveAttempts {
		if err = os.Remove(g.dir); err == nil || errors.Is(err, os.ErrNotExist) {
			return nil
		}
		time.Sleep(cgroupRemoveInterval)
	}
	return fmt.Errorf("remove the control group: %w", err)
}
