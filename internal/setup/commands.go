package setup

import (
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/jmeekerdev/calypso/internal/pacman"
	"github.com/jmeekerdev/calypso/internal/wrap"
)

// simpleName needs no quotation marks in menu entries and services.
var simpleName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+-]*$`)

// commands are how people start the programs of a package.
type commands struct {
	// programs has the full path of each by its name, and behind the names of those that links lead to.
	programs, behind map[string]string
}

// find returns the name under which a program is started that a menu entry or a service names.
func (c commands) find(program string) (name string, found bool) {
	clean := path.Clean(program)
	if name, found = c.behind[clean]; found {
		return name, true
	}
	name = path.Base(clean)
	// Some entries start the program behind the one in bin, such as /usr/lib/firefox/firefox.
	inPackage := strings.HasPrefix(clean, system+"/") || strings.HasPrefix(clean, pacman.Optional+"/")
	return name, c.programs[name] == path.Join(system, programs, name) && (program == name || inPackage)
}

// commands finds what is in bin, and programs in /opt that only a menu entry or a service starts.
func (p *plan) commands(files []string) commands {
	c := commands{programs: map[string]string{}, behind: map[string]string{}}
	files = slices.Sorted(slices.Values(files))
	for _, file := range files {
		if path.Dir(file) != path.Join(system, programs) {
			continue
		}
		c.programs[path.Base(file)] = file
		if target := p.follow(file); target != file && c.behind[target] == "" && slices.Contains(files, target) {
			c.behind[target] = path.Base(file)
		}
	}
	p.addOptional(c, files)
	return c
}

// addOptional gives commands to programs in /opt that have none.
func (p *plan) addOptional(c commands, files []string) {
	for _, file := range files {
		if !isMenuEntry(file) && !isBusService(file) {
			continue
		}
		content, err := os.ReadFile(filepath.Join(p.root, file))
		if err != nil {
			continue // It is reported when the file should be replaced.
		}
		for _, program := range wrap.Programs(string(content)) {
			if _, known := c.find(program); !known && slices.Contains(files, program) && p.claim(program) {
				name := path.Base(program)
				c.programs[name], c.behind[program] = program, name
			}
		}
	}
}

// claim reports whether a program in /opt can get a command, which must not replace that of another program.
func (p *plan) claim(program string) bool {
	name := path.Base(program)
	if !strings.HasPrefix(program, pacman.Optional+"/") || !simpleName.MatchString(name) {
		return false
	}
	if _, err := os.Lstat(filepath.Join(p.root, system, programs, name)); !os.IsNotExist(err) {
		return false
	}
	if other, taken := p.claimed[name]; taken {
		return other == program
	}
	p.claimed[name] = program
	return true
}

// follow returns where the links at a path lead in the end. Like the kernel, it gives up after some.
func (p *plan) follow(file string) string {
	for range 10 {
		target, err := os.Readlink(filepath.Join(p.root, file))
		if err != nil {
			break
		}
		if !path.IsAbs(target) {
			target = path.Join(path.Dir(file), target)
		}
		file = path.Clean(target)
	}
	return file
}
