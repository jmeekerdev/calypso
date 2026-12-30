package confine

import (
	"slices"
	"syscall"
	"testing"
)

func TestOnlyPathsInTheStoreAreAccepted(t *testing.T) {
	paths, err := storePaths("/nix/store/a-x\n/nix/store/b-y\n")
	if err != nil || !slices.Equal(paths, []string{"/nix/store/a-x", "/nix/store/b-y"}) {
		t.Errorf("got %q, %v", paths, err)
	}
	for _, path := range []string{"/home", "/nix/store", "/nix/store/", "/nix/store/..", "/nix/store/a/b", "a", "/nix/store/../../home"} {
		if paths, err := storePaths("/nix/store/a-x\n" + path); err == nil {
			t.Errorf("%q is accepted: %q", path, paths)
		}
	}
}

func TestNobodySharesTheNameOfTheMachine(t *testing.T) {
	for _, s := range []Spec{{}, {Client: true}, {Server: true}} {
		if s.Namespaces()&syscall.CLONE_NEWUTS == 0 {
			t.Errorf("%+v sees it", s)
		}
	}
}
