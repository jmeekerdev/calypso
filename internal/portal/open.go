package portal

import (
	"context"
	"errors"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jmeekerdev/calypso/internal/application"
	"github.com/jmeekerdev/calypso/internal/dbus"
	"github.com/jmeekerdev/calypso/internal/dialog"
	"github.com/jmeekerdev/calypso/internal/menu"
	"github.com/jmeekerdev/calypso/internal/policy"
)

const openInterface = prefix + "OpenURI"

var openURI = map[string]method{
	"OpenURI":         {"ssa{sv}", (*Portal).openLink},
	"OpenFile":        {"sha{sv}", (*Portal).openWith},
	"OpenDirectory":   {"sha{sv}", (*Portal).openFolder},
	"SchemeSupported": {"sa{sv}", (*Portal).schemeSupported},
}

const (
	// longestLink is what people can still be asked about.
	longestLink = 8192
	// copiesStay is how long copies of files are kept for the programs that show them.
	copiesStay = 24 * time.Hour
	// beginning of a file is enough to tell its type.
	beginning = 512
)

// target is something to open with another application.
type target struct {
	kind   string // Its type, which decides who can open it.
	name   string // What people see.
	path   string // A path or link for the other application, or empty if it needs a copy of the file.
	file   *os.File
	direct bool // The caller could do the same itself, so nobody needs to be asked.
}

func (p *Portal) openLink(c call) (dbus.Answer, error) {
	link := c.text(1)
	u, err := url.Parse(link)
	if err != nil || u.Scheme == "" || len(link) > longestLink {
		return dbus.Answer{}, invalid("this is not a link")
	}
	if u.Scheme == "file" {
		return dbus.Answer{}, invalid("files are opened with OpenFile")
	}
	// An application without access to the network could otherwise send out whatever it knows as a part of a link.
	direct := !c.caller.isolated() || (u.Scheme == "http" || u.Scheme == "https") && c.caller.uses(policy.NetworkClient)
	return p.open(c, func() (target, error) {
		return target{kind: menu.LinkType(u.Scheme), name: link, path: link, direct: direct}, nil
	})
}

func (p *Portal) schemeSupported(c call) (dbus.Answer, error) {
	handlers, _ := menu.Handlers(p.Entries(), p.Choices, menu.LinkType(c.text(0)))
	return one("b", len(handlers) > 0)
}

func (p *Portal) openWith(c call) (dbus.Answer, error) {
	return p.openGiven(c, func(file *os.File) (target, error) {
		t := target{file: file, direct: !c.caller.isolated()}
		path, known := p.original(c.caller, file)
		if known {
			t.path = path
		} else if err := t.nameFrom(file); err != nil {
			return target{}, err
		}
		if t.name == "" {
			t.name = filepath.Base(path)
		}
		return t, t.findKind()
	})
}

// nameFrom is for files that only the application itself has.
func (t *target) nameFrom(file *os.File) error {
	path, err := os.Readlink(descriptor(file))
	t.name = strings.TrimSuffix(filepath.Base(path), " (deleted)")
	return err
}

func (t *target) findKind() error {
	information, err := t.file.Stat()
	if err != nil {
		return err
	}
	if information.IsDir() {
		if t.kind = menu.DirectoryType; t.path == "" {
			return errors.New("the folder belongs to the application itself")
		}
		return nil
	}
	file := t.file
	if t.path != "" {
		// The application may have opened it without the right to read.
		if file, err = os.Open(t.path); err != nil {
			return err
		}
		defer func() { _ = file.Close() }()
	}
	start := make([]byte, beginning)
	n, err := file.ReadAt(start, 0)
	if errors.Is(err, io.EOF) {
		err = nil
	}
	t.kind = menu.TypeOf(t.name, start[:n])
	return err
}

func descriptor(file *os.File) string { return "/proc/self/fd/" + strconv.Itoa(int(file.Fd())) }

// openFolder shows where a file is. Applications have to have the folder already.
func (p *Portal) openFolder(c call) (dbus.Answer, error) {
	return p.openGiven(c, func(file *os.File) (target, error) {
		path, known := p.original(c.caller, file)
		if !known {
			return target{}, errors.New("the folder belongs to the application itself")
		}
		folder := filepath.Dir(path)
		return target{kind: menu.DirectoryType, name: folder, path: folder, direct: !c.caller.isolated()}, nil
	})
}

// openGiven uses the file until there is a decision. It stays open for that long.
func (p *Portal) openGiven(c call, find func(*os.File) (target, error)) (dbus.Answer, error) {
	index := int(c.Body[1].(dbus.File))
	if index >= len(c.Files) {
		return dbus.Answer{}, invalid("there is no file")
	}
	information, err := c.Files[index].Stat()
	if err != nil || !information.Mode().IsRegular() && !information.IsDir() {
		return dbus.Answer{}, invalid("this is not a file")
	}
	return p.open(c, func() (target, error) { return find(c.Files[index]) })
}

// original finds a file that the application has got from its user. Its own files are somewhere where people do not have access.
func (p *Portal) original(c caller, file *os.File) (string, bool) {
	path, err := os.Readlink(descriptor(file))
	if err != nil {
		return "", false
	}
	if c.isolated() {
		found := false
		if path, found = application.Outside(path, c.shared.Files); !found {
			return "", false
		}
	}
	// The path comes from another view of the system, in which it may stand for something else.
	there, err := os.Stat(path)
	if err != nil {
		return "", false
	}
	given, err := file.Stat()
	return path, err == nil && os.SameFile(there, given)
}

// copy is for files that others could not open. They cannot change it, because the application would not notice.
func (p *Portal) copy(name string, file *os.File) (string, error) {
	if err := os.MkdirAll(p.Copies, 0o700); err != nil {
		return "", err
	}
	folder, err := os.MkdirTemp(p.Copies, "")
	if err != nil {
		return "", err
	}
	path := filepath.Join(folder, name)
	written, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o400)
	if err != nil {
		return "", err
	}
	if _, err = file.Seek(0, io.SeekStart); err == nil {
		_, err = io.Copy(written, file)
	}
	return path, errors.Join(err, written.Close())
}

// Clean removes old copies.
func (p *Portal) Clean() error {
	folders, err := os.ReadDir(p.Copies)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	for _, folder := range folders {
		if information, problem := folder.Info(); problem == nil && time.Since(information.ModTime()) > copiesStay {
			err = errors.Join(err, os.RemoveAll(filepath.Join(p.Copies, folder.Name())))
		}
	}
	return err
}

// open starts the right application, after a question if there is more than one or if the caller could not do it itself.
func (p *Portal) open(c call, find func() (target, error)) (dbus.Answer, error) {
	options := c.options(2)
	return p.ask(c, options, func(ctx context.Context) (results, error) {
		t, err := find()
		if err != nil {
			return nil, err
		}
		handlers, hasDefault := menu.Handlers(p.Entries(), p.Choices, t.kind)
		ask, _ := options["ask"].(bool)
		if ask || !t.direct || !hasDefault && len(handlers) != 1 {
			if handlers, err = p.chooseHandler(ctx, c.caller, t, handlers); err != nil {
				return nil, err
			}
		}
		if t.path == "" {
			if t.path, err = p.copy(t.name, t.file); err != nil {
				return nil, err
			}
		}
		command, err := handlers[0].Command(t.path)
		if err != nil {
			return nil, err
		}
		var variables []string
		if token, _ := options["activation_token"].(string); token != "" {
			variables = append(variables, "XDG_ACTIVATION_TOKEN="+token)
		}
		return nil, p.Start(command, variables)
	})
}

// handlerQuestion is what the window shows. Without applications, it only says that there are none.
type handlerQuestion struct {
	Kind         string    `json:"kind"`
	Application  string    `json:"application"`
	Target       string    `json:"target"`
	Applications []handler `json:"applications"`
}

type handler struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Icon string `json:"icon"`
}

type handlerAnswer struct {
	ID string `json:"id"`
	// Always makes it the default.
	Always bool `json:"always"`
}

func (p *Portal) chooseHandler(ctx context.Context, c caller, t target, handlers []menu.Entry) ([]menu.Entry, error) {
	d, err := p.Open(ctx)
	if err != nil {
		return nil, err
	}
	defer d.Close()
	q := handlerQuestion{Kind: "open", Application: p.title(c), Target: t.name, Applications: []handler{}}
	for _, e := range handlers {
		q.Applications = append(q.Applications, handler{e.ID, e.Name, e.Icon})
	}
	var a handlerAnswer
	if err := d.Ask(q, &a); err != nil {
		return nil, err
	}
	i := slices.IndexFunc(handlers, func(e menu.Entry) bool { return e.ID == a.ID })
	if i < 0 {
		return nil, dialog.ErrClosed
	}
	if a.Always {
		if err := menu.SetDefault(p.Choices[0], t.kind, a.ID); err != nil {
			p.Log("remember the application for %s: %v", t.kind, err)
		}
	}
	return handlers[i : i+1], nil
}
