package applications

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/jmeekerdev/calypso/internal/accounts"
	"github.com/jmeekerdev/calypso/internal/application"
	"github.com/jmeekerdev/calypso/internal/policy"
)

func TestFoldersAreLentLikeRememberedFiles(t *testing.T) {
	ann, p := accounts.User{Home: "/home/ann"}, policy.Application{Folders: []string{"Downloads"}}
	got := withFolders([]string{"/home/ann/Downloads", "/home/ann/x"}, ann, p)
	if want := []string{"/home/ann/x", "/home/ann/Downloads"}; !slices.Equal(got, want) {
		t.Errorf("got %q", got)
	}
	if got := withFolders([]string{"/home/ann/x"}, ann, policy.Application{}); len(got) != 1 {
		t.Errorf("without folders: %q", got)
	}
}

func TestLinksToFoldersKeepWhatIsThere(t *testing.T) {
	ann, p := accounts.User{Home: "/home/ann"}, policy.Application{Folders: []string{"Downloads"}}
	lent := folders(ann, p)
	for _, tc := range []struct {
		name    string
		prepare func(path string) error
		lent    []string
		linked  bool
		problem bool
	}{
		{"nothing", func(string) error { return nil }, lent, true, false},
		{"an empty folder", func(path string) error { return os.Mkdir(path, 0o700) }, lent, true, false},
		{"another link", func(path string) error { return os.Symlink("/etc", path) }, lent, true, false},
		{"files", func(path string) error { return os.MkdirAll(path+"/own", 0o700) }, lent, false, true},
		{"nothing, and the folder is gone", func(string) error { return nil }, nil, false, false},
	} {
		home := t.TempDir()
		path := filepath.Join(home, "Downloads")
		if err := tc.prepare(path); err != nil {
			t.Fatal(err)
		}
		for range 2 {
			if err := linkFolders(home, ann, p, tc.lent); (err != nil) != tc.problem {
				t.Errorf("%s: %v", tc.name, err)
			}
		}
		if target, _ := os.Readlink(path); (target == application.Inside(lent[0])) != tc.linked {
			t.Errorf("%s: the link leads to %q", tc.name, target)
		}
	}
}
