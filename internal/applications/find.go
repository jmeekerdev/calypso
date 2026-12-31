// Package applications starts programs for people so that each of them reaches only its own data and what it is allowed to.
package applications

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/jmeekerdev/calypso/internal/layout"
	"github.com/jmeekerdev/calypso/internal/policy"
)

// Directories of a package. Menu entries and services of the message bus are called like the application's names there.
const (
	programs    = "bin"
	menuEntries = "share/applications"
	busServices = "share/dbus-1/services"
)

// find returns the application whose program a user gets by a name. Different users can have different applications with the same one.
func find(m policy.Policy, user, program string) (policy.Application, error) {
	if program == "" || program == "." || program == ".." || strings.ContainsAny(program, "/\x00") {
		return policy.Application{}, fmt.Errorf("%q is not the name of a program", program)
	}
	for _, p := range isolated(m, user) {
		if _, err := os.Lstat(filepath.Join(p.Package, programs, program)); err == nil {
			return p, nil
		}
	}
	return policy.Application{}, fmt.Errorf("%s has no application %s", user, program)
}

// original returns where the application itself finds a program. With packages, there are links to them, which can also lead to /opt.
func original(p policy.Application, program string) string {
	if len(p.Packages) > 0 {
		if target, err := os.Readlink(filepath.Join(p.Package, programs, program)); err == nil && filepath.IsAbs(target) {
			return target
		}
	}
	return filepath.Join(p.Root(), programs, program)
}

// ownName is what the message bus accepts.
var ownName = regexp.MustCompile(`^[A-Za-z_-][A-Za-z0-9_-]*(\.[A-Za-z_-][A-Za-z0-9_-]*)+$`)

// free tells whether the bus accepts a name, and nobody may rely on finding something else there.
func free(name string) bool {
	return ownName.MatchString(name) && !strings.HasPrefix(name, "org.freedesktop.") && name != layout.Portal
}

// busNames lists the names that the application may have on the message bus.
func busNames(p policy.Application) ([]string, error) {
	names := []string{"org.mpris.MediaPlayer2." + strings.ReplaceAll(p.Name, ".", "_")}
	for _, name := range p.BusNames {
		if !free(name) {
			return nil, fmt.Errorf("no application can have the name %q", name)
		}
		names = append(names, name)
	}
	for directory, extension := range map[string]string{menuEntries: ".desktop", busServices: ".service"} {
		entries, err := os.ReadDir(filepath.Join(p.Package, directory))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		for _, entry := range entries {
			name, found := strings.CutSuffix(entry.Name(), extension)
			if found && free(name) {
				names = append(names, name)
			}
		}
	}
	slices.Sort(names)
	return slices.Compact(names), nil
}
