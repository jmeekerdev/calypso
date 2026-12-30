package network_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/jmeekerdev/calypso/internal/network"
)

func TestOnlyTheGroupLosesItsRights(t *testing.T) {
	directory := t.TempDir()
	for name, mode := range map[string]os.FileMode{"tcp": 0o444, "closed": 0o440} {
		path := filepath.Join(directory, name)
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(path, mode); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(directory, "stat"), 0o755); err != nil {
		t.Fatal(err)
	}
	// The second time is like the start of another application.
	for range 2 {
		if err := network.HideFrom(uint32(os.Getgid()), directory); err != nil {
			t.Fatal(err)
		}
		for name, want := range map[string]os.FileMode{"tcp": 0o404, "closed": 0o440, "stat": 0o705} {
			information, err := os.Stat(filepath.Join(directory, name))
			if err != nil {
				t.Fatal(err)
			}
			if got := information.Mode().Perm(); got != want {
				t.Errorf("%s has the mode %o, want %o", name, got, want)
			}
		}
	}
}

func TestAMissingDirectoryIsAnError(t *testing.T) {
	if err := network.HideFrom(uint32(os.Getgid()), "/nonexistent"); err == nil {
		t.Error("nothing was hidden, but there is no error")
	}
}
