// Package runtimedir creates directories in memory for files that matter only while a program runs.
package runtimedir

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"syscall"

	"github.com/jmeekerdev/calypso/internal/layout"
)

// size bounds how much memory one account can fill with files.
const size = "10%"

// Path is where programs of an account expect the directory.
func Path(uid uint32) string {
	return filepath.Join(layout.UsersDir, strconv.FormatUint(uint64(uid), 10))
}

// Create mounts memory that only one account can use, if that has not been done yet.
func Create(path string, uid, gid uint32) error {
	if _, err := os.Stat(path); err == nil {
		return nil
	}
	if err := os.MkdirAll(path, 0o755); err != nil {
		return err
	}
	options := fmt.Sprintf("mode=0700,uid=%d,gid=%d,size=%s", uid, gid, size)
	if err := syscall.Mount("tmpfs", path, "tmpfs", syscall.MS_NOSUID|syscall.MS_NODEV, options); err != nil {
		return errors.Join(fmt.Errorf("mount %s: %w", path, err), os.Remove(path))
	}
	return nil
}
