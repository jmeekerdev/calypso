package applications

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/jmeekerdev/calypso/internal/accounts"
	"github.com/jmeekerdev/calypso/internal/application"
	"github.com/jmeekerdev/calypso/internal/confine"
	"github.com/jmeekerdev/calypso/internal/layout"
	"github.com/jmeekerdev/calypso/internal/policy"
	"github.com/jmeekerdev/calypso/internal/process"
)

// reserved belongs to the system, or has something else inside.
var reserved = []string{"/bin", "/boot", "/dev", "/etc", "/lib", "/lib32", "/lib64", "/nix", "/proc", "/root", "/run", "/sbin", "/sys", "/usr", layout.ApplicationHome}

// current returns the folder that the application gets because it is started there, or nothing without the permission.
func current(user accounts.User, p policy.Application, folder *application.Folder) (string, error) {
	if !p.Allows(policy.CurrentFolder) {
		return "", nil
	}
	if folder == nil {
		return "", errors.New("it needs a folder in which it is started")
	}
	if folder.Problem != "" {
		return "", fmt.Errorf("the current folder cannot be used: %s", folder.Problem)
	}
	if err := checkCurrent(user.Home, folder.Path); err != nil {
		return "", fmt.Errorf("%w. Start it in the folder of a project", err)
	}
	return folder.Path, nil
}

// checkCurrent accepts folders with work, but not those with the settings and secrets of the user or the system.
func checkCurrent(home, path string) error {
	if err := application.CheckPath(path); err != nil {
		return err
	}
	home, err := filepath.EvalSymlinks(home)
	if err != nil {
		return err
	}
	inHome, _ := strings.CutPrefix(path, home+"/")
	switch {
	case application.Contains(path, home):
		return fmt.Errorf("%s contains everything that you have", path)
	case inHome != path && strings.HasPrefix(inHome, "."):
		return fmt.Errorf("%s can have settings and secrets", path)
	case slices.Contains(strings.Split(path, "/"), application.Git):
		return fmt.Errorf("%s belongs to Git", path)
	case filepath.Dir(path) == "/" || slices.ContainsFunc(reserved, func(folder string) bool { return application.Contains(folder, path) }):
		return fmt.Errorf("%s belongs to the system", path)
	}
	return nil
}

// take sorts the files that have come with the request. Those in the current folder are inside anyway.
func (a *start) take(files []*os.File) {
	a.input, a.output, a.errors = files[0], files[1], files[2]
	files = files[application.Streams:]
	count := len(a.request.Files)
	a.named, a.current = files[:count:count], files[count:]
	if a.folder == "" {
		return
	}
	var outside []application.Argument
	var named []*os.File
	for i, file := range a.request.Files {
		if !application.Contains(a.folder, file.Path) {
			outside, named = append(outside, file), append(named, a.named[i])
		}
	}
	a.request.Files, a.named = outside, named
}

// lendCurrent lends the folder for this start only, at its real path. Git is protected in it, because the user's own Git runs what is written there.
func (s *Server) lendCurrent(b borrower, a start) (lent, error) {
	if a.folder == "" {
		return nil, nil
	}
	if err := belongs(a.current[0], a.user.UID); err != nil {
		return nil, fmt.Errorf("%s cannot be lent: %w", a.folder, err)
	}
	git := filepath.Join(a.folder, application.Git)
	paths := []string{a.folder, git}[:len(a.current)]
	if a.application.Allows(policy.WriteGit) {
		paths = paths[:1]
	}
	files, err := s.lend(b, paths, a.current[:len(paths)])
	if protected, ok := files[git]; ok {
		err = errors.Join(err, protected.Mount.Protect())
	}
	return files, err
}

func belongs(folder *os.File, uid uint32) error {
	information, err := folder.Stat()
	if err != nil {
		return err
	}
	if !information.IsDir() || information.Sys().(*syscall.Stat_t).Uid != uid {
		return errors.New("it is not a folder of yours")
	}
	return nil
}

// addCurrent lets the application have the folder under its real path, and then what covers a part of it.
func (l lent) addCurrent(a *process.Application) {
	for i, path := range slices.Sorted(maps.Keys(l)) {
		a.Spec.Lent = append(a.Spec.Lent, confine.Lent{Path: path, Directory: l[path].Directory, Covers: i > 0})
		a.Lent = append(a.Lent, l[path])
	}
}
