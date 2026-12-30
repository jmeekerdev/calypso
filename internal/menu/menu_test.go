package menu

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o755), os.WriteFile(path, []byte(text), 0o600)); err != nil {
		t.Fatal(err)
	}
}

func entry(name, exec, types string) string {
	return "[Desktop Entry]\nType=Application\nName=" + name + "\nName[de]=x\nExec=" + exec + "\nMimeType=" + types + "\n[Desktop Action x]\nName=other\n"
}

func ids(entries []Entry) string {
	var list []string
	for _, e := range entries {
		list = append(list, strings.TrimSuffix(e.ID, ".desktop"))
	}
	return strings.Join(list, " ")
}

func TestEntriesOfPeopleHideThoseOfTheSystem(t *testing.T) {
	own, shared := t.TempDir(), t.TempDir()
	write(t, own+"/web.desktop", entry("Own Web", "web %u", "x-scheme-handler/https;"))
	write(t, own+"/gone.desktop", "[Desktop Entry]\nHidden=true\n")
	write(t, shared+"/web.desktop", entry("Web", "web", ""))
	write(t, shared+"/gone.desktop", entry("Gone", "gone", ""))
	write(t, shared+"/kde/edit.desktop", entry("Edit", "edit %F", "text/plain;"))
	write(t, shared+"/top.desktop", entry("Top", "top", "")+"[Desktop Entry]\nTerminal=true\n")
	write(t, shared+"/broken.desktop", entry("Broken", `"broken`, ""))
	entries := Read([]string{own, shared, "/missing"})
	if ids(entries) != "kde-edit web" || entries[1].Name != "Own Web" || entries[1].Program() != "web" {
		t.Errorf("got %+v", entries)
	}
}

func TestCommandsGetTheirTarget(t *testing.T) {
	for exec, want := range map[string]string{
		`web --new %u`: "web|--new|a b", `web %U --x`: "web|a b|--x", `web`: "web|a b", `"/opt/my web" "100%%" "\$x" %i %c %f`: "/opt/my web|100%|$x|a b", `web ""`: "web||a b",
	} {
		if got, err := (Entry{command: exec}).Command("a b"); err != nil || strings.Join(got, "|") != want {
			t.Errorf("%s: got %q, %v", exec, got, err)
		}
	}
	if got, err := (Entry{command: "web %u"}).Command(""); err != nil || !slices.Equal(got, []string{"web"}) {
		t.Errorf("got %q, %v", got, err)
	}
	if _, err := (Entry{}).Command(""); err == nil {
		t.Error("nothing can be started")
	}
}

func TestDefaultsComeFirst(t *testing.T) {
	entries := []Entry{
		{ID: "a.desktop", Types: []string{"image/png"}}, {ID: "b.desktop", Types: []string{"image/png"}}, {ID: "c.desktop"}, {ID: "d.desktop", Types: []string{"text/plain"}},
	}
	own, shared := filepath.Join(t.TempDir(), "config/mimeapps.list"), filepath.Join(t.TempDir(), "mimeapps.list")
	write(t, shared, "[Default Applications]\nimage/png=b.desktop\n[Added Associations]\nimage/png=c.desktop;\ntext/html=c.desktop\n")
	check := func(kind, want string, wantDefault bool) {
		t.Helper()
		if got, hasDefault := Handlers(entries, []string{own, shared}, kind); ids(got) != want || hasDefault != wantDefault {
			t.Errorf("%s: got %s, %v", kind, ids(got), hasDefault)
		}
	}
	check("image/png", "b c a", true)
	check("text/html", "c d", false)
	check("video/mp4", "", false)
	for _, id := range []string{"a.desktop", "c.desktop"} {
		if err := SetDefault(own, "image/png", id); err != nil {
			t.Fatal(err)
		}
	}
	check("image/png", "c b a", true)
	write(t, own, "# mine\n[Added Associations]\nx/y=z\n[Default Applications]\ntext/html = d.desktop\nimage/png=b.desktop\n[Removed Associations]\nimage/png=a.desktop\n")
	if err := SetDefault(own, "text/html", "c.desktop"); err != nil {
		t.Fatal(err)
	}
	check("text/html", "c d", true)
	check("image/png", "b c", true)
	if data, err := os.ReadFile(own); err != nil || !strings.HasPrefix(string(data), "# mine\n[Added Associations]\nx/y=z\n") {
		t.Errorf("the rest is lost: %s, %v", data, err)
	}
	if SetDefault(own, "x\ny", "a") == nil {
		t.Error("wrote another line")
	}
}

func TestTypesFollowNamesAndContent(t *testing.T) {
	for _, tc := range []struct{ name, start, want string }{
		{"a.PNG", "", "image/png"}, {"README", "text ä\xc3", "text/plain"}, {"x.unknown", "\x00\x01", "application/octet-stream"}, {"y", "\xff\xfe\xfd\xfc\xfb", "application/octet-stream"},
	} {
		if got := TypeOf(tc.name, []byte(tc.start)); got != tc.want {
			t.Errorf("%s: %s", tc.name, got)
		}
	}
}

func TestOurEntriesComeBeforeThoseOfPackages(t *testing.T) {
	environment := map[string]string{"HOME": "/home/alice"}
	got := Directories(func(name string) string { return environment[name] })
	want := []string{"/home/alice/.local/share/applications", "/usr/local/share/applications", "/usr/share/applications"}
	if !slices.Equal(got, want) {
		t.Errorf("got %q", got)
	}
}
