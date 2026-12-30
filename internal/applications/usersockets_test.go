package applications

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/jmeekerdev/calypso/internal/application"
	"github.com/jmeekerdev/calypso/internal/confine"
	"github.com/jmeekerdev/calypso/internal/policy"
)

func TestOnlyDeclaredSocketsOfTheUserAreShown(t *testing.T) {
	p := policy.Application{Name: "browser", Sockets: []string{"hub/a.sock", "hub/b.sock"}}
	at := places{sockets: &sockets{dir: "/s"}, accepted: []string{"user-1"}}
	want := confine.Shown{Source: "/s/user-1", Target: "/run/sockets/hub/b.sock"}
	s := spec(p, application.Request{Program: "browser"}, at)
	if len(s.Shown) != 3 || !slices.Contains(s.Shown, want) {
		t.Errorf("shown %+v", s.Shown)
	}
	p.Sockets = nil
	if s := spec(p, application.Request{Program: "browser"}, at); len(s.Shown) != 2 {
		t.Errorf("without a declaration: %+v", s.Shown)
	}
}

func TestLinksToSocketsStayInTheRuntimeDirectory(t *testing.T) {
	const path, target = "hub/a.sock", "/run/sockets/hub/a.sock"
	dir, outside := t.TempDir(), t.TempDir()
	for range 2 {
		if err := link(dir, path, target); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := os.Readlink(filepath.Join(dir, path)); got != target || err != nil {
		t.Errorf("got %q, %v", got, err)
	}
	// An application can prepare its directory for the next start.
	trap := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(trap, "hub")); err != nil {
		t.Fatal(err)
	}
	if err := link(trap, path, target); err == nil {
		t.Error("the link was followed")
	}
	if entries, err := os.ReadDir(outside); len(entries) != 0 || err != nil {
		t.Errorf("outside are %v, %v", entries, err)
	}
}
