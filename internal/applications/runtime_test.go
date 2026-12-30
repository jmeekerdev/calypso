package applications

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTheMarkOfThePortalFollowsNoLinks(t *testing.T) {
	dir, outside := t.TempDir(), filepath.Join(t.TempDir(), "outside")
	mark := filepath.Join(dir, portalMark)
	for range 2 {
		if err := markPortal(dir); err != nil {
			t.Fatal(err)
		}
		if info, err := os.Lstat(mark); err != nil || !info.Mode().IsRegular() {
			t.Fatalf("got %v, %v", info, err)
		}
	}
	if err := os.Remove(mark); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, mark); err != nil {
		t.Fatal(err)
	}
	if err := markPortal(dir); err != nil {
		t.Error(err)
	}
	if _, err := os.Lstat(outside); err == nil {
		t.Error("the link of an application was followed")
	}
}
