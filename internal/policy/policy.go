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
	"strings"

	"github.com/jmeekerdev/calypso/internal/hosts"
)

// Every application has an ID of its own for each person who uses it. They are taken from this range,
// which is above those of systemd's containers and of the subordinate IDs on NixOS.
const (
	FirstApplicationID uint32 = 0x78000000
	LastApplicationID  uint32 = 0x780fffff
)

// ApplicationGroup has all applications as members, so that files of the system can be closed to them alone.
const ApplicationGroup = LastApplicationID + 1

// Policy is what the administrator of the machine has decided.
type Policy struct {
	Applications []Application `json:"applications"`
	// SoundServer is the program that speaks the protocol of PulseAudio for applications. Without it, they have only PipeWire.
	SoundServer Program `json:"soundServer,omitzero"`
	// Shared is a directory with icons, sounds and languages for all applications, if the system does not have them in /usr.
	Shared string `json:"shared,omitempty"`
	// NixStore is the program that tells what belongs to a shell of "nix develop". Only DevelopmentTools needs it.
	NixStore string `json:"nixStore,omitempty"`
}

// Program is one that works for applications.
type Program struct {
	Path string `json:"path"`
	// Closure and Packages are the same as those of an application.
	Closure  string   `json:"closure,omitempty"`
	Packages []string `json:"packages,omitempty"`
}

// Application is a program with everything that belongs to it.
type Application struct {
	Name string `json:"name"`
	// Package is the directory with the real programs in bin.
	Package string `json:"package"`
	// Closure is a file that lists all it needs of /nix/store, one path in each line. It sees nothing else there.
	Closure string `json:"closure,omitempty"`
	// Packages of the distribution are what it sees of /usr, with all that they need. It then has its programs there, and not in Package.
	Packages []string `json:"packages,omitempty"`
	// Permissions are all that it may ever have.
	Permissions []Permission `json:"permissions,omitempty"`
	// Users are those who have it, or everyone if there are none.
	Users []string `json:"users,omitempty"`
	// BusNames are those that it may have on the message bus, in addition to those of its menu entries and services.
	BusNames []string `json:"busNames,omitempty"`
	// Folders in the home of the user, with everything in them, that it may read and change.
	Folders []string `json:"folders,omitempty"`
	// Readable are files and folders in the home of the user, with everything in them, that it may read, but never change.
	Readable []string `json:"readable,omitempty"`
	// Sockets of the user that it may use, by their paths in the user's runtime directory. Whoever listens there must expect anything.
	Sockets []string `json:"sockets,omitempty"`
	// LocalPorts are those TCP ports of servers on the machine itself that it may reach with NetworkClient. Without them, it reaches none.
	LocalPorts []uint16 `json:"localPorts,omitempty"`
	// Hosts are those that it may reach with NetworkHosts without a question, such as "example.org", "*.example.org" or "example.org:22".
	Hosts []string `json:"hosts,omitempty"`
	// Tools are packages whose programs it finds next to its own.
	Tools []string `json:"tools,omitempty"`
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
	if err := errors.Join(decoder.Decode(&p), p.Check()); err != nil {
		return Policy{}, fmt.Errorf("%s: %w", path, err)
	}
	return p, nil
}

// safeName can be part of a path, of a control group and of a name on the message bus.
var safeName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// Check finds mistakes in any part of the policy.
func (p Policy) Check() error {
	if relative(p.SoundServer.Path) || relative(p.SoundServer.Closure) || relative(p.Shared) || relative(p.NixStore) {
		return errors.New("the sound server, what is shared or Nix is not a full path")
	}
	if err := checkSource("the sound server", p.SoundServer.Closure, p.SoundServer.Packages); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, a := range p.Applications {
		if seen[a.Name] {
			return fmt.Errorf("there are two applications %s", a.Name)
		}
		seen[a.Name] = true
		if err := a.check(); err != nil {
			return err
		}
	}
	return nil
}

func (a Application) check() error {
	switch {
	case !safeName.MatchString(a.Name):
		return fmt.Errorf("%q cannot be the name of an application", a.Name)
	case !filepath.IsAbs(a.Package) || relative(a.Closure):
		return fmt.Errorf("the package of %s is not a full path", a.Name)
	}
	if err := errors.Join(checkSource(a.Name, a.Closure, a.Packages), a.checkPermissions(), a.checkNetwork(), a.checkFolders()); err != nil {
		return err
	}
	if i := slices.IndexFunc(a.Sockets, badPath); i >= 0 {
		return fmt.Errorf("%s cannot have the socket %q", a.Name, a.Sockets[i])
	}
	if i := slices.IndexFunc(a.Tools, badTool); i >= 0 {
		return fmt.Errorf("%s cannot have the tools %q", a.Name, a.Tools[i])
	}
	return nil
}

// packageName is what pacman accepts.
var packageName = regexp.MustCompile(`^[a-z0-9@_+][a-z0-9@._+-]*$`)

// checkSource makes sure that there is one way to find out what a program needs.
func checkSource(name, closure string, packages []string) error {
	if closure != "" && len(packages) > 0 {
		return fmt.Errorf("%s has both a closure and packages", name)
	}
	if i := slices.IndexFunc(packages, func(p string) bool { return !packageName.MatchString(p) }); i >= 0 {
		return fmt.Errorf("%s cannot have the package %q", name, packages[i])
	}
	return nil
}

func (a Application) checkPermissions() error {
	for _, permission := range a.Permissions {
		if !slices.Contains(permissions, permission) {
			return fmt.Errorf("%s has the unknown permission %q", a.Name, permission)
		}
	}
	if a.Allows(WriteGit) && !a.Allows(CurrentFolder) {
		return fmt.Errorf("%s has the permission %s, but not %s", a.Name, WriteGit, CurrentFolder)
	}
	return nil
}

// checkFolders also makes sure that each place is either one to change or one to read.
func (a Application) checkFolders() error {
	if i := slices.IndexFunc(a.Folders, badPath); i >= 0 {
		return fmt.Errorf("%s cannot have the folder %q", a.Name, a.Folders[i])
	}
	for i, path := range a.Readable {
		if badPath(path) {
			return fmt.Errorf("%s cannot read %q", a.Name, path)
		}
		for _, other := range slices.Concat(a.Folders, a.Readable[:i]) {
			if within(path, other) || within(other, path) {
				return fmt.Errorf("%s can read %q, which overlaps with %q", a.Name, path, other)
			}
		}
	}
	return nil
}

// checkNetwork finds settings that would do nothing.
func (a Application) checkNetwork() error {
	switch {
	case slices.Contains(a.LocalPorts, 0):
		return fmt.Errorf("%s cannot have the local port 0", a.Name)
	case len(a.LocalPorts) > 0 && !a.Allows(NetworkClient):
		return fmt.Errorf("%s has local ports, but not the permission %s", a.Name, NetworkClient)
	case a.Allows(NetworkInterfaces) && !a.Allows(NetworkClient) && !a.Allows(NetworkServer):
		return fmt.Errorf("%s has the permission %s, but none for the network", a.Name, NetworkInterfaces)
	}
	return a.checkHosts()
}

func (a Application) checkHosts() error {
	allowed := a.Allows(NetworkHosts)
	if len(a.Hosts) > 0 && !allowed {
		return fmt.Errorf("%s has hosts, but not the permission %s", a.Name, NetworkHosts)
	}
	if allowed && (a.Allows(NetworkClient) || a.Allows(NetworkServer)) {
		return fmt.Errorf("%s has the permission %s, which does nothing next to others for the network", a.Name, NetworkHosts)
	}
	for _, host := range a.Hosts {
		if err := hosts.CheckPattern(host); err != nil {
			return fmt.Errorf("%s cannot have this host: %w", a.Name, err)
		}
	}
	return nil
}

// relative finds paths that depend on the current directory. An empty one is no path at all.
func relative(path string) bool { return path != "" && !filepath.IsAbs(path) }

// badTool finds paths that cannot be part of a list of places for programs.
func badTool(path string) bool { return !filepath.IsAbs(path) || strings.Contains(path, ":") }

// badPath finds paths that lead out of the directory to which they belong, are all of it, or could have several spellings.
func badPath(path string) bool {
	return path == "." || !filepath.IsLocal(path) || filepath.Clean(path) != path
}

func within(path, folder string) bool { return path == folder || strings.HasPrefix(path, folder+"/") }

// Root is the directory in which the application itself finds its programs and data.
func (a Application) Root() string {
	if len(a.Packages) > 0 {
		return "/usr"
	}
	return a.Package
}

// Allows reports whether the application may ever have a permission.
func (a Application) Allows(permission Permission) bool {
	return slices.Contains(a.Permissions, permission)
}

// IsFor reports whether a user has the application.
func (a Application) IsFor(user string) bool {
	return len(a.Users) == 0 || slices.Contains(a.Users, user)
}
