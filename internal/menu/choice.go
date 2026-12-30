package menu

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/jmeekerdev/calypso/internal/files"
)

const (
	choices  = "mimeapps.list"
	defaults = "Default Applications"
	added    = "Added Associations"
	removed  = "Removed Associations"
)

// Choices are the files that say which application opens what, the most important one first. People change the first one.
func Choices(config string, directories []string) []string {
	paths := []string{filepath.Join(config, choices)}
	for _, directory := range directories {
		paths = append(paths, filepath.Join(directory, choices))
	}
	return paths
}

// LinkType is what stands for links with a scheme.
func LinkType(scheme string) string { return "x-scheme-handler/" + strings.ToLower(scheme) }

// Handlers returns the applications for a type. The first one is the default if there is one.
func Handlers(entries []Entry, choices []string, kind string) (handlers []Entry, hasDefault bool) {
	c := collection{entries: entries, hidden: map[string]bool{}}
	var texts []string
	for _, path := range choices {
		data, _ := os.ReadFile(path) // Most of them do not exist.
		texts = append(texts, string(data))
	}
	for _, text := range texts {
		c.add(list(section(text, defaults)[kind])...)
	}
	hasDefault = len(c.found) > 0
	for _, text := range texts {
		c.add(list(section(text, added)[kind])...)
		for _, id := range list(section(text, removed)[kind]) {
			c.hidden[id] = true
		}
	}
	for _, e := range entries {
		if slices.ContainsFunc(e.Types, func(t string) bool { return covers(t, kind) }) {
			c.add(e.ID)
		}
	}
	return c.found, hasDefault
}

// collection has each application once, in the order in which they were added.
type collection struct {
	entries, found []Entry
	hidden         map[string]bool // By their IDs, like the entries.
}

func (c *collection) add(ids ...string) {
	for _, id := range ids {
		is := func(e Entry) bool { return e.ID == id }
		if i := slices.IndexFunc(c.entries, is); i >= 0 && !c.hidden[id] && !slices.ContainsFunc(c.found, is) {
			c.found = append(c.found, c.entries[i])
		}
	}
}

// covers is also true for programs that open all kinds of text.
func covers(offered, wanted string) bool {
	return offered == wanted || offered == "text/plain" && strings.HasPrefix(wanted, "text/")
}

// SetDefault remembers which application opens a type.
func SetDefault(path, kind, id string) error {
	if strings.ContainsAny(kind+id, "\n=[];") {
		return errors.New("this cannot be a default")
	}
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	lines := withDefault(strings.Split(strings.TrimRight(string(data), "\n"), "\n"), kind, id)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return files.Replace(path, strings.NewReader(strings.Join(lines, "\n")+"\n"), 0o600)
}

// withDefault leaves everything else as it is.
func withDefault(old []string, kind, id string) (lines []string) {
	header, line := "["+defaults+"]", kind+"="+id+";"
	inside, done := false, false
	for _, text := range old {
		isHeader := strings.HasPrefix(text, "[")
		if isHeader {
			inside = strings.TrimSpace(text) == header
		}
		key, _, _ := strings.Cut(text, "=")
		if inside && strings.TrimSpace(key) == kind {
			continue
		}
		lines = append(lines, text)
		if isHeader && inside && !done {
			lines, done = append(lines, line), true
		}
	}
	if !done {
		lines = append(lines, header, line)
	}
	return lines
}
