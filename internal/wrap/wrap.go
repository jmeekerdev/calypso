// Package wrap replaces a package with one whose programs all lead to the starter, so that nothing of it runs without isolation.
package wrap

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const (
	programs    = "bin"
	menuEntries = "share/applications"
	busServices = "share/dbus-1/services"
)

// harmless directories are linked as they are, because nothing in them starts a program.
var harmless = []string{"share/icons", "share/man", "share/metainfo", "share/mime", "share/pixmaps"}

// errOutside is about a command that the starter does not stand in for.
var errOutside = errors.New("is not a program of the package, so it would not be isolated")

// Package replaces another one.
type Package struct {
	// Original has the real programs, Starter stands in for each of them, and New is created.
	Original, Starter, New string
	// Log tells what is left out.
	Log func(format string, args ...any)
}

// Create leaves out everything that it does not know.
func (p Package) Create() error {
	names, err := p.linkPrograms()
	if err != nil {
		return err
	}
	for _, directory := range harmless {
		if _, err := os.Stat(filepath.Join(p.Original, directory)); err != nil {
			continue
		}
		if err := link(filepath.Join(p.Original, directory), filepath.Join(p.New, directory)); err != nil {
			return err
		}
	}
	if err := p.copyEntries(menuEntries, ".desktop", names, false); err != nil {
		return err
	}
	return p.copyEntries(busServices, ".service", names, true)
}

func (p Package) linkPrograms() (names []string, err error) {
	entries, err := os.ReadDir(filepath.Join(p.Original, programs))
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".") {
			continue // Wrappers of NixOS hide the program that they start like this.
		}
		if err := link(p.Starter, filepath.Join(p.New, programs, entry.Name())); err != nil {
			return nil, err
		}
		names = append(names, entry.Name())
	}
	if len(names) == 0 {
		return nil, errors.New("the package has no programs")
	}
	return names, nil
}

func link(target, path string) error {
	return errors.Join(os.MkdirAll(filepath.Dir(path), 0o755), os.Symlink(target, path))
}

// copyEntries changes files that start programs. Services that start something else can be left out, but a menu entry would be missed.
func (p Package) copyEntries(directory, extension string, names []string, skip bool) error {
	entries, err := os.ReadDir(filepath.Join(p.Original, directory))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if filepath.Ext(entry.Name()) != extension {
			continue
		}
		data, err := os.ReadFile(filepath.Join(p.Original, directory, entry.Name()))
		if err != nil {
			return err
		}
		changed, err := Redirect(string(data), filepath.Join(p.New, programs), p.finder(names))
		if skip && errors.Is(err, errOutside) {
			p.Log("left out %s: %v", entry.Name(), err)
			continue
		}
		if err != nil {
			return fmt.Errorf("%s: %w", entry.Name(), err)
		}
		target := filepath.Join(p.New, directory, entry.Name())
		if err := errors.Join(os.MkdirAll(filepath.Dir(target), 0o755), os.WriteFile(target, []byte(changed), 0o644)); err != nil {
			return err
		}
	}
	return nil
}

// finder accepts programs of the original package that have one of these names.
func (p Package) finder(names []string) func(string) (string, bool) {
	return func(program string) (string, bool) {
		name := filepath.Base(program)
		// Some entries start the program behind the one in bin, such as /usr/lib/firefox/firefox.
		inPackage := program == name || strings.HasPrefix(filepath.Clean(program), p.Original+"/")
		return name, inPackage && slices.Contains(names, name)
	}
}

// Programs lists what the commands of a file start.
func Programs(content string) (found []string) {
	for line := range strings.Lines(content) {
		if key, value, _ := strings.Cut(line, "="); startsProgram(key) {
			program, _ := split(value)
			found = append(found, program)
		}
	}
	return found
}

func startsProgram(key string) bool {
	return slices.Contains([]string{"Exec", "TryExec"}, strings.TrimSpace(key))
}

// Redirect makes all commands of a file start programs in a directory. The function tells the name of each there, if it has one.
func Redirect(content, directory string, find func(program string) (name string, found bool)) (string, error) {
	var changed strings.Builder
	for line := range strings.Lines(content) {
		key, value, _ := strings.Cut(line, "=")
		switch {
		case strings.TrimSpace(key) == "SystemdService":
			continue // systemd would start the original.
		case startsProgram(key):
			command, err := redirect(value, directory, find)
			if err != nil {
				return "", err
			}
			line = strings.TrimSpace(key) + "=" + command + "\n"
		}
		changed.WriteString(line)
	}
	return changed.String(), nil
}

// split separates the program from its arguments.
func split(command string) (program, arguments string) {
	command = strings.TrimSpace(command)
	if quoted, found := strings.CutPrefix(command, `"`); found {
		program, arguments, _ = strings.Cut(quoted, `"`)
	} else {
		program, arguments, _ = strings.Cut(command, " ")
	}
	return program, strings.TrimSpace(arguments)
}

func redirect(command, directory string, find func(string) (string, bool)) (string, error) {
	program, rest := split(command)
	name, found := find(program)
	if !found {
		return "", fmt.Errorf("%q %w", program, errOutside)
	}
	for word := range strings.FieldsSeq(rest) {
		if couldBeFile(strings.Trim(word, `"'`)) {
			return "", fmt.Errorf("it starts a program with %q, which could be a file of the user, so the application would get it without being asked", word)
		}
	}
	return strings.TrimSpace(filepath.Join(directory, name) + " " + rest), nil
}

// couldBeFile is stricter than the starter, which lends an application the files on its command line.
func couldBeFile(word string) bool {
	if strings.HasPrefix(word, "-") || strings.HasPrefix(word, "/usr/") || strings.HasPrefix(word, "/nix/store/") {
		return false
	}
	return strings.HasPrefix(word, "file:") || !strings.Contains(word, "://") && strings.ContainsAny(word, "./")
}
