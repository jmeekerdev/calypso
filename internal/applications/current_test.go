package applications

import (
	"os"
	"slices"
	"testing"

	"github.com/jmeekerdev/calypso/internal/accounts"
	"github.com/jmeekerdev/calypso/internal/application"
	"github.com/jmeekerdev/calypso/internal/layout"
	"github.com/jmeekerdev/calypso/internal/policy"
)

func TestOnlyProjectsAreLentAsTheCurrentFolder(t *testing.T) {
	home := t.TempDir() + "/ann"
	if err := os.Mkdir(home, 0o700); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]bool{
		home + "/devel/notes": true, home + "/devel": true, home + "/a/.hidden/b": true, "/srv/notes": true, "/tmp/notes": true, home + "x": true,
		home: false, home + "/..": false, "/": false, "/tmp": false, "": false, "devel": false,
		home + "/.ssh": false, home + "/.config/fish": false, home + "/.": false,
		home + "/devel/notes/.git": false, home + "/devel/notes/.git/hooks": false, "/srv/.git": false,
		"/etc/nixos": false, "/run/user/1000": false, "/nix/x": false, "/usr/src": false, "/proc/1": false, "/dev/shm": false, "/sys/x": false,
		layout.ApplicationHome: false, layout.ApplicationHome + "/x": false,
	} {
		if err := checkCurrent(home, path); (err == nil) != want {
			t.Errorf("%q: %v", path, err)
		}
	}
	if checkCurrent("/none/ann", "/srv/notes") == nil {
		t.Error("nobody knows where this home is")
	}
}

func TestTheCurrentFolderNeedsThePermission(t *testing.T) {
	ann := accounts.User{Home: t.TempDir()}
	path := ann.Home + "/notes"
	permitted := policy.Application{Permissions: []policy.Permission{policy.CurrentFolder}}
	for _, tc := range []struct {
		name    string
		p       policy.Application
		folder  *application.Folder
		want    string
		problem bool
	}{
		{"without", policy.Application{}, &application.Folder{Path: path}, "", false},
		{"without, in the home", policy.Application{}, &application.Folder{Path: ann.Home}, "", false},
		{"without, and with a problem", policy.Application{}, &application.Folder{Problem: "x"}, "", false},
		{"with", permitted, &application.Folder{Path: path}, path, false},
		{"with, in the home", permitted, &application.Folder{Path: ann.Home}, "", true},
		{"with a problem", permitted, &application.Folder{Path: path, Problem: "x"}, "", true},
		{"with, but no folder", permitted, nil, "", true},
	} {
		if got, err := current(ann, tc.p, tc.folder); got != tc.want || (err != nil) != tc.problem {
			t.Errorf("%s: got %q, %v", tc.name, got, err)
		}
	}
	if got := spec(permitted, application.Request{}, places{folder: path}).Home; got != path {
		t.Errorf("it starts in %q", got)
	}
	if got := spec(permitted, application.Request{}, places{}).Home; got != layout.ApplicationHome {
		t.Errorf("without a folder, it starts in %q", got)
	}
}

func TestFilesInTheCurrentFolderAreNotLentTwice(t *testing.T) {
	r := application.Request{Arguments: []string{"a.txt", "link/b", "../c", "file:///p/notes/a.txt", "."}, Files: []application.Argument{
		{Index: 0, Path: "/p/notes/a.txt"}, {Index: 1, Path: "/p/notes/real/b"}, {Index: 2, Path: "/p/c"},
		{Index: 3, Path: "/p/notes/a.txt", Link: true}, {Index: 4, Path: "/p/notes"},
	}}
	got, err := translate(r, "/p/notes")
	want := []string{"a.txt", "/p/notes/real/b", application.Inside("/p/c"), "file:///p/notes/a.txt", "."}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("got %q, %v", got, err)
	}
	files := make([]*os.File, application.Streams+len(r.Files)+2)
	for i := range files {
		var err error
		if files[i], err = os.Open(os.DevNull); err != nil {
			t.Fatal(err)
		}
	}
	defer application.CloseAll(files)
	a := start{request: r, folder: "/p/notes"}
	a.take(files)
	if len(a.request.Files) != 1 || a.request.Files[0].Path != "/p/c" || !slices.Equal(a.named, files[5:6]) || !slices.Equal(a.current, files[8:]) {
		t.Errorf("got %+v", a)
	}
	a = start{request: r}
	if a.take(files); len(a.request.Files) != 5 || !slices.Equal(a.named, files[3:8]) {
		t.Errorf("without the folder: %+v", a)
	}
}

func TestTheCurrentFolderBelongsToItsUser(t *testing.T) {
	folder, err := os.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = folder.Close() }()
	if err := belongs(folder, uint32(os.Getuid())); err != nil {
		t.Error(err)
	}
	if belongs(folder, uint32(os.Getuid())+1) == nil {
		t.Error("it is lent to somebody else")
	}
}
