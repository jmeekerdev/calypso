package applications

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/jmeekerdev/calypso/internal/accounts"
	"github.com/jmeekerdev/calypso/internal/application"
	"github.com/jmeekerdev/calypso/internal/policy"
)

// withFolders adds the folders of the configuration to the remembered files, because they are lent in the same way.
func withFolders(remembered []string, user accounts.User, p policy.Application) []string {
	return withRecent(remembered, folders(user, p), len(remembered)+len(p.Folders))
}

func folders(user accounts.User, p policy.Application) (paths []string) {
	for _, folder := range p.Folders {
		paths = append(paths, filepath.Join(user.Home, folder))
	}
	return paths
}

// linkFolders lets the application find the folders that it has in its own home, too.
func linkFolders(home string, user accounts.User, p policy.Application, lent []string) error {
	var err error
	for i, path := range folders(user, p) {
		if slices.Contains(lent, path) {
			err = errors.Join(err, linkFolder(home, p.Folders[i], application.Inside(path)))
		}
	}
	return err
}

// linkFolder replaces an empty folder, but not one in which the application has something. It never follows links out of the home.
func linkFolder(home, folder, target string) error {
	root, err := os.OpenRoot(home)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	if existing, err := root.Readlink(folder); err == nil && existing == target {
		return nil
	}
	if err := root.Remove(folder); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return errors.Join(root.MkdirAll(filepath.Dir(folder), 0o755), root.Symlink(target, folder))
}
