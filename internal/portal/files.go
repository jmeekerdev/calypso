package portal

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/jmeekerdev/calypso/internal/application"
	"github.com/jmeekerdev/calypso/internal/dbus"
	"github.com/jmeekerdev/calypso/internal/picker"
)

var fileChooser = map[string]method{
	"OpenFile":  {"ssa{sv}", (*Portal).openFile},
	"SaveFile":  {"ssa{sv}", (*Portal).saveFile},
	"SaveFiles": {"ssa{sv}", (*Portal).saveFiles},
}

func (p *Portal) openFile(c call) (dbus.Answer, error) {
	return p.choose(c, func(r *picker.Request, options map[string]any) {
		r.Multiple, _ = options["multiple"].(bool)
		r.Folders, _ = options["directory"].(bool)
	}, func(r picker.Result) ([]string, error) { return r.Paths, nil })
}

func (p *Portal) saveFile(c call) (dbus.Answer, error) {
	return p.choose(c, func(r *picker.Request, options map[string]any) {
		r.Save = true
		r.Name, _ = options["current_name"].(string)
		if current := p.outside(c.caller, options["current_file"]); current != "" {
			r.Folder, r.Name = filepath.Dir(current), filepath.Base(current)
		}
	}, func(r picker.Result) ([]string, error) {
		if !c.caller.isolated() {
			return r.Paths, nil
		}
		return r.Paths, create(r.Paths[0], os.O_CREATE)
	})
}

// saveFiles asks for a folder and finds a free name in it for each file.
func (p *Portal) saveFiles(c call) (dbus.Answer, error) {
	names, _ := c.options(2)["files"].([]any)
	return p.choose(c, func(r *picker.Request, _ map[string]any) { r.Folders = true }, func(r picker.Result) (paths []string, err error) {
		for _, item := range names {
			name := filepath.Base(text(item))
			if len(paths) == application.MostFiles || name == "/" || name == "." || name == ".." {
				return nil, errors.New("these files cannot be saved")
			}
			path, err := createFree(r.Paths[0], name)
			if err != nil {
				return nil, err
			}
			paths = append(paths, path)
		}
		return paths, nil
	})
}

// create makes sure that there is a file, because only one that exists can be handed over.
func create(path string, flags int) error {
	file, err := os.OpenFile(path, os.O_WRONLY|flags, 0o644)
	if err != nil {
		return err
	}
	return file.Close()
}

func createFree(folder, name string) (string, error) {
	end := filepath.Ext(name)
	path := filepath.Join(folder, name)
	for number := 1; ; number++ {
		err := create(path, os.O_CREATE|os.O_EXCL)
		if !errors.Is(err, os.ErrExist) {
			return path, err
		}
		path = filepath.Join(folder, fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(name, end), number, end))
	}
}

// choose shows the picker. The first function completes the question, and the second one says which files follow from the answer.
func (p *Portal) choose(c call, complete func(*picker.Request, map[string]any), files func(picker.Result) ([]string, error)) (dbus.Answer, error) {
	options := c.options(2)
	r := picker.Request{Application: p.title(c.caller), Title: c.text(1), Folder: p.outside(c.caller, options["current_folder"])}
	r.Accept, _ = options["accept_label"].(string)
	r.Accept = strings.ReplaceAll(r.Accept, "_", "") // Marks a key.
	r.Filters, r.Filter = filters(options)
	r.Choices = choices(options["choices"])
	complete(&r, options)
	if r.Folder == "" {
		p.mutex.Lock()
		r.Folder = p.folders[c.caller.key()]
		p.mutex.Unlock()
	}
	if r.Folder == "" && r.Save {
		r.Folder = filepath.Join(p.Home, "Downloads") // The picker starts in the home if there is none.
	}
	return p.ask(c, options, func(ctx context.Context) (results, error) {
		result, err := p.pick(ctx, r)
		if err != nil {
			return nil, err
		}
		p.remember(c.caller, result.Folder)
		paths, err := files(result)
		if err != nil {
			return nil, err
		}
		links, err := p.hand(c.caller, paths)
		if err != nil {
			return nil, err
		}
		return chosen(links, result, options), nil
	})
}

func (p *Portal) pick(ctx context.Context, r picker.Request) (picker.Result, error) {
	d, err := p.Open(ctx)
	if err != nil {
		return picker.Result{}, err
	}
	defer d.Close()
	return picker.Run(d, p.Home, r)
}

func (p *Portal) remember(c caller, folder string) {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	if p.folders == nil {
		p.folders = map[string]string{}
	}
	if c.isolated() {
		p.folders[c.key()] = folder
	}
}

// hand lets the caller use files, and returns links to where it finds them.
func (p *Portal) hand(c caller, paths []string) (links []string, err error) {
	if !c.isolated() {
		for _, path := range paths {
			links = append(links, application.Link(path))
		}
		return links, nil
	}
	// What is in a directory of the application must not appear separately, because it could not be replaced then.
	var missing []string
	for i, path := range paths {
		if paths[i], err = filepath.EvalSymlinks(path); err != nil {
			return nil, err
		}
		inside, has := application.Within(paths[i], c.shared.Files)
		if !has {
			inside, missing = application.Inside(paths[i]), append(missing, paths[i])
		}
		links = append(links, application.Link(inside))
	}
	if len(missing) > 0 {
		_, err = p.Share(c.pid, missing)
	}
	return links, err
}

// outside returns the real path of one that an application names, if it is allowed to know the file.
func (p *Portal) outside(c caller, value any) string {
	path := text(value)
	if !c.isolated() {
		return path
	}
	path, _ = application.Outside(path, c.shared.Files)
	return path
}

// text returns a path, which the interface has as bytes that end with zero.
func text(value any) string { return strings.TrimRight(string(dbus.Bytes(value)), "\x00") }
