package applications

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"

	"github.com/jmeekerdev/calypso/internal/confine"
	"github.com/jmeekerdev/calypso/internal/layout"
	"github.com/jmeekerdev/calypso/internal/policy"
)

// userSockets names the sockets of the user that the application may use. Paths would be too long for names.
func userSockets(p policy.Application) map[string]string {
	named := map[string]string{}
	for i, path := range p.Sockets {
		named["user-"+strconv.Itoa(i)] = path
	}
	return named
}

// reachable returns the paths of those on which somebody listens, by their names.
func reachable(p policy.Application, at places) map[string]string {
	named := userSockets(p)
	for name := range named {
		if !slices.Contains(at.accepted, name) {
			delete(named, name)
		}
	}
	return named
}

func showUserSockets(p policy.Application, at places) (shown []confine.Shown) {
	for name, path := range reachable(p, at) {
		shown = append(shown, confine.Shown{Source: at.sockets.path(name), Target: filepath.Join(layout.ApplicationSockets, path)})
	}
	return shown
}

// linkUserSockets lets the application find them where its user does.
func linkUserSockets(p policy.Application, at places) error {
	var err error
	for _, path := range reachable(p, at) {
		err = errors.Join(err, link(at.runtime, path, filepath.Join(layout.ApplicationSockets, path)))
	}
	return err
}

// link must not follow links out of the directory, which belongs to the application, and may be in use by another copy of it.
func link(dir, path, target string) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	if existing, err := root.Readlink(path); err == nil && existing == target {
		return nil
	}
	return errors.Join(root.MkdirAll(filepath.Dir(path), 0o755), root.RemoveAll(path), root.Symlink(target, path))
}
