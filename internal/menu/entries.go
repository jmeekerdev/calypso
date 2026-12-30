// Package menu knows the applications that people can start, and which of them open a file or link.
package menu

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Entry describes one application, as in the specification of desktop entries.
type Entry struct {
	// ID is the name of the entry's file.
	ID, Name, Icon string
	// Types are what it opens, including links as x-scheme-handler/SCHEME.
	Types   []string
	command string
	usable  bool
}

// Directories returns where entries are, the most important one first.
func Directories(getenv func(string) string) (directories []string) {
	own := getenv("XDG_DATA_HOME")
	if own == "" {
		own = filepath.Join(getenv("HOME"), ".local/share")
	}
	shared := getenv("XDG_DATA_DIRS")
	if shared == "" {
		// This is the standard. calypso-setup puts what starts applications isolated in the first one.
		shared = "/usr/local/share:/usr/share"
	}
	for _, directory := range append([]string{own}, strings.Split(shared, ":")...) {
		if filepath.IsAbs(directory) {
			directories = append(directories, filepath.Join(directory, "applications"))
		}
	}
	return directories
}

// Read returns the entries that can be started, in the order of their names. An entry hides others with the same ID in later directories.
func Read(directories []string) (entries []Entry) {
	seen := map[string]bool{}
	for _, directory := range directories {
		_ = filepath.WalkDir(directory, func(path string, file fs.DirEntry, err error) error {
			if err != nil || file.IsDir() || filepath.Ext(path) != ".desktop" {
				return nil // What cannot be read is not there.
			}
			relative, _ := filepath.Rel(directory, path)
			id := strings.ReplaceAll(relative, "/", "-")
			data, err := os.ReadFile(path)
			if err != nil || seen[id] {
				return nil
			}
			seen[id] = true
			if e := parse(id, string(data)); e.usable {
				entries = append(entries, e)
			}
			return nil
		})
	}
	slices.SortStableFunc(entries, func(a, b Entry) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	return entries
}

func parse(id, text string) Entry {
	values := section(text, "Desktop Entry")
	e := Entry{ID: id, Name: values["Name"], Icon: values["Icon"], Types: list(values["MimeType"]), command: values["Exec"]}
	// Programs for terminals would need one, which nobody has chosen yet.
	e.usable = values["Type"] == "Application" && e.Name != "" && values["Hidden"] != "true" && values["Terminal"] != "true"
	if _, err := e.Command(""); err != nil {
		e.usable = false
	}
	return e
}

// section returns the values of one group. Translations are left out.
func section(text, name string) map[string]string {
	values, inside := map[string]string{}, false
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			inside = line == "["+name+"]"
			continue
		}
		if key, value, found := strings.Cut(line, "="); found && inside && line[0] != '#' {
			values[strings.TrimSpace(key)] = unescape(strings.TrimSpace(value))
		}
	}
	return values
}

var escapes = strings.NewReplacer(`\\`, `\`, `\s`, " ", `\n`, "\n", `\t`, "\t", `\r`, "\r")

func unescape(value string) string { return escapes.Replace(value) }

func list(value string) []string {
	return slices.DeleteFunc(strings.Split(value, ";"), func(item string) bool { return item == "" })
}

// Command returns how to start the application with a file or link, or without anything.
func (e Entry) Command(target string) (command []string, err error) {
	words, err := split(e.command)
	if err != nil || len(words) == 0 {
		return nil, errors.Join(errors.New("the application "+e.ID+" cannot be started"), err)
	}
	used := false
	for _, word := range words {
		switch word {
		case "%u", "%U", "%f", "%F":
			if target != "" && !used {
				command, used = append(command, target), true
			}
		case "%i", "%c", "%k", "%d", "%D", "%n", "%N", "%v", "%m":
		default:
			command = append(command, strings.ReplaceAll(word, "%%", "%"))
		}
	}
	if target != "" && !used {
		command = append(command, target)
	}
	return command, nil
}

// Program is the name of the program that the entry starts.
func (e Entry) Program() string {
	command, err := e.Command("")
	if err != nil {
		return ""
	}
	return filepath.Base(command[0])
}

// split separates the words of a command, some of which can be in double quotes.
func split(command string) (words []string, err error) {
	var word strings.Builder
	quoted, begun := false, false
	end := func() {
		if begun {
			words = append(words, word.String())
			word.Reset()
			begun = false
		}
	}
	for i := 0; i < len(command); i++ {
		c := command[i]
		switch {
		case c == '"':
			quoted, begun = !quoted, true
		case quoted && c == '\\' && i+1 < len(command):
			i++
			word.WriteByte(command[i])
		case !quoted && (c == ' ' || c == '\t'):
			end()
		default:
			word.WriteByte(c)
			begun = true
		}
	}
	end()
	if quoted {
		return nil, errors.New("a quotation mark is missing")
	}
	return words, nil
}
