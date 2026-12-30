package wrap

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const starter = "/store/calypso-run"

// sample creates a package from paths and contents.
func sample(t *testing.T, files map[string]string) Package {
	t.Helper()
	root := t.TempDir()
	p := Package{Original: filepath.Join(root, "original"), Starter: starter, New: filepath.Join(root, "new"), Log: t.Logf}
	for name, content := range files {
		path := filepath.Join(p.Original, name)
		content = strings.ReplaceAll(content, "@", p.Original)
		if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o755), os.WriteFile(path, []byte(content), 0o600)); err != nil {
			t.Fatal(err)
		}
	}
	return p
}

func TestNothingLeadsToTheOriginalPrograms(t *testing.T) {
	p := sample(t, map[string]string{
		"bin/notes": "", "bin/.notes-wrapped": "", "libexec/search": "", "share/icons/notes.svg": "", "lib/systemd/user/notes.service": "",
		"share/applications/notes.desktop":         "[Desktop Entry]\nName=Notes\nTryExec=notes\nExec=\"@/bin/notes\" --new %U\n[Desktop Action x]\nExec=@/libexec/notes\n",
		"share/applications/mimeinfo.cache":        "",
		"share/dbus-1/services/org.Notes.service":  "[D-BUS Service]\nExec=@/bin/notes --service\nSystemdService=notes.service",
		"share/dbus-1/services/org.Search.service": "[D-BUS Service]\nExec=@/libexec/search\n",
	})
	if err := p.Create(); err != nil {
		t.Fatal(err)
	}
	if target, err := os.Readlink(filepath.Join(p.New, "bin/notes")); err != nil || target != starter {
		t.Errorf("the program leads to %q, %v", target, err)
	}
	for name, want := range map[string]string{
		"share/applications/notes.desktop":        "[Desktop Entry]\nName=Notes\nTryExec=@/bin/notes\nExec=@/bin/notes --new %U\n[Desktop Action x]\nExec=@/bin/notes\n",
		"share/dbus-1/services/org.Notes.service": "[D-BUS Service]\nExec=@/bin/notes --service\n",
	} {
		got, err := os.ReadFile(filepath.Join(p.New, name))
		if want = strings.ReplaceAll(want, "@", p.New); err != nil || string(got) != want {
			t.Errorf("%s: got %q, %v, want %q", name, got, err, want)
		}
	}
	for _, name := range []string{"bin/.notes-wrapped", "libexec", "lib", "share/dbus-1/services/org.Search.service", "share/applications/mimeinfo.cache"} {
		if _, err := os.Lstat(filepath.Join(p.New, name)); err == nil {
			t.Errorf("%s is still there", name)
		}
	}
	if _, err := os.Stat(filepath.Join(p.New, "share/icons/notes.svg")); err != nil {
		t.Error(err)
	}
}

func TestMenuEntriesThatAvoidTheStarterAreRefused(t *testing.T) {
	for _, command := range []string{"env A=1 notes", "/bin/sh", "@/../notes", "@/libexec/search", "other", "", "notes ~/.secret", "notes file:x"} {
		p := sample(t, map[string]string{"bin/notes": "", "share/applications/notes.desktop": "Exec=" + command + "\n"})
		if err := p.Create(); err == nil {
			t.Errorf("accepted %q", command)
		}
	}
}

func TestPackagesNeedPrograms(t *testing.T) {
	if sample(t, map[string]string{"share/icons/a": ""}).Create() == nil || sample(t, map[string]string{"bin/.hidden": ""}).Create() == nil {
		t.Error("replaced a package without programs")
	}
}
