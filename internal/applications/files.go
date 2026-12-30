package applications

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/jmeekerdev/calypso/internal/application"
	"github.com/jmeekerdev/calypso/internal/confine"
	"github.com/jmeekerdev/calypso/internal/mounts"
	"github.com/jmeekerdev/calypso/internal/process"
)

// borrower is who gets files of a user: an application with an account of its own. The files come from the process of its starter.
type borrower struct {
	user, group, id uint32
	starter         *os.File
}

// lent are files on their way into an application, by their paths outside.
type lent map[string]mounts.Lent

func (l lent) close() {
	for _, file := range l {
		_ = file.Mount.Close()
	}
}

// inside returns the same files by the paths that they get.
func (l lent) inside() map[string]mounts.Lent {
	files := map[string]mounts.Lent{}
	for path, file := range l {
		files[application.Inside(path)] = file
	}
	return files
}

// lend makes copies of files in which the application is the owner of what belongs to the user. The problems name what cannot be lent.
func (s *Server) lend(b borrower, paths []string, files []*os.File) (lent, error) {
	ready := lent{}
	if len(paths) == 0 {
		return ready, nil
	}
	for _, path := range paths {
		if err := application.CheckPath(path); err != nil {
			return ready, err
		}
	}
	owners, err := s.Owners(b.user, b.group, b.id)
	if err != nil {
		return ready, err
	}
	defer func() { _ = owners.Close() }()
	copies, problems := mounts.Lend(b.starter, owners, files)
	for i, path := range paths {
		_, twice := ready[path]
		switch {
		case problems[i] != nil:
			err = errors.Join(err, fmt.Errorf("%s cannot be used in isolation: %w", path, problems[i]))
		case twice:
			err = errors.Join(err, copies[i].Mount.Close())
		default:
			ready[path] = copies[i]
		}
	}
	return ready, err
}

// addTo lets the application have the files from its start.
func (l lent) addTo(a *process.Application) {
	files := l.inside()
	for path, file := range files {
		a.Spec.Lent = append(a.Spec.Lent, confine.Lent{Path: path, Directory: file.Directory})
		a.Lent = append(a.Lent, file)
	}
}

// translate replaces those arguments that name files. What is in the current folder has the same path inside.
func translate(r application.Request, folder string) ([]string, error) {
	arguments := slices.Clone(r.Arguments)
	for _, file := range r.Files {
		if file.Index < 0 || file.Index >= len(arguments) {
			return nil, errors.New("a file belongs to no argument")
		}
		path := application.Inside(file.Path)
		if folder != "" && application.Contains(folder, file.Path) {
			path = file.Path
			if filepath.Join(folder, arguments[file.Index]) == path {
				continue
			}
		}
		arguments[file.Index] = path
		if file.Link {
			arguments[file.Index] = application.Link(path)
		}
	}
	return arguments, nil
}

func paths(files []application.Argument) (paths []string) {
	for _, file := range files {
		paths = append(paths, file.Path)
	}
	return paths
}
