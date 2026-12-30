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
	ann, p := accounts.User{Home: "/home/ann"}, policy.Application{Folders: []string{"Downloads"}, Readable: []string{".gitconfig"}}
	got := withFolders([]string{"/home/ann/Downloads", "/home/ann/x"}, ann, p)
	if want := []string{"/home/ann/x", "/home/ann/Downloads", "/home/ann/.gitconfig"}; !slices.Equal(got, want) {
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
		{"an empty file", func(path string) error { return os.WriteFile(path, nil, 0o600) }, lent, true, false},
		{"a file", func(path string) error { return os.WriteFile(path, []byte("own"), 0o600) }, lent, false, true},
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

func TestOnlyWhatIsReadableIsProtected(t *testing.T) {
	ann, p := accounts.User{Home: "/home/ann"}, policy.Application{Folders: []string{"Downloads"}, Readable: []string{".gitconfig", "notes"}}
	for path, want := range map[string]bool{
		"/home/ann/.gitconfig": true, "/home/ann/notes": true, "/home/ann/notes/a": true,
		"/home/ann/notes2": false, "/home/ann/Downloads": false, "/home/ann": false, "/home/bob/notes": false,
	} {
		if got := onlyReadable(ann, p, path); got != want {
			t.Errorf("%s: %v", path, got)
		}
	}
}

func TestParentsOfLinksBelongToTheApplication(t *testing.T) {
	home := t.TempDir()
	ann, p := accounts.User{Home: "/home/ann"}, policy.Application{Readable: []string{".claude/deep/CLAUDE.md"}}
	if err := linkFolders(home, ann, p, []string{"/home/ann/.claude/deep/CLAUDE.md"}); err != nil {
		t.Fatal(err)
	}
	owner, err := ownerOf(home)
	if err != nil {
		t.Fatal(err)
	}
	for _, folder := range []string{".claude", ".claude/deep"} {
		if got, err := ownerOf(filepath.Join(home, folder)); err != nil || got != owner {
			t.Errorf("%s belongs to %d: %v", folder, got, err)
		}
	}
}
