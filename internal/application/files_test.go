package application

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"syscall"
	"testing"
)

func write(t *testing.T, path string) string {
	t.Helper()
	if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o755), os.WriteFile(path, nil, 0o600)); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestFilesAmongArgumentsAreFound(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	note, sub := write(t, dir+"/my note.txt"), filepath.Dir(write(t, dir+"/sub/x"))
	if err := errors.Join(os.Symlink(note, "link"), syscall.Mkfifo("pipe", 0o600)); err != nil {
		t.Fatal(err)
	}
	named, files, err := Named([]string{"my note.txt", "-o", "sub", "sub/", ".", "link", Link(note), "https://my note.txt", "missing", "pipe", "/usr/bin/env", "", "file://elsewhere" + note})
	CloseAll(files)
	want := []Argument{{0, note, false}, {3, sub, false}, {4, dir, false}, {5, note, false}, {6, note, true}}
	if err != nil || !slices.Equal(named, want) || len(files) != len(want) {
		t.Errorf("got %+v, %v", named, err)
	}
}

func TestLinksDoNotLeadElsewhere(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	write(t, dir+"/real/file")
	if err := os.Symlink("real", dir+"/link"); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]bool{"/real/file": true, "/real": true, "/link/file": false, "/link": false, "/real/../real/file": false, "/none": false} {
		file, err := OpenOwn(dir + path)
		if (err == nil) != want {
			t.Errorf("%s: %v", path, err)
		}
		if err == nil {
			_ = file.Close()
		}
	}
	if _, err := OpenOwn("real/file"); err == nil {
		t.Error("opened an incomplete path")
	}
}

func TestPathsInsideLeadBack(t *testing.T) {
	files := []string{"/home/ann/a b.txt", "/home/ann/project"}
	for _, tc := range []struct{ inside, want string }{
		{Inside(files[0]), files[0]}, {Inside(files[1]) + "/src/x", "/home/ann/project/src/x"}, {Inside(files[1]) + "s", ""}, {"/home/user/x", ""},
	} {
		if got, found := Outside(tc.inside, files); got != tc.want || found != (tc.want != "") {
			t.Errorf("%s leads to %q", tc.inside, got)
		}
	}
	if got, found := Within("/home/ann/project/src/x", files); got != Inside(files[1])+"/src/x" || !found {
		t.Errorf("something in a directory is at %q", got)
	}
	if got, found := Within("/home/ann/projects", files); found {
		t.Errorf("something else is at %q", got)
	}
	if filepath.Base(Inside(files[0])) != "a b.txt" || filepath.Dir(Inside("/a/x")) == filepath.Dir(Inside("/b/x")) {
		t.Error("the places inside are wrong")
	}
	if path, ok := FromLink(Link(files[0])); !ok || path != files[0] {
		t.Errorf("the link leads to %q", path)
	}
}
