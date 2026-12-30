package confine

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	settingsDir = "/etc"
	storeDir    = "/nix/store"
	// localTime is a link whose target tells programs the name of the time zone.
	localTime = "localtime"
)

// showSettings adds only what the program needs of /etc. The rest tells much about the machine and its users.
func (s Spec) showSettings(root string) error {
	if err := os.MkdirAll(root+settingsDir, 0o755); err != nil {
		return err
	}
	for _, name := range s.Settings {
		if err := showSetting(settingsDir, root+settingsDir, name); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("show the setting %s: %w", name, err)
		}
	}
	return nil
}

func showSetting(from, to, name string) error {
	source, target := filepath.Join(from, name), filepath.Join(to, name)
	if name != localTime {
		// Links often lead to places that stay hidden, such as /run.
		var err error
		if source, err = filepath.EvalSymlinks(source); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	entries, err := os.ReadDir(source)
	if err != nil || !strings.HasPrefix(source, settingsDir+"/") {
		return showProtected(source, target) // A file, or a directory that does not depend on the rest of /etc.
	}
	if err := os.MkdirAll(target, 0o755); err != nil {
		return err
	}
	for _, entry := range entries {
		// On NixOS, these are links to other places in /etc, which stay hidden.
		if err := showSetting(source, target, entry.Name()); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

// showStore adds only what the program is built from. The rest tells what else the machine has, and how it is set up.
func (s Spec) showStore(root string) error {
	if s.Closure == "" {
		return nil
	}
	content, err := os.ReadFile(s.Closure)
	if err != nil {
		return err
	}
	paths, err := storePaths(string(content))
	if err != nil {
		return fmt.Errorf("%s: %w", s.Closure, err)
	}
	if err := os.MkdirAll(root+storeDir, 0o755); err != nil {
		return err
	}
	for _, path := range paths {
		if err := showProtected(path, root+path); err != nil {
			return err
		}
	}
	return nil
}

// storePaths refuses everything that is not directly in the store.
func storePaths(list string) ([]string, error) {
	paths := strings.Fields(list)
	for _, path := range paths {
		if filepath.Clean(path) != path || filepath.Dir(path) != storeDir {
			return nil, fmt.Errorf("%q is not in %s", path, storeDir)
		}
	}
	return paths, nil
}
