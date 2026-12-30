package picker

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/jmeekerdev/calypso/internal/dialog"
)

// person answers with prepared texts, and remembers what they have seen.
type person struct {
	answers []string
	seen    []question
}

func (p *person) Ask(q, a any) error {
	p.seen = append(p.seen, q.(question))
	if len(p.answers) == 0 {
		return dialog.ErrClosed
	}
	text := p.answers[0]
	p.answers = p.answers[1:]
	return json.Unmarshal([]byte(text), a)
}

func names(q question) string {
	var list []string
	for _, e := range q.Entries {
		list = append(list, e.Name)
	}
	return strings.Join(list, " ")
}

func home(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	err := errors.Join(os.MkdirAll(dir+"/Documents/old", 0o755), os.Mkdir(dir+"/.config", 0o755), os.Symlink("/nowhere", dir+"/broken"))
	for _, name := range []string{"b.png", "A.PNG", "note.txt", ".secret", "Documents/letter.txt"} {
		err = errors.Join(err, os.WriteFile(filepath.Join(dir, name), nil, 0o600))
	}
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestFilesAreFoundAndPicked(t *testing.T) {
	dir := home(t)
	p := &person{answers: []string{`{"filter":1}`, `{"hidden":true}`, `{"open":"Documents"}`, `{"open":"/nowhere"}`, `{"pick":["` + dir + `/Documents/old"]}`, `{"pick":["` + dir + `/Documents/letter.txt"],"filter":1}`}}
	result, err := Run(p, dir, Request{Folder: "/missing", Filters: []Filter{{Name: "Pictures", Types: []string{"image/*"}}, {Name: "Text", Patterns: []string{"*.TXT"}}}})
	if err != nil || !slices.Equal(result.Paths, []string{dir + "/Documents/letter.txt"}) || result.Folder != dir+"/Documents" || result.Filter != 1 {
		t.Errorf("got %+v, %v", result, err)
	}
	for i, want := range []string{"Documents A.PNG b.png", "Documents note.txt", ".config Documents A.PNG b.png", "old", "old", "old"} {
		if got := names(p.seen[i]); got != want {
			t.Errorf("view %d: %s", i, got)
		}
	}
	if p.seen[4].Problem == "" || p.seen[5].Problem != "" || p.seen[3].Parent != dir || len(p.seen[0].Places) != 3 {
		t.Errorf("problems %q and %q, places %+v", p.seen[4].Problem, p.seen[5].Problem, p.seen[0].Places)
	}
}

func TestSavingAsksBeforeItReplaces(t *testing.T) {
	dir := home(t)
	p := &person{answers: []string{`{"save":"../x"}`, `{"save":"Documents"}`, `{"save":"note.txt"}`, `{"create":"new"}`, `{"save":"note.txt","choices":{"utf":"true","end":"mac","other":"x"}}`}}
	choices := []Choice{{ID: "utf", Selected: "false"}, {ID: "end", Options: []Option{{ID: "unix"}}, Selected: "unix"}}
	result, err := Run(p, dir, Request{Save: true, Name: "proposal", Choices: choices})
	if err != nil || !slices.Equal(result.Paths, []string{dir + "/new/note.txt"}) || result.Choices[0].Selected != "true" || result.Choices[1].Selected != "unix" {
		t.Errorf("got %+v, %v", result, err)
	}
	if p.seen[0].Name != "proposal" || p.seen[1].Problem == "" || p.seen[2].Problem == "" || p.seen[3].Exists != "note.txt" || p.seen[4].Exists != "" {
		t.Errorf("seen %+v", p.seen)
	}
	replaced, err := Run(&person{answers: []string{`{"save":"note.txt","replace":true}`}}, dir, Request{Save: true})
	if err != nil || len(replaced.Paths) != 1 {
		t.Errorf("got %+v, %v", replaced, err)
	}
}

func TestOnlyWhatWasAskedForCanBePicked(t *testing.T) {
	dir := home(t)
	for _, tc := range []struct {
		request Request
		answer  string
		want    bool
	}{
		{Request{Folders: true}, `{"pick":["` + dir + `"]}`, true},
		{Request{Folders: true}, `{"pick":["` + dir + `/note.txt"]}`, false},
		{Request{}, `{"pick":["` + dir + `/note.txt","` + dir + `/b.png"]}`, false},
		{Request{Multiple: true}, `{"pick":["` + dir + `/note.txt","` + dir + `/b.png"]}`, true},
		{Request{}, `{"save":"x"}`, false}, {Request{Save: true}, `{"pick":["` + dir + `/note.txt"]}`, false}, {Request{}, `{"pick":["` + dir + `/gone"]}`, false},
	} {
		if _, err := Run(&person{answers: []string{tc.answer}}, dir, tc.request); (err == nil) != tc.want {
			t.Errorf("%s: %v", tc.answer, err)
		}
	}
}
