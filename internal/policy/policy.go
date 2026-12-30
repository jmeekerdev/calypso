// Package policy describes which applications are isolated and what each of them may ever do.
package policy

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
)

// Every application has an ID of its own for each person who uses it. They are taken from this range,
// which is above those of systemd's containers and of the subordinate IDs on NixOS.
const (
	FirstApplicationID uint32 = 0x78000000
	LastApplicationID  uint32 = 0x780fffff
)

// Policy is what the administrator of the machine has decided.
type Policy struct {
	Applications []Application `json:"applications"`
	// SoundServer is the program that speaks the protocol of PulseAudio for applications. Without it, they have only PipeWire.
	SoundServer string `json:"soundServer,omitempty"`
}

// Application is a program with everything that belongs to it.
type Application struct {
	Name string `json:"name"`
	// Package is the directory with the real programs in bin.
	Package string `json:"package"`
	// Permissions are all that it may ever have.
	Permissions []Permission `json:"permissions,omitempty"`
	// Users are those who have it, or everyone if there are none.
	Users []string `json:"users,omitempty"`
	// BusNames are those that it may have on the message bus, in addition to those of its menu entries and services.
	BusNames []string `json:"busNames,omitempty"`
	// Folders in the home of the user, with everything in them, that it may read and change.
	Folders []string `json:"folders,omitempty"`
	// Sockets of the user that it may use, by their paths in the user's runtime directory. Whoever listens there must expect anything.
	Sockets []string `json:"sockets,omitempty"`
}

// Load reads a policy, and refuses one that is wrong anywhere.
func Load(path string) (Policy, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Policy{}, err
	}
	var p Policy
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := errors.Join(decoder.Decode(&p), p.check()); err != nil {
		return Policy{}, fmt.Errorf("%s: %w", path, err)
	}
	return p, nil
}

// safeName can be part of a path, of a control group and of a name on the message bus.
var safeName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

func (p Policy) check() error {
	if p.SoundServer != "" && !filepath.IsAbs(p.SoundServer) {
		return errors.New("the sound server is not a full path")
	}
	seen := map[string]bool{}
	for _, a := range p.Applications {
		switch {
		case !safeName.MatchString(a.Name):
			return fmt.Errorf("%q cannot be the name of an application", a.Name)
		case seen[a.Name]:
			return fmt.Errorf("there are two applications %s", a.Name)
		case !filepath.IsAbs(a.Package):
			return fmt.Errorf("the package of %s is not a full path", a.Name)
		}
		seen[a.Name] = true
		for _, permission := range a.Permissions {
			if !slices.Contains(permissions, permission) {
				return fmt.Errorf("%s has the unknown permission %q", a.Name, permission)
			}
		}
		if i := slices.IndexFunc(a.Folders, badPath); i >= 0 {
			return fmt.Errorf("%s cannot have the folder %q", a.Name, a.Folders[i])
		}
		if i := slices.IndexFunc(a.Sockets, badPath); i >= 0 {
			return fmt.Errorf("%s cannot have the socket %q", a.Name, a.Sockets[i])
		}
	}
	return nil
}

// badPath finds paths that lead out of the directory to which they belong, are all of it, or could have several spellings.
func badPath(path string) bool {
	return path == "." || !filepath.IsLocal(path) || filepath.Clean(path) != path
}

// Allows reports whether the application may ever have a permission.
func (a Application) Allows(permission Permission) bool {
	return slices.Contains(a.Permissions, permission)
}

// IsFor reports whether a user has the application.
func (a Application) IsFor(user string) bool {
	return len(a.Users) == 0 || slices.Contains(a.Users, user)
}
