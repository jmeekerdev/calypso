package pacman_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/jmeekerdev/calypso/internal/pacman"
)

// installed writes a database like that of pacman. Each package has its fields, and then its files.
func installed(t *testing.T, packages map[string][2]string) string {
	t.Helper()
	database := t.TempDir()
	if err := os.WriteFile(filepath.Join(database, "ALPM_DB_VERSION"), []byte("9\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, content := range packages {
		directory := filepath.Join(database, name+"-1.0-1")
		if err := os.Mkdir(directory, 0o700); err != nil {
			t.Fatal(err)
		}
		description := "%NAME%\n" + name + "\n\n%VERSION%\n1.0-1\n\n" + content[0]
		files := ""
		if content[1] != "" {
			files = "%FILES%\n" + strings.Join(strings.Fields(content[1]), "\n") + "\n\n%BACKUP%\nusr/share/backup\tabc\n"
		}
		for file, text := range map[string]string{"desc": description, "files": files} {
			if err := os.WriteFile(filepath.Join(directory, file), []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	return database
}

func examples(t *testing.T) string {
	t.Helper()
	return installed(t, map[string][2]string{
		"base":    {"%DEPENDS%\nshell\n", ""},
		"shell":   {"", "usr/ usr/bin/ usr/bin/sh"},
		"editor":  {"%DEPENDS%\nlibtext>=2\nlibdraw.so=1-64\nmissing\n", "usr/ usr/bin/ usr/bin/editor usr/share/ usr/share/editor/ usr/share/editor/icon"},
		"libtext": {"%PROVIDES%\nlibtext.so=2-64\n", "usr/ usr/lib/ usr/lib/libtext.so"},
		"draw":    {"%PROVIDES%\nlibdraw.so=1-64\ndriver\n", "usr/ usr/lib/ usr/lib/libdraw.so"},
		"card":    {"%PROVIDES%\ndriver\n", "usr/ usr/lib/ usr/lib/card.so"},
		"game":    {"%DEPENDS%\nlibtext\n", "etc/ etc/game usr/ usr/bin/ usr/bin/game usr/share/ usr/share/game/ usr/share/game/levels/ usr/share/game/levels/1 usr/lib/ usr/lib/game.so"},
	})
}

func TestOnlyFilesOfNeededPackagesStay(t *testing.T) {
	database := examples(t)
	for _, tc := range []struct{ packages, optional, want string }{
		{"editor", "", "/usr/bin/game /usr/lib/card.so /usr/lib/game.so /usr/share/game"},
		{"editor game", "", "/usr/lib/card.so"},
		{"shell", "", "/usr/bin/editor /usr/bin/game /usr/lib /usr/share"},
		{"editor", "driver unknown", "/usr/bin/game /usr/lib/game.so /usr/share/game"},
	} {
		got, err := pacman.Look(database, strings.Fields(tc.packages), strings.Fields(tc.optional))
		if want := strings.Fields(tc.want); err != nil || !slices.Equal(got.Hidden, want) || got.Shown != nil {
			t.Errorf("for %q and %q: got %q, %v", tc.packages, tc.optional, got, err)
		}
	}
}

func TestOnlyWhatNeededPackagesHaveInOptIsShown(t *testing.T) {
	database := installed(t, map[string][2]string{
		"base":    {},
		"browser": {"%DEPENDS%\ncodecs\n", "opt/ opt/vendor/ opt/vendor/browser/ opt/vendor/browser/run opt/vendor/licenses/ opt/vendor/licenses/browser"},
		"maps":    {"", "opt/ opt/vendor/ opt/vendor/maps/ opt/vendor/maps/run opt/vendor/licenses/ opt/vendor/licenses/maps"},
		"codecs":  {"", "opt/ opt/codecs/ opt/codecs/lib/ opt/codecs/lib/a.so"},
		"chat":    {"", "opt/chat/chat opt/chat-link usr/bin/chat"},
		"nothing": {"", "opt/"},
	})
	for packages, want := range map[string]string{
		"browser":      "/opt/codecs /opt/vendor/browser /opt/vendor/licenses/browser",
		"browser maps": "/opt/codecs /opt/vendor",
		"chat":         "/opt/chat /opt/chat-link",
		"nothing":      "",
	} {
		got, err := pacman.Look(database, strings.Fields(packages), nil)
		if err != nil || !slices.Equal(got.Shown, strings.Fields(want)) {
			t.Errorf("for %q: got %q, %v", packages, got.Shown, err)
		}
	}
}

func TestNothingIsShownWithoutTheTruth(t *testing.T) {
	complete := examples(t)
	without := func(path string) string {
		database := examples(t)
		if err := os.Remove(filepath.Join(database, path)); err != nil {
			t.Fatal(err)
		}
		return database
	}
	for name, tc := range map[string]struct{ database, packages string }{
		"an unknown package":    {complete, "unknown"},
		"no package":            {complete, ""},
		"no database":           {filepath.Join(complete, "none"), "editor"},
		"no description":        {without("game-1.0-1/desc"), "editor"},
		"no list of files":      {without("game-1.0-1/files"), "editor"},
		"a path that leads out": {installed(t, map[string][2]string{"base": {}, "editor": {"", "usr/../etc/x"}}), "editor"},
		"no base":               {installed(t, map[string][2]string{"editor": {"", "usr/bin/editor"}}), "editor"},
	} {
		if got, err := pacman.Look(tc.database, strings.Fields(tc.packages), nil); err == nil {
			t.Errorf("%s: got %q", name, got)
		}
	}
}

func TestPackagesTellWhatTheyHave(t *testing.T) {
	all, err := pacman.Load(examples(t))
	if err != nil {
		t.Fatal(err)
	}
	if !all.Has("draw") || all.Has("driver") || !all.Provides("draw") || !all.Provides("driver") || all.Provides("unknown") {
		t.Error("mixed up packages and what they stand for")
	}
	if got, want := all.Files("game"), strings.Fields("/etc/game /usr/bin/game /usr/share/game/levels/1 /usr/lib/game.so"); !slices.Equal(got, want) {
		t.Errorf("got %q", got)
	}
	if got := all.Files("unknown"); got != nil {
		t.Errorf("got %q", got)
	}
}
