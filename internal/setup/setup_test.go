package setup_test

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/jmeekerdev/calypso/internal/policy"
	"github.com/jmeekerdev/calypso/internal/setup"
)

const starter = "/usr/bin/calypso-run"

// machine is a directory with the files of a whole system.
type machine struct {
	*testing.T
	root     string
	messages []string
}

func newMachine(t *testing.T) *machine {
	m := &machine{T: t, root: t.TempDir()}
	m.install("base", "", nil)
	m.install("notes", "", map[string]string{
		"usr/bin/notes":                                    "",
		"usr/lib/notes/search":                             "",
		"usr/share/applications/org.Notes.desktop":         "[Desktop Entry]\nName=Notes\nExec=/usr/lib/notes/notes %U\n",
		"usr/share/applications/old/broken.desktop":        "[Desktop Entry]\nName=Broken\nExec=/bin/sh -c notes\n",
		"usr/share/dbus-1/services/org.Notes.service":      "[D-BUS Service]\nName=org.Notes\nExec=/usr/bin/notes --service\nSystemdService=notes.service\n",
		"usr/share/dbus-1/services/org.Notes.Find.service": "[D-BUS Service]\nName=org.Notes.Find\nExec=/usr/lib/notes/search\n",
		"usr/lib/systemd/user/notes.service":               "[Service]\nExecStart=/usr/bin/notes --service\n",
	})
	return m
}

func (m *machine) write(path, content string) {
	m.Helper()
	path = filepath.Join(m.root, path)
	if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o755), os.WriteFile(path, []byte(content), 0o600)); err != nil {
		m.Fatal(err)
	}
}

func (m *machine) link(path, target string) {
	m.Helper()
	path = filepath.Join(m.root, path)
	if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o755), os.RemoveAll(path), os.Symlink(target, path)); err != nil {
		m.Fatal(err)
	}
}

func (m *machine) remove(path string) {
	m.Helper()
	if err := os.RemoveAll(filepath.Join(m.root, path)); err != nil {
		m.Fatal(err)
	}
}

func (m *machine) install(name, provides string, files map[string]string) {
	m.Helper()
	database := "var/lib/pacman/local/" + name + "-1-1/"
	list := "%FILES%\nusr/\nusr/bin/\n"
	for path, content := range files {
		m.write(path, content)
		list += path + "\n"
	}
	m.write(database+"desc", "%NAME%\n"+name+"\n\n%PROVIDES%\n"+provides+"\n\n")
	m.write(database+"files", list)
}

func (m *machine) configure(name, content string) {
	m.write("etc/calypso/applications/"+name+".json", content)
}

func (m *machine) run() error {
	m.messages = nil
	return setup.Run(m.root, func(format string, args ...any) {
		m.messages = append(m.messages, fmt.Sprintf(format, args...))
	})
}

func (m *machine) mustRun() {
	m.Helper()
	if err := m.run(); err != nil {
		m.Fatal(err)
	}
}

func (m *machine) policy() policy.Policy {
	m.Helper()
	p, err := policy.Load(filepath.Join(m.root, "etc/calypso/policy.json"))
	if err != nil {
		m.Fatal(err)
	}
	return p
}

// expect compares a file, or the target of a link. An empty text stands for no file at all.
func (m *machine) expect(path, want string) {
	m.Helper()
	path = filepath.Join(m.root, path)
	got, err := os.Readlink(path)
	if err != nil {
		var data []byte
		data, err = os.ReadFile(path)
		got = string(data)
	}
	if want == "" {
		if !errors.Is(err, fs.ErrNotExist) {
			m.Errorf("%s is still there: %q, %v", path, got, err)
		}
		return
	}
	if err != nil || !strings.HasSuffix(got, want) {
		m.Errorf("%s has %q, %v, want %q", path, got, err, want)
	}
}

func (m *machine) said(part string) bool {
	return slices.ContainsFunc(m.messages, func(message string) bool { return strings.Contains(message, part) })
}

// local lists all files in /usr/local.
func (m *machine) local() (found []string) {
	m.Helper()
	err := filepath.WalkDir(filepath.Join(m.root, "usr/local"), func(path string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			found = append(found, path)
		}
		return err
	})
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		m.Fatal(err)
	}
	return found
}

func TestEverythingOfAnApplicationLeadsToTheStarter(t *testing.T) {
	m := newMachine(t)
	m.configure("notes", `{"package": "notes"}`)
	m.mustRun()

	m.expect("usr/local/bin/notes", starter)
	m.expect("usr/local/share/applications/org.Notes.desktop", "[Desktop Entry]\nName=Notes\nExec=/usr/local/bin/notes %U\n")
	m.expect("usr/local/share/applications/old/broken.desktop", "\nHidden=true\n")
	m.expect("usr/local/share/dbus-1/services/org.Notes.service", "Name=org.Notes\nExec=/usr/local/bin/notes --service\n")
	m.expect("usr/local/share/dbus-1/services/org.Notes.Find.service", "Name=org.Notes.Find\nExec=/usr/bin/false\n")
	if data, err := os.ReadFile(filepath.Join(m.root, "usr/local/lib/systemd/user/notes.service")); err != nil || strings.Contains(string(data), "Exec") {
		t.Errorf("the user service has %q, %v", data, err)
	}
	for _, name := range []string{"broken.desktop", "org.Notes.Find.service", "notes.service"} {
		if !m.said(name) {
			t.Errorf("said nothing about %s: %q", name, m.messages)
		}
	}
	m.mustRun()
	if len(m.messages) > 0 {
		t.Errorf("a second run without changes said %q", m.messages)
	}
}

func TestThePolicyHasAllOptions(t *testing.T) {
	m := newMachine(t)
	m.configure("notes", `{"package": "notes", "permissions": ["network.client"], "localPorts": [80], "tools": ["base"]}`)
	m.mustRun()
	p := m.policy()
	if len(p.Applications) != 1 {
		t.Fatalf("got %+v", p)
	}
	a := p.Applications[0]
	if a.Name != "notes" || !slices.Equal(a.Packages, []string{"notes", "base"}) || !a.Allows(policy.NetworkClient) || !slices.Equal(a.LocalPorts, []uint16{80}) || a.Tools != nil {
		t.Errorf("got %+v", a)
	}
	for _, path := range []string{"bin/notes", "share/applications/org.Notes.desktop", "share/dbus-1/services/org.Notes.service"} {
		m.expect(filepath.Join(a.Package, path), "/usr/"+path)
	}
}

func TestOnlyOurOwnFilesGoAway(t *testing.T) {
	m := newMachine(t)
	m.configure("notes", `{"package": "notes"}`)
	m.mustRun()
	others := map[string]string{"usr/local/bin/other": "script", "usr/local/share/applications/other.desktop": "[Desktop Entry]\n", "usr/local/share/icons/x": "x"}
	for path, content := range others {
		m.write(path, content)
	}
	m.remove("etc/calypso/applications/notes.json")
	m.mustRun()
	for path, content := range others {
		m.expect(path, content)
	}
	if found := m.local(); len(found) != len(others) {
		t.Errorf("left %q", found)
	}
	if p := m.policy(); len(p.Applications) != 0 {
		t.Errorf("got %+v", p)
	}
	m.expect("var/lib/calypso/packages/notes/bin/notes", "")
}

func TestFilesOfOthersStayAndAreReported(t *testing.T) {
	m := newMachine(t)
	m.configure("notes", `{"package": "notes"}`)
	m.write("usr/local/bin/notes", "script")
	if err := m.run(); err == nil || !strings.Contains(err.Error(), "/usr/local/bin/notes") {
		t.Errorf("got %v", err)
	}
	m.expect("usr/local/bin/notes", "script")
	m.expect("usr/local/share/applications/org.Notes.desktop", "%U\n")
}

func TestPackagesComeAndGo(t *testing.T) {
	m := newMachine(t)
	m.configure("notes", `{"package": "notes"}`)
	m.configure("later", `{"package": "later", "tools": ["helper"]}`)
	m.mustRun()
	if !m.said("later") || len(m.policy().Applications) != 1 {
		t.Errorf("said %q", m.messages)
	}
	m.install("later", "", map[string]string{"usr/bin/later": "", "etc/xdg/autostart/later.desktop": ""})
	m.mustRun()
	m.expect("usr/local/bin/later", starter)
	if !m.said("helper") || !m.said("/etc/xdg/autostart/later.desktop") {
		t.Errorf("said %q", m.messages)
	}
	m.remove("var/lib/pacman/local/later-1-1")
	m.mustRun()
	m.expect("usr/local/bin/later", "")
	m.expect("usr/local/bin/notes", starter)
}

func TestWrongConfigurationsChangeNothing(t *testing.T) {
	for name, content := range map[string]string{
		"no JSON":                      `{`,
		"two values":                   `{"package": "notes"} {}`,
		"an unknown option":            `{"package": "notes", "permission": []}`,
		"no package":                   `{}`,
		"an unknown permission":        `{"package": "notes", "permissions": ["everything"]}`,
		"a bad tool":                   `{"package": "notes", "tools": ["../x"]}`,
		"tools of nix develop":         `{"package": "notes", "permissions": ["tools.develop"]}`,
		"the same package for someone": `{"package": "notes", "users": ["alice"]}`,
	} {
		m := newMachine(t)
		m.configure("notes", `{"package": "notes"}`)
		m.mustRun()
		m.remove("usr/local/bin/notes")
		m.configure("other", content)
		if err := m.run(); err == nil || !strings.Contains(err.Error(), "other") {
			t.Errorf("%s: got %v", name, err)
		}
		m.expect("usr/local/bin/notes", "")
		if len(m.policy().Applications) != 1 {
			t.Errorf("%s: the policy has changed", name)
		}
	}
}

func TestOtherFilesInTheConfigurationAreReported(t *testing.T) {
	m := newMachine(t)
	m.write("etc/calypso/applications/notes.jsn", `{"package": "notes"}`)
	if err := m.run(); err == nil || !strings.Contains(err.Error(), "notes.jsn") {
		t.Errorf("got %v", err)
	}
}

func TestPeopleCanHaveTheSamePackageWithOtherPermissions(t *testing.T) {
	m := newMachine(t)
	m.configure("notes-alice", `{"package": "notes", "users": ["alice"]}`)
	m.configure("notes-bob", `{"package": "notes", "users": ["bob"], "permissions": ["network.client"]}`)
	m.mustRun()
	if len(m.policy().Applications) != 2 {
		t.Errorf("got %+v", m.policy())
	}
}

func TestPackagesWithoutProgramsAreRefused(t *testing.T) {
	m := newMachine(t)
	m.configure("base", `{"package": "base"}`)
	m.configure("notes", `{"package": "notes"}`)
	if err := m.run(); err == nil || !strings.Contains(err.Error(), "no programs") {
		t.Errorf("got %v", err)
	}
	m.expect("usr/local/bin/notes", starter)
}

func TestSoundNeedsTheRulesForWirePlumber(t *testing.T) {
	m := newMachine(t)
	m.configure("notes", `{"package": "notes", "permissions": ["audio.playback"]}`)
	m.install("pipewire-pulse", "", map[string]string{"usr/bin/pipewire-pulse": ""})
	m.install("another-manager", "pipewire-session-manager", nil)
	if err := m.run(); err == nil || !strings.Contains(err.Error(), "WirePlumber") {
		t.Errorf("got %v", err)
	}
	if len(m.policy().Applications) != 0 {
		t.Error("the application could start")
	}
	m.expect("usr/local/bin/notes", starter)

	m.install("wireplumber", "pipewire-session-manager", nil)
	m.mustRun()
	p := m.policy()
	if len(p.Applications) != 1 || p.SoundServer.Path != "/usr/bin/pipewire-pulse" || !slices.Equal(p.SoundServer.Packages, []string{"pipewire-pulse"}) {
		t.Errorf("got %+v", p)
	}
}

func TestRemovingLeavesOnlyFilesOfOthers(t *testing.T) {
	m := newMachine(t)
	m.configure("notes", `{ "package": "notes" }`)
	m.write("usr/local/bin/other", "")
	m.write("var/lib/calypso/data/1000/notes/note", "")
	m.mustRun()
	// The second time, there is nothing left to remove.
	for range 2 {
		if err := setup.Remove(m.root); err != nil {
			t.Fatal(err)
		}
	}
	if found := m.local(); !slices.Equal(found, []string{filepath.Join(m.root, "usr/local/bin/other")}) {
		t.Errorf("still there: %v", found)
	}
	for path, want := range map[string]bool{
		"etc/calypso/policy.json":              false,
		"var/lib/calypso/packages":             false,
		"etc/calypso/applications/notes.json":  true,
		"var/lib/calypso/data/1000/notes/note": true,
	} {
		if _, err := os.Lstat(filepath.Join(m.root, path)); (err == nil) != want {
			t.Errorf("%s: %v, but it should exist: %t", path, err, want)
		}
	}
}

func TestMenuEntriesFindTheProgramBehindALink(t *testing.T) {
	m := newMachine(t)
	m.install("chat", "", map[string]string{
		"usr/bin/chat": "", "usr/bin/chat-stable": "", "opt/chat/Chat": "", "opt/chat/helper": "",
		"usr/share/applications/chat.desktop":   "[Desktop Entry]\nExec=/opt/chat/Chat %U\n",
		"usr/share/applications/python.desktop": "[Desktop Entry]\nExec=/usr/bin/python x\n",
	})
	m.link("usr/bin/chat", "chat-stable")
	m.link("usr/bin/chat-stable", "../../opt/chat/Chat")
	m.configure("chat", `{"package": "chat"}`)
	m.mustRun()
	m.expect("usr/local/share/applications/chat.desktop", "Exec=/usr/local/bin/chat %U\n")
	m.expect("usr/local/share/applications/python.desktop", "Hidden=true\n")
	m.expect("usr/local/bin/Chat", "")
	m.expect("var/lib/calypso/packages/chat/bin/chat", "/usr/bin/chat")
}

func TestProgramsInOptGetACommand(t *testing.T) {
	m := newMachine(t)
	m.install("music", "", map[string]string{
		"opt/My Music/music": "", "opt/My Music/helper": "", "opt/My Music/other/music": "", "opt/My Music/notes": "",
		"usr/share/applications/music.desktop":     "[Desktop Entry]\nExec=\"/opt/My Music/music\" %U\n",
		"usr/share/applications/other.desktop":     "[Desktop Entry]\nExec=\"/opt/My Music/other/music\"\n",
		"usr/share/applications/notes.desktop":     "[Desktop Entry]\nExec=\"/opt/My Music/notes\"\n",
		"usr/share/applications/stranger.desktop":  "[Desktop Entry]\nExec=/opt/stranger/run\n",
		"usr/share/dbus-1/services/a.Help.service": "[D-BUS Service]\nName=a.Help\nExec=\"/opt/My Music/helper\" --bus\n",
	})
	m.configure("music-alice", `{"package": "music", "users": ["alice"]}`)
	m.configure("music-bob", `{"package": "music", "users": ["bob"]}`)
	m.mustRun()
	for _, name := range []string{"music", "helper"} {
		m.expect("usr/local/bin/"+name, starter)
		m.expect("var/lib/calypso/packages/music-alice/bin/"+name, "/opt/My Music/"+name)
		m.expect("var/lib/calypso/packages/music-bob/bin/"+name, "/opt/My Music/"+name)
	}
	m.expect("usr/local/share/applications/music.desktop", "Exec=/usr/local/bin/music %U\n")
	m.expect("usr/local/share/dbus-1/services/a.Help.service", "Exec=/usr/local/bin/helper --bus\n")
	// The first has the name of another program, the second belongs to another package, and the third is a command already.
	for _, name := range []string{"other", "stranger", "notes"} {
		m.expect("usr/local/share/applications/"+name+".desktop", "Hidden=true\n")
	}
	m.expect("usr/local/bin/run", "")
	m.expect("usr/local/bin/notes", "")
}

func TestTwoPackagesCannotShareACommand(t *testing.T) {
	m := newMachine(t)
	for _, name := range []string{"first", "second"} {
		m.install(name, "", map[string]string{
			"opt/" + name + "/start":                      "",
			"usr/share/applications/" + name + ".desktop": "[Desktop Entry]\nExec=/opt/" + name + "/start\n",
		})
		m.configure(name, `{"package": "`+name+`"}`)
	}
	if err := m.run(); err == nil || !strings.Contains(err.Error(), "second") {
		t.Errorf("got %v", err)
	}
	m.expect("usr/local/share/applications/first.desktop", "Exec=/usr/local/bin/start\n")
	// Nothing isolates it, so nothing of it may start.
	m.expect("usr/local/share/applications/second.desktop", "Hidden=true\n")
}
