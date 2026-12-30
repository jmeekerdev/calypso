package devshell

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jmeekerdev/calypso/internal/accounts"
)

const name = "/nix/store/cgvn1i9xaswdzv9vk8wrmhx63j3fpgnd-nix-shell-env"

func TestOnlyPathsInTheStoreAreRead(t *testing.T) {
	for path, want := range map[string]bool{
		name: true, name + "/": false, name + "/x": false, "/nix/store/../../etc/shadow": false, "/nix/store": false, "": false, "/etc/shadow": false,
		"--help": false, "/nix/store/--help": false, name + "\n/etc/shadow": false, name + " x": false, "/nix/store/short-x": false,
	} {
		if err := check(path); (err == nil) != want {
			t.Errorf("%q: %v", path, err)
		}
	}
}

func TestOnlyVariablesOfTheShellItselfCount(t *testing.T) {
	got, err := variables(strings.NewReader(`{"bashFunctions": {"f": "x"}, "variables": {
		"PATH": {"type": "exported", "value": "/nix/store/a/bin"}, "CC": {"type": "exported", "value": "gcc"},
		"HOME": {"type": "exported", "value": "/homeless-shelter"}, "TMPDIR": {"type": "exported", "value": "/build"},
		"IFS": {"type": "var", "value": " "}, "hooks": {"type": "array", "value": ["x"]}, "BASHPID": {"type": "unknown"},
		"map": {"type": "associative", "value": {"a": "b"}}, "a=b": {"type": "exported", "value": "x"}, "": {"type": "exported", "value": "x"}
	}}`))
	if want := map[string]string{"PATH": "/nix/store/a/bin", "CC": "gcc"}; err != nil || !maps.Equal(got, want) {
		t.Errorf("got %q, %v", got, err)
	}
	for _, wrong := range []string{"", "[]", `{"variables": {"A": {"type": "exported", "value": 1}}}`} {
		if got, err := variables(strings.NewReader(wrong)); err == nil {
			t.Errorf("%q: got %q", wrong, got)
		}
	}
}

func TestLinksAreNotFollowed(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "shell")
	if err := os.Symlink("/etc/passwd", path); err != nil {
		t.Fatal(err)
	}
	for _, wrong := range []string{path, dir, os.DevNull} {
		if file, err := open(wrong); err == nil {
			t.Errorf("%s is read", file.Name())
		}
	}
}

func TestNixTellsWhatTheShellNeeds(t *testing.T) {
	t.Setenv("SECRET", "secret")
	user := accounts.User{UID: uint32(os.Getuid()), GID: uint32(os.Getgid())}
	for script, want := range map[string][]string{
		`echo "$3"; echo /nix/store/a-x`:      {name, "/nix/store/a-x"},
		`echo "$1 $2 $#$SECRET"`:              {"--query", "--requisites", "3"},
		`echo /nix/store/a-x; exit 1`:         nil,
		`echo "it is not valid" >&2; exit 1`:  nil,
		`true`:                                nil,
		`while true; do echo aaaaaaaa; done`:  nil,
		`exec /run/current-system/sw/bin/yes`: nil,
	} {
		program := filepath.Join(t.TempDir(), "nix-store")
		if err := os.WriteFile(program, []byte("#!/bin/sh\n"+script+"\n"), 0o700); err != nil {
			t.Fatal(err)
		}
		before := time.Now()
		got, err := requisites(program, user, name)
		if (err == nil) != (want != nil) || !slices.Equal(got, want) {
			t.Errorf("%s: got %d paths, %v", script, len(got), err)
		}
		if time.Since(before) > 2*patience {
			t.Errorf("%s takes too long", script)
		}
		if strings.Contains(script, "not valid") && !strings.Contains(err.Error(), "not valid") {
			t.Errorf("the reason is missing: %v", err)
		}
	}
}
