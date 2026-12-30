// Package picker lets people choose files and folders. The window only shows what it is told here.
package picker

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/jmeekerdev/calypso/internal/dialog"
)

// Request says what to choose.
type Request struct {
	Application string // Who asks, or empty.
	Title       string
	Accept      string // What the button says, or empty.
	Folder      string // Where to begin.
	Name        string // What to propose for a new file.
	Save        bool   // Choose where to put one new file.
	Folders     bool   // Choose folders instead of files.
	Multiple    bool
	Filters     []Filter
	Filter      int
	Choices     []Choice
}

// Choice is one more thing that the application wants to know. Without options, it is a switch with the values true and false.
type Choice struct {
	ID       string   `json:"id"`
	Label    string   `json:"label"`
	Options  []Option `json:"options"`
	Selected string   `json:"selected"`
}

// Option is one of several values.
type Option struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// Result is what was chosen.
type Result struct {
	Paths   []string
	Folder  string
	Filter  int
	Choices []Choice
}

// question is all that the window shows.
type question struct {
	Kind        string   `json:"kind"`
	Application string   `json:"application"`
	Title       string   `json:"title"`
	Accept      string   `json:"accept"`
	Save        bool     `json:"save"`
	Folders     bool     `json:"folders"`
	Multiple    bool     `json:"multiple"`
	Filters     []string `json:"filters"`
	Choices     []Choice `json:"choices"`
	Places      []Place  `json:"places"`
	state
}

// state is what changes while the window is open.
type state struct {
	Folder  string  `json:"folder"`
	Parent  string  `json:"parent"`
	Name    string  `json:"name"`
	Filter  int     `json:"filter"`
	Hidden  bool    `json:"hidden"`
	Entries []Entry `json:"entries"`
	Problem string  `json:"problem"`
	// Exists asks whether to replace the file with this name.
	Exists string `json:"exists"`
}

// answer is what the person has done. One of the first fields says what, and the others are how the window looks then.
type answer struct {
	Open   string   `json:"open"`   // Show another folder.
	Create string   `json:"create"` // Make a new folder with this name.
	Pick   []string `json:"pick"`   // Choose these paths.
	Save   string   `json:"save"`   // Choose this name in the folder.

	Replace bool              `json:"replace"`
	Filter  int               `json:"filter"`
	Hidden  bool              `json:"hidden"`
	Name    string            `json:"name"`
	Choices map[string]string `json:"choices"`
}

// Run returns once there is a choice that is possible.
func Run(c dialog.Conversation, home string, r Request) (Result, error) {
	q := question{
		Kind: "files", Application: r.Application, Title: r.Title, Accept: r.Accept, Save: r.Save, Folders: r.Folders, Multiple: r.Multiple,
		Choices: r.Choices, Places: Places(home),
	}
	for _, f := range r.Filters {
		q.Filters = append(q.Filters, f.Name)
	}
	q.Name, q.Filter, q.Folder = r.Name, r.Filter, home
	if isFolder(r.Folder) {
		q.Folder = filepath.Clean(r.Folder)
	}
	for {
		q.look(r)
		var a answer
		if err := c.Ask(q, &a); err != nil {
			return Result{}, err
		}
		q.Problem, q.Exists, q.Filter, q.Hidden, q.Name = "", "", a.Filter, a.Hidden, a.Name
		paths := q.act(r, a)
		if len(paths) > 0 {
			return Result{Paths: paths, Folder: q.Folder, Filter: q.Filter, Choices: decided(r.Choices, a.Choices)}, nil
		}
	}
}

// look reads the folder again.
func (q *question) look(r Request) {
	filter := Filter{}
	if q.Filter >= 0 && q.Filter < len(r.Filters) {
		filter = r.Filters[q.Filter]
	} else {
		q.Filter = 0
	}
	q.Parent = filepath.Dir(q.Folder)
	var err error
	if q.Entries, err = list(q.Folder, q.Hidden, r.Folders, filter); err != nil {
		q.Problem = reason(err)
	}
}

// act returns paths if they are the final choice.
func (q *question) act(r Request, a answer) []string {
	switch {
	case a.Open != "":
		q.open(a.Open)
	case a.Create != "":
		q.create(a.Create)
	case a.Save != "" && r.Save:
		return q.save(a.Save, a.Replace)
	case len(a.Pick) > 0 && !r.Save && (r.Multiple || len(a.Pick) == 1):
		return q.pick(a.Pick, r.Folders)
	}
	return nil
}

func (q *question) open(folder string) {
	if !filepath.IsAbs(folder) {
		folder = filepath.Join(q.Folder, folder)
	}
	if _, err := os.ReadDir(folder); err != nil {
		q.Problem = reason(err)
		return
	}
	q.Folder = filepath.Clean(folder)
}

func (q *question) create(name string) {
	if !isName(name) {
		q.Problem = "This cannot be a name"
		return
	}
	folder := filepath.Join(q.Folder, name)
	if err := os.Mkdir(folder, 0o755); err != nil {
		q.Problem = reason(err)
		return
	}
	q.Folder = folder
}

func (q *question) save(name string, replace bool) []string {
	path := filepath.Join(q.Folder, name)
	information, err := os.Stat(path)
	switch {
	case !isName(name):
		q.Problem = "This cannot be a name"
	case err == nil && information.IsDir():
		q.Problem = reason(os.ErrExist)
	case err == nil && !replace:
		q.Exists = name
	case err != nil && !errors.Is(err, os.ErrNotExist):
		q.Problem = reason(err)
	default:
		return []string{path}
	}
	return nil
}

func (q *question) pick(paths []string, folders bool) []string {
	for _, path := range paths {
		if information, err := os.Stat(path); err != nil {
			q.Problem = reason(err)
			return nil
		} else if information.IsDir() != folders || !filepath.IsAbs(path) {
			return nil
		}
	}
	return paths
}

func isName(name string) bool {
	return name != "." && name != ".." && !strings.ContainsAny(name, "/\x00")
}

// decided keeps to what was offered.
func decided(choices []Choice, values map[string]string) []Choice {
	choices = slices.Clone(choices)
	for i, c := range choices {
		value, given := values[c.ID]
		possible := slices.ContainsFunc(c.Options, func(o Option) bool { return o.ID == value })
		if given && (possible || len(c.Options) == 0 && (value == "true" || value == "false")) {
			choices[i].Selected = value
		}
	}
	return choices
}
