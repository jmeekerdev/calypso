package application

import (
	"errors"
	"os"

	"github.com/jmeekerdev/calypso/internal/policy"
)

// Share asks which application a process stands for, and lets it use more files. An open file comes with the message for each path.
type Share struct {
	// PID is the process that has started the application.
	PID int `json:"pid"`
	// Instance finds the application by its name instead, for questions without files.
	Instance string   `json:"instance,omitempty"`
	Paths    []string `json:"paths"`
}

// Shared describes the application, or nothing if the process does not stand for one.
type Shared struct {
	Error       string `json:"error,omitempty"`
	Application string `json:"application"`
	Instance    string `json:"instance"`
	// Program is the one that was started, by which the menu knows it.
	Program string              `json:"program"`
	Granted []policy.Permission `json:"granted"`
	// Files are the paths of all that it can use now.
	Files []string `json:"files"`
}

// Share lets the application behind a process use files from now on, also after it was started again.
func (c Client) Share(pid int, paths []string) (Shared, error) {
	files, err := openAll(paths)
	defer CloseAll(files)
	if err != nil {
		return Shared{}, err
	}
	var shared Shared
	if err := c.ask(Request{Share: &Share{PID: pid, Paths: paths}}, &shared, files...); err != nil {
		return Shared{}, err
	}
	if shared.Error != "" {
		return Shared{}, errors.New(shared.Error)
	}
	return shared, nil
}

// Running describes the application with the name that an offer has given it.
func (c Client) Running(instance string) (Shared, error) {
	var shared Shared
	if err := c.ask(Request{Share: &Share{Instance: instance}}, &shared); err != nil {
		return Shared{}, err
	}
	if shared.Error != "" {
		return Shared{}, errors.New(shared.Error)
	}
	return shared, nil
}

func openAll(paths []string) (files []*os.File, err error) {
	if len(paths) > MostFiles {
		return nil, errors.New("these are too many files at once")
	}
	for _, path := range paths {
		file, err := OpenOwn(path)
		if err != nil {
			return files, err
		}
		files = append(files, file)
	}
	return files, nil
}
