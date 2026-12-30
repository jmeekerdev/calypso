package application

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestTheCurrentFolderHasItsRealPath(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(os.Mkdir(dir+"/project", 0o700), os.Symlink("project", dir+"/link")); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir + "/link")
	folder, files := Current()
	defer CloseAll(files)
	if folder.Path != dir+"/project" || folder.Git || folder.Problem != "" || len(files) != 1 {
		t.Errorf("got %+v and %d files", folder, len(files))
	}
}

func TestGitIsFoundInTheCurrentFolder(t *testing.T) {
	for name, tc := range map[string]struct {
		create  func(path string) error
		git     bool
		problem bool
	}{
		"nothing":  {func(string) error { return nil }, false, false},
		"a folder": {func(path string) error { return os.Mkdir(path, 0o700) }, true, false},
		"a file":   {func(path string) error { return os.WriteFile(path, nil, 0o600) }, true, false},
		// It could lead anywhere, and be replaced by something else.
		"a link": {func(path string) error { return os.Symlink("/etc", path) }, false, true},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if err := tc.create(dir + "/.git"); err != nil {
				t.Fatal(err)
			}
			t.Chdir(dir)
			folder, files := Current()
			defer CloseAll(files)
			if folder.Git != tc.git || (folder.Problem != "") != tc.problem || len(files) != folder.Count() {
				t.Errorf("got %+v and %d files", folder, len(files))
			}
		})
	}
	if (*Folder)(nil).Count() != 0 {
		t.Error("no folder has files")
	}
}

func TestAFolderThatIsGoneIsAProblem(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "gone")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	if err := os.Remove(dir); err != nil {
		t.Fatal(err)
	}
	if folder, files := Current(); folder.Problem == "" || len(files) != 0 {
		t.Errorf("got %+v and %d files", folder, len(files))
	}
}
