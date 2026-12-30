package applications

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/jmeekerdev/calypso/internal/accounts"
	"github.com/jmeekerdev/calypso/internal/application"
	"github.com/jmeekerdev/calypso/internal/policy"
)

// withFolders adds what the configuration names to the remembered files, because it is lent in the same way.
func withFolders(remembered []string, user accounts.User, p policy.Application) []string {
	configured := folders(user, p)
	return withRecent(remembered, configured, len(remembered)+len(configured))
}

// inHome returns what the configuration lends of the user's home.
func inHome(p policy.Application) []string { return slices.Concat(p.Folders, p.Readable) }

func folders(user accounts.User, p policy.Application) (paths []string) {
	for _, path := range inHome(p) {
		paths = append(paths, filepath.Join(user.Home, path))
	}
	return paths
}

// onlyReadable finds what the application may never change, in whatever way it gets it.
func onlyReadable(user accounts.User, p policy.Application, path string) bool {
	return slices.ContainsFunc(p.Readable, func(readable string) bool {
		return application.Contains(filepath.Join(user.Home, readable), path)
	})
}

// protect makes read-only what the application may not change.
func (l lent) protect(user accounts.User, p policy.Application) error {
	var err error
	for path, file := range l {
		if onlyReadable(user, p, path) {
			err = errors.Join(err, file.Mount.Protect())
		}
	}
	return err
}

// linkFolders lets the application find in its own home, too, what the configuration lends it.
func linkFolders(home string, user accounts.User, p policy.Application, lent []string) error {
	var err error
	paths := folders(user, p)
	for i, path := range inHome(p) {
		if slices.Contains(lent, paths[i]) {
			err = errors.Join(err, linkFolder(home, path, application.Inside(paths[i])))
		}
	}
	return err
}

// linkFolder replaces what is empty, but nothing in which the application has something. It never follows links out of the home.
func linkFolder(home, path, target string) error {
	root, err := os.OpenRoot(home)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	if existing, err := root.Readlink(path); err == nil && existing == target {
		return nil
	}
	if present, err := root.Lstat(path); err == nil && present.Mode().IsRegular() && present.Size() > 0 {
		return fmt.Errorf("the application has its own %s", path)
	}
	if err := root.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	owner, err := ownerOf(home)
	if err != nil {
		return err
	}
	return errors.Join(makeParents(root, path, int(owner)), root.Symlink(target, path))
}

// makeParents gives new folders to the application, which could not write in them otherwise.
func makeParents(root *os.Root, path string, owner int) error {
	parent := filepath.Dir(path)
	if parent == "." {
		return nil
	}
	if err := makeParents(root, parent, owner); err != nil {
		return err
	}
	if err := root.Mkdir(parent, 0o755); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return nil
		}
		return err
	}
	return root.Lchown(parent, owner, -1)
}
