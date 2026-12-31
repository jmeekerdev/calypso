package confine

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/jmeekerdev/calypso/internal/mounts"
	"github.com/jmeekerdev/calypso/internal/pacman"
)

// sharedDir has the files of all packages, unless the distribution keeps them apart.
const sharedDir = "/usr"

// alwaysHidden are what somebody has installed without a package, also our own starters, and lists of all menu entries.
var alwaysHidden = []string{"/usr/local", "/usr/share/applications/mimeinfo.cache", "/usr/share/applications/intent.cache"}

// drivers are names that packages for graphics cards share. Programs do not depend on them, because the card decides.
var drivers = []string{"opengl-driver", "vulkan-driver", "libva-driver"}

// alsaPlugin is a package that programs for ALSA do not depend on, because they could also play without PipeWire.
const alsaPlugin = "pipewire-alsa"

// optional are packages that belong to a permission. They do not have to be installed.
func (s Spec) optional() (packages []string) {
	if s.Graphics {
		packages = append(packages, drivers...)
	}
	if s.Sound {
		packages = append(packages, alsaPlugin)
	}
	return packages
}

// showPackages shows only the files of packages that the program needs. In /usr, there are also those that belong to no package.
func (s Spec) showPackages(root string) error {
	view, err := pacman.Look(pacman.Database, s.Packages, s.optional())
	if err != nil {
		return err
	}
	if err := hideOthers(view.Hidden, sharedDir, root+sharedDir); err != nil {
		return err
	}
	for _, path := range view.Shown {
		if err := os.MkdirAll(filepath.Dir(root+path), 0o755); err != nil {
			return err
		}
		// pacman can be told to leave out files, which are in its database nevertheless.
		if err := showProtected(path, root+path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("show %s: %w", path, err)
		}
	}
	return nil
}

func hideOthers(hidden []string, source, target string) error {
	// The other mount covers this one, so that the program never sees it.
	if err := mounts.At("tmpfs", target, "tmpfs", mounts.Restricted, "mode=0755"); err != nil {
		return err
	}
	for _, path := range outermost(slices.Concat(hidden, alwaysHidden)) {
		if err := remove(target + strings.TrimPrefix(path, source)); err != nil {
			return fmt.Errorf("hide %s: %w", path, err)
		}
	}
	err := mounts.At("overlay", target, "overlay", syscall.MS_RDONLY|syscall.MS_NOSUID|syscall.MS_NODEV, "lowerdir="+target+":"+source)
	if err != nil {
		return fmt.Errorf("hide files of other packages: %w", err)
	}
	return nil
}

// outermost leaves out what is hidden with its directory already.
func outermost(paths []string) []string {
	slices.Sort(paths)
	paths = slices.Compact(paths)
	all := map[string]bool{}
	for _, path := range paths {
		all[path] = true
	}
	return slices.DeleteFunc(paths, func(path string) bool {
		for path != "/" {
			if path = filepath.Dir(path); all[path] {
				return true
			}
		}
		return false
	})
}

// remove creates what an overlay takes for a file that is gone.
func remove(path string) error {
	return errors.Join(os.MkdirAll(filepath.Dir(path), 0o755), syscall.Mknod(path, syscall.S_IFCHR, 0))
}
