// Package pacman tells which files of the system belong to packages that a program does not need.
package pacman

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// Database is where pacman keeps what is installed.
const Database = "/var/lib/pacman/local"

// Optional is a directory in which some packages have a directory of their own. There are also things that belong to no package.
const Optional = "/opt"

const (
	// base is on every machine. Packages do not say what they need of it.
	base = "base"
	// shared is the directory that has the files of nearly all programs.
	shared = "/usr"
)

// Packages are all that are installed.
type Packages []*installed

type installed struct {
	name              string
	provides, depends []string
	// files are full paths. Those of directories end with a slash.
	files []string
}

// View is what programs see of the files that packages have. Nothing is listed that is in a listed directory.
type View struct {
	// Hidden is what they cannot need of /usr, and Shown is all that they have of /opt.
	Hidden, Shown []string
}

// Look returns the view for programs of these packages. The optional ones are left out if they are not installed.
func Look(database string, packages, optional []string) (View, error) {
	if len(packages) == 0 {
		return View{}, errors.New("there is no package whose files could be shown")
	}
	all, err := Load(database)
	if err != nil {
		return View{}, fmt.Errorf("read which packages are installed: %w", err)
	}
	providers := providers(all)
	for _, name := range append([]string{base}, packages...) {
		if len(providers[name]) == 0 {
			return View{}, fmt.Errorf("the package %s is not installed", name)
		}
	}
	needed := needed(providers, slices.Concat([]string{base}, packages, optional))
	return View{Hidden: outermost(all.split(needed, shared, false)), Shown: outermost(all.split(needed, Optional, true))}, nil
}

// split returns the files in a directory that only the needed packages have, or only the others.
func (all Packages) split(needed map[*installed]bool, directory string, wanted bool) map[string]bool {
	// The directory itself never belongs to a package alone.
	found, rest := map[string]bool{}, map[string]bool{directory: true}
	for _, p := range all {
		if needed[p] == wanted {
			p.addFiles(found, directory)
		} else {
			p.addFiles(rest, directory)
		}
	}
	maps.DeleteFunc(found, func(file string, _ bool) bool { return rest[file] })
	return found
}

func outermost(files map[string]bool) (found []string) {
	for file := range files {
		if !files[path.Dir(file)] {
			found = append(found, file)
		}
	}
	slices.Sort(found)
	return found
}

// addFiles adds the files in a directory, and all directories above them.
func (p *installed) addFiles(list map[string]bool, directory string) {
	for _, file := range p.files {
		if !strings.HasPrefix(file, directory+"/") {
			continue
		}
		// The directories are in the database, too, but nothing should depend on it.
		for file = path.Clean(file); file != directory && !list[file]; file = path.Dir(file) {
			list[file] = true
		}
	}
}

// providers finds packages by their own names, and by the others that they stand for.
func providers(all []*installed) map[string][]*installed {
	found := map[string][]*installed{}
	for _, p := range all {
		found[p.name] = append(found[p.name], p)
		for _, name := range p.provides {
			found[withoutVersion(name)] = append(found[withoutVersion(name)], p)
		}
	}
	return found
}

// needed follows the dependencies. Of several packages that offer the same, any could be the one in use.
func needed(providers map[string][]*installed, names []string) map[*installed]bool {
	found := map[*installed]bool{}
	for len(names) > 0 {
		last := len(names) - 1
		name := withoutVersion(names[last])
		names = names[:last]
		for _, p := range providers[name] {
			if !found[p] {
				found[p] = true
				names = append(names, p.depends...)
			}
		}
	}
	return found
}

func withoutVersion(name string) string {
	if i := strings.IndexAny(name, "<>="); i >= 0 {
		return name[:i]
	}
	return name
}

// Has reports whether a package with exactly this name is installed.
func (all Packages) Has(name string) bool {
	return slices.ContainsFunc(all, func(p *installed) bool { return p.name == name })
}

// Provides also accepts another package that stands for this one.
func (all Packages) Provides(name string) bool { return len(providers(all)[name]) > 0 }

// Files lists those of a package with their full paths, without directories.
func (all Packages) Files(name string) (found []string) {
	for _, p := range all {
		if p.name != name {
			continue
		}
		for _, file := range p.files {
			if !strings.HasSuffix(file, "/") {
				found = append(found, file)
			}
		}
	}
	return found
}

// Load reads what is installed.
func Load(database string) (Packages, error) {
	entries, err := os.ReadDir(database)
	if err != nil {
		return nil, err
	}
	var all Packages
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		p, err := read(filepath.Join(database, entry.Name()))
		if err != nil {
			return nil, err
		}
		all = append(all, p)
	}
	return all, nil
}

func read(directory string) (*installed, error) {
	description, err := fields(filepath.Join(directory, "desc"))
	if err != nil {
		return nil, err
	}
	contents, err := fields(filepath.Join(directory, "files"))
	if err != nil {
		return nil, err
	}
	if len(description["NAME"]) != 1 {
		return nil, fmt.Errorf("%s does not name its package", directory)
	}
	p := &installed{name: description["NAME"][0], provides: description["PROVIDES"], depends: description["DEPENDS"]}
	for _, file := range contents["FILES"] {
		if !filepath.IsLocal(file) || path.Clean(file) != strings.TrimSuffix(file, "/") {
			return nil, fmt.Errorf("the package %s has a file at %q", p.name, file)
		}
		p.files = append(p.files, "/"+file)
	}
	return p, nil
}

// fields reads lists that each follow their name, such as %NAME%, and end with an empty line.
func fields(file string) (map[string][]string, error) {
	content, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	found, name := map[string][]string{}, ""
	for line := range strings.Lines(string(content)) {
		line = strings.TrimSuffix(line, "\n")
		switch {
		case line == "":
			name = ""
		case name == "" && strings.HasPrefix(line, "%") && strings.HasSuffix(line, "%"):
			name = strings.Trim(line, "%")
		default:
			found[name] = append(found[name], line)
		}
	}
	return found, nil
}
