package network

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Facts has the connections, neighbors and network cards of the machine. The kernel shows the same files for each process.
const Facts = "/proc/net"

// HideFrom closes everything directly in a directory to a group. For everyone else, nothing changes.
func HideFrom(group uint32, directory string) error {
	entries, err := os.ReadDir(directory)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		// Kernel modules can add and remove files at any time.
		if err := hide(group, filepath.Join(directory, entry.Name())); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("hide the network from applications: %w", err)
		}
	}
	return nil
}

// hide relies on the kernel looking only at the rights of the group for its members, even if all others may do more.
func hide(group uint32, path string) error {
	information, err := os.Lstat(path)
	if err != nil {
		return err
	}
	mode := information.Mode().Perm()
	if mode&0o007 == 0 {
		return nil // Applications cannot read it anyway, but another group perhaps can.
	}
	// The group comes first, so that no other one loses its rights in between.
	return errors.Join(os.Lchown(path, -1, int(group)), os.Chmod(path, mode&^0o070))
}
