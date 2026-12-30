// Package setup isolates applications of a distribution whose programs all share /usr, by putting others before them in /usr/local.
package setup

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/jmeekerdev/calypso/internal/files"
	"github.com/jmeekerdev/calypso/internal/layout"
	"github.com/jmeekerdev/calypso/internal/pacman"
)

var (
	starter     = path.Join(system, programs, layout.Starter)
	packagesDir = layout.StateDir + "/packages"
)

// Run brings the machine in line with the configuration. The root is "/", except in tests.
// If the configuration is wrong anywhere, everything stays as it is.
func Run(root string, log func(format string, args ...any)) error {
	applications, err := configured(filepath.Join(root, layout.ConfigDir))
	if err != nil {
		return err
	}
	packages, err := pacman.Load(filepath.Join(root, pacman.Database))
	if err != nil {
		return fmt.Errorf("read which packages are installed: %w", err)
	}
	p := newPlan(root, packages, applications)
	if err := p.policy.Check(); err != nil {
		return err
	}
	for _, note := range p.notes {
		log("%s", note)
	}
	return errors.Join(append(p.problems, p.apply(log))...)
}

// Remove takes back everything that Run has created, so that applications start without isolation again.
// The configuration, the data of applications and the answers stay.
func Remove(root string) error {
	p := plan{root: root}
	policy := os.Remove(filepath.Join(root, layout.PolicyFile))
	if errors.Is(policy, fs.ErrNotExist) {
		policy = nil
	}
	return errors.Join(p.removeOthers(), os.RemoveAll(filepath.Join(root, packagesDir)), policy)
}

// apply first adds what is new, so that no program is without isolation in between.
func (p *plan) apply(log func(format string, args ...any)) error {
	if err := errors.Join(p.replaceOriginals(), p.writePolicy()); err != nil {
		return err
	}
	var problems []error
	for _, target := range slices.Sorted(maps.Keys(p.files)) {
		changed, err := p.files[target].write(p.root, target)
		if err != nil {
			problems = append(problems, err)
		} else if changed && p.files[target].note != "" {
			log("%s", p.files[target].note)
		}
	}
	return errors.Join(append(problems, p.removeOthers())...)
}

func (p *plan) replaceOriginals() error {
	directory := filepath.Join(p.root, packagesDir)
	if err := errors.Join(os.MkdirAll(filepath.Dir(directory), 0o700), os.RemoveAll(directory)); err != nil {
		return err
	}
	for target, original := range p.originals {
		target = filepath.Join(p.root, target)
		if err := errors.Join(os.MkdirAll(filepath.Dir(target), 0o700), os.Symlink(original.link, target)); err != nil {
			return err
		}
	}
	return nil
}

func (p *plan) writePolicy() error {
	content, err := json.MarshalIndent(p.policy, "", "  ")
	if err != nil {
		return err
	}
	return replace(filepath.Join(p.root, layout.PolicyFile), string(content)+"\n")
}

func replace(target, content string) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	return files.Replace(target, strings.NewReader(content), 0o644)
}

// write reports whether something has changed. It never replaces files of others.
func (f file) write(root, target string) (changed bool, err error) {
	full := filepath.Join(root, target)
	current, err := existing(full)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return false, err
	case !current.ours():
		return false, fmt.Errorf("%s is not from Calypso and stays, so the application may run without isolation", target)
	case current.link == f.link && current.text == f.text:
		return false, nil
	}
	if f.link == "" {
		return true, replace(full, f.text)
	}
	// Only our links have this target, so there is nothing else to replace.
	return true, errors.Join(os.MkdirAll(filepath.Dir(full), 0o755), os.Symlink(f.link, full))
}

func existing(target string) (file, error) {
	info, err := os.Lstat(target)
	if err != nil {
		return file{}, err
	}
	switch info.Mode().Type() {
	case fs.ModeSymlink:
		link, err := os.Readlink(target)
		return file{link: link}, err
	case 0:
		text, err := os.ReadFile(target)
		return file{text: string(text)}, err
	}
	return file{}, nil
}

func (f file) ours() bool { return f.link == starter || strings.HasPrefix(f.text, mark) }

// removeOthers removes files that we have created earlier, and that are not needed anymore.
func (p *plan) removeOthers() error {
	var problems []error
	for _, directory := range []string{programs, menuEntries, busServices, userServices} {
		problems = append(problems, filepath.WalkDir(filepath.Join(p.root, local, directory), func(found string, entry fs.DirEntry, err error) error {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			if err != nil || entry.IsDir() {
				return err
			}
			inside, err := filepath.Rel(p.root, found)
			if err != nil {
				return err
			}
			if _, needed := p.files["/"+inside]; needed {
				return nil
			}
			if current, err := existing(found); err != nil || !current.ours() {
				return err
			}
			return os.Remove(found)
		}))
	}
	return errors.Join(problems...)
}
