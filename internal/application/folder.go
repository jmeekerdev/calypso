package application

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Git is where a project has its history, and settings that name programs for the user's own Git to run.
const Git = ".git"

// mostCurrent is how many files come with a Folder.
const mostCurrent = 2

// Folder is where the user starts an application. Only those with the permission get it.
type Folder struct {
	Path string `json:"path"`
	// Git tells that there is one, which comes as an open file of its own, so that it can be protected.
	Git bool `json:"git,omitempty"`
	// Problem says why the folder cannot be lent. Nothing comes with it then.
	Problem string `json:"problem,omitempty"`
}

// Count is how many files belong to it.
func (f *Folder) Count() int {
	switch {
	case f == nil || f.Problem != "":
		return 0
	case f.Git:
		return 2
	}
	return 1
}

// Current opens the folder in which this process is. Problems matter only to applications that need it.
func Current() (*Folder, []*os.File) {
	folder, files, err := openCurrent()
	if err != nil {
		CloseAll(files)
		return &Folder{Path: folder.Path, Problem: err.Error()}, nil
	}
	return &folder, files
}

func openCurrent() (folder Folder, files []*os.File, err error) {
	path, err := os.Getwd()
	if err == nil {
		folder.Path, err = filepath.EvalSymlinks(path)
	}
	if err != nil {
		return folder, nil, err
	}
	file, err := OpenOwn(folder.Path)
	if err != nil {
		return folder, nil, err
	}
	files = append(files, file)
	git, err := OpenOwn(filepath.Join(folder.Path, Git))
	if errors.Is(err, fs.ErrNotExist) {
		return folder, files, nil
	}
	if err != nil {
		return folder, files, err
	}
	folder.Git = true
	return folder, append(files, git), nil
}

// Contains tells whether a path is a folder or something in it.
func Contains(folder, path string) bool {
	return path == folder || strings.HasPrefix(path, strings.TrimSuffix(folder, "/")+"/")
}
