package setup

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/jmeekerdev/calypso/internal/pacman"
	"github.com/jmeekerdev/calypso/internal/policy"
	"github.com/jmeekerdev/calypso/internal/wrap"
)

// Directories of packages, and those in which ours come first.
const (
	system = "/usr"
	local  = "/usr/local"

	programs     = "bin"
	menuEntries  = "share/applications"
	busServices  = "share/dbus-1/services"
	userServices = "lib/systemd/user"
	autostart    = "/etc/xdg/autostart"
)

// mark is the first line of our files, by which they are recognized later.
const mark = "# Created by calypso-setup, which replaces and removes this file.\n"

const soundServer = "pipewire-pulse"

// file is one that we create, as a link or with a text.
type file struct {
	link, text string
	// note says why the original is replaced by something that does nothing.
	note string
}

// plan is what the machine should have.
type plan struct {
	root     string
	packages pacman.Packages
	policy   policy.Policy
	// files are those in /usr/local, and originals those by which the daemon recognizes applications.
	files, originals map[string]file
	// claimed are commands for programs in /opt that had none.
	claimed map[string]string
	// notes are for the user to know, and problems have to be solved.
	notes    []string
	problems []error
}

func newPlan(root string, packages pacman.Packages, applications []policy.Application) *plan {
	p := &plan{root: root, packages: packages, files: map[string]file{}, originals: map[string]file{}, claimed: map[string]string{}}
	p.policy.Applications = []policy.Application{}
	for _, a := range applications {
		p.add(a)
	}
	server := path.Join(system, programs, soundServer)
	if slices.Contains(packages.Files(soundServer), server) {
		p.policy.SoundServer = policy.Program{Path: server, Packages: []string{soundServer}}
	}
	return p
}

func (p *plan) note(format string, args ...any) {
	p.notes = append(p.notes, fmt.Sprintf(format, args...))
}

func (p *plan) problem(format string, args ...any) {
	p.problems = append(p.problems, fmt.Errorf(format, args...))
}

func (p *plan) add(a policy.Application) {
	original := a.Packages[0]
	if !p.packages.Has(original) {
		p.note("%s is left out, because the package %s is not installed", a.Name, original)
		return
	}
	for _, tool := range a.Packages[1:] {
		if !p.packages.Provides(tool) {
			p.note("%s cannot start, because the package %s is not installed", a.Name, tool)
		}
	}
	files := p.packages.Files(original)
	commands := p.commands(files)
	for name, program := range commands.programs {
		p.files[path.Join(local, programs, name)] = file{link: starter}
		p.originals[path.Join(a.Package, programs, name)] = file{link: program}
	}
	for _, file := range files {
		p.replace(a, file, commands)
	}
	if len(commands.programs) == 0 {
		p.problem("%s cannot start, because the package %s has no programs that could be isolated", a.Name, original)
		return
	}
	if (a.Allows(policy.AudioPlayback) || a.Allows(policy.Microphone)) && p.packages.Provides("pipewire-session-manager") && !p.packages.Has("wireplumber") {
		p.problem("%s cannot start, because only the rules for WirePlumber keep it from recording, and another program manages sound here", a.Name)
		return
	}
	p.policy.Applications = append(p.policy.Applications, a)
}

// replace decides what stands in place of a file of the package.
func (p *plan) replace(a policy.Application, original string, commands commands) {
	inside, _ := strings.CutPrefix(original, system+"/")
	target := path.Join(local, inside)
	switch directory := path.Dir(original); {
	case isMenuEntry(original):
		p.redirect(original, target, commands, func(string) string {
			return "[Desktop Entry]\nType=Application\nName=" + path.Base(original) + "\nHidden=true\n"
		})
	case isBusService(original):
		p.redirect(original, target, commands, func(content string) string {
			return "[D-BUS Service]\nName=" + value(content, "Name") + "\nExec=/usr/bin/false\n"
		})
	case directory == path.Join(system, userServices) && slices.Contains([]string{".service", ".socket", ".timer", ".path"}, path.Ext(original)):
		// systemd refuses units that do not say what they do.
		p.files[target] = file{text: mark, note: original + " would run without isolation, so it cannot start anymore"}
		return
	case directory == autostart:
		p.note("%s starts with the desktop, and could do so without isolation. Turn it off for each user, if it is not needed", original)
		return
	default:
		return
	}
	p.originals[path.Join(a.Package, inside)] = file{link: original}
}

func isMenuEntry(file string) bool {
	return strings.HasPrefix(file, path.Join(system, menuEntries)+"/") && path.Ext(file) == ".desktop"
}

func isBusService(file string) bool {
	return path.Dir(file) == path.Join(system, busServices) && path.Ext(file) == ".service"
}

// redirect leads all commands of a file to the starter. If that is impossible, there is something else that starts nothing.
func (p *plan) redirect(original, target string, commands commands, nothing func(content string) string) {
	content, err := os.ReadFile(filepath.Join(p.root, original))
	if err != nil {
		p.problem("the application may miss something: %w", err)
		return
	}
	changed, err := wrap.Redirect(string(content), path.Join(local, programs), commands.find)
	if err != nil {
		p.files[target] = file{text: mark + nothing(string(content)), note: fmt.Sprintf("%s does nothing anymore: %v", original, err)}
		return
	}
	p.files[target] = file{text: mark + changed}
}

// value returns the first one with a name.
func value(content, name string) string {
	for line := range strings.Lines(content) {
		if key, value, found := strings.Cut(line, "="); found && strings.TrimSpace(key) == name {
			return strings.TrimSpace(value)
		}
	}
	return ""
}
