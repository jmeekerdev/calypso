package confine

import (
	"os"
	"path/filepath"
	"slices"
	"syscall"
	"testing"
)

func TestOnlyPathsInTheStoreAreAccepted(t *testing.T) {
	paths, err := storePaths([]string{"/nix/store/a-x", "/nix/store/b-y"})
	if err != nil || !slices.Equal(paths, []string{"/nix/store/a-x", "/nix/store/b-y"}) {
		t.Errorf("got %q, %v", paths, err)
	}
	for _, path := range []string{"/home", "/nix/store", "/nix/store/", "/nix/store/..", "/nix/store/a/b", "a", "/nix/store/../../home", ""} {
		if paths, err := storePaths([]string{"/nix/store/a-x", path}); err == nil {
			t.Errorf("%q is accepted: %q", path, paths)
		}
	}
}

func TestTheStoreHasNothingTwice(t *testing.T) {
	list := filepath.Join(t.TempDir(), "paths")
	if err := os.WriteFile(list, []byte("/nix/store/a-x\n/nix/store/b-y\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := Spec{Application: Application{Closure: list, Store: []string{"/nix/store/b-y", "/nix/store/c-z"}}}
	if got, err := s.visibleStore(); err != nil || !slices.Equal(got, []string{"/nix/store/a-x", "/nix/store/b-y", "/nix/store/c-z"}) {
		t.Errorf("got %q, %v", got, err)
	}
	s.Store = []string{"/home"}
	if got, err := s.visibleStore(); err == nil {
		t.Errorf("got %q", got)
	}
	if got, err := (Spec{}).visibleStore(); err != nil || len(got) > 0 {
		t.Errorf("got %q, %v", got, err)
	}
}

func TestNobodySharesTheNameOfTheMachine(t *testing.T) {
	for _, s := range []Spec{{}, {Client: true}, {Server: true}} {
		if s.Namespaces()&syscall.CLONE_NEWUTS == 0 {
			t.Errorf("%+v sees it", s)
		}
	}
}
