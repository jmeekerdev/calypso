package setup

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/jmeekerdev/calypso/internal/policy"
)

const extension = ".json"

// options are what the administrator writes about an application. The NixOS module has the same.
type options struct {
	Package     string              `json:"package"`
	Permissions []policy.Permission `json:"permissions"`
	Users       []string            `json:"users"`
	BusNames    []string            `json:"busNames"`
	Folders     []string            `json:"folders"`
	Readable    []string            `json:"readable"`
	Sockets     []string            `json:"sockets"`
	LocalPorts  []uint16            `json:"localPorts"`
	Hosts       []string            `json:"hosts"`
	Tools       []string            `json:"tools"`
}

func (o options) application(name string) policy.Application {
	return policy.Application{
		Name: name, Package: filepath.Join(packagesDir, name), Packages: append([]string{o.Package}, o.Tools...),
		Permissions: o.Permissions, Users: o.Users, BusNames: o.BusNames, Folders: o.Folders, Readable: o.Readable,
		Sockets: o.Sockets, LocalPorts: o.LocalPorts, Hosts: o.Hosts,
	}
}

// configured reads all applications. The first package of each is the one whose programs are isolated.
func configured(directory string) ([]policy.Application, error) {
	entries, err := os.ReadDir(directory)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	var all []policy.Application
	for _, entry := range entries {
		name, found := strings.CutSuffix(entry.Name(), extension)
		if !found {
			return nil, fmt.Errorf("%s: only files that end with %s belong here", filepath.Join(directory, entry.Name()), extension)
		}
		a, err := read(filepath.Join(directory, entry.Name()), name)
		if err != nil {
			return nil, err
		}
		if i := slices.IndexFunc(all, func(other policy.Application) bool { return conflict(a, other) }); i >= 0 {
			return nil, fmt.Errorf("%s and %s isolate the same package for the same user", all[i].Name, a.Name)
		}
		all = append(all, a)
	}
	return all, nil
}

func read(path, name string) (policy.Application, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return policy.Application{}, err
	}
	var o options
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&o); err != nil {
		return policy.Application{}, fmt.Errorf("%s: %w", path, err)
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return policy.Application{}, fmt.Errorf("%s: there is something after the options", path)
	}
	a := o.application(name)
	if a.Allows(policy.DevelopmentTools) {
		return policy.Application{}, fmt.Errorf("%s: the permission %s works only on NixOS", path, policy.DevelopmentTools)
	}
	if err := (policy.Policy{Applications: []policy.Application{a}}).Check(); err != nil {
		return policy.Application{}, fmt.Errorf("%s: %w", path, err)
	}
	return a, nil
}

// conflict finds two applications of which a program could be either.
func conflict(a, b policy.Application) bool {
	return a.Packages[0] == b.Packages[0] && (len(a.Users) == 0 || len(b.Users) == 0 || slices.ContainsFunc(a.Users, b.IsFor))
}
