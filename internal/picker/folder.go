package picker

import (
	"cmp"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/jmeekerdev/calypso/internal/menu"
)

// mostEntries keeps huge directories from stopping the window.
const mostEntries = 5000

// Entry is something in a folder.
type Entry struct {
	Name      string `json:"name"`
	Path      string `json:"path"`
	Directory bool   `json:"directory"`
	Size      int64  `json:"size"`
	Modified  int64  `json:"modified"` // In milliseconds.
}

// Place is a folder that people often need.
type Place struct {
	Name string `json:"name"`
	Icon string `json:"icon"`
	Path string `json:"path"`
}

// Filter shows only some files. Without any pattern or type, it shows all.
type Filter struct {
	Name     string
	Patterns []string // As in *.png.
	Types    []string
}

func (f Filter) shows(name string) bool {
	if len(f.Patterns)+len(f.Types) == 0 {
		return true
	}
	kind := menu.TypeByName(name)
	return slices.ContainsFunc(f.Patterns, func(pattern string) bool {
		matches, err := path.Match(strings.ToLower(pattern), strings.ToLower(name))
		return err == nil && matches
	}) || slices.ContainsFunc(f.Types, func(wanted string) bool {
		group, all := strings.CutSuffix(wanted, "/*")
		return wanted == kind || all && strings.HasPrefix(kind, group+"/") || wanted == unknownType && kind == ""
	})
}

// unknownType is what programs use for all files.
const unknownType = "application/octet-stream"

// list returns folders first. Links count as what they lead to.
func list(folder string, hidden, onlyFolders bool, filter Filter) (entries []Entry, err error) {
	files, err := os.ReadDir(folder)
	if err != nil {
		return nil, err
	}
	for _, file := range files {
		if !hidden && strings.HasPrefix(file.Name(), ".") {
			continue
		}
		complete := filepath.Join(folder, file.Name())
		information, err := os.Stat(complete)
		if err != nil {
			continue // It is gone, or leads nowhere.
		}
		if !information.IsDir() && (onlyFolders || !information.Mode().IsRegular() || !filter.shows(file.Name())) {
			continue
		}
		entries = append(entries, Entry{file.Name(), complete, information.IsDir(), information.Size(), information.ModTime().UnixMilli()})
	}
	slices.SortFunc(entries, func(a, b Entry) int {
		if a.Directory != b.Directory {
			if a.Directory {
				return -1
			}
			return 1
		}
		return cmp.Or(strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), strings.Compare(a.Name, b.Name))
	})
	return entries[:min(len(entries), mostEntries)], nil
}

// Places returns those of the usual folders that exist.
func Places(home string) []Place {
	places := []Place{{"Home", "home", home}}
	for _, p := range []Place{
		{"Desktop", "desktop_windows", "Desktop"}, {"Documents", "description", "Documents"}, {"Downloads", "download", "Downloads"},
		{"Music", "music_note", "Music"}, {"Pictures", "image", "Pictures"}, {"Videos", "movie", "Videos"},
	} {
		if p.Path = filepath.Join(home, p.Path); isFolder(p.Path) {
			places = append(places, p)
		}
	}
	return append(places, Place{"Computer", "computer", "/"})
}

func isFolder(name string) bool {
	information, err := os.Stat(name)
	return err == nil && information.IsDir()
}

// reason says in few words what went wrong.
func reason(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, fs.ErrPermission):
		return "You may not do this here"
	case errors.Is(err, fs.ErrNotExist):
		return "This does not exist anymore"
	case errors.Is(err, fs.ErrExist):
		return "There is something with this name already"
	default:
		return err.Error()
	}
}
