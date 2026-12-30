package portal

import (
	"context"
	"errors"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/jmeekerdev/calypso/internal/application"
	"github.com/jmeekerdev/calypso/internal/dbus"
	"github.com/jmeekerdev/calypso/internal/dialog"
	"github.com/jmeekerdev/calypso/internal/pipewire"
	"github.com/jmeekerdev/calypso/internal/policy"
)

const (
	sessionInterface = prefix + "Session"
	sessionPath      = desktopPath + "/session/"
	// mostSessions keeps an application from filling the memory.
	mostSessions = 16
)

// Kinds of what can be shared, as numbers that can be added up.
const (
	wholeScreen = uint32(1)
	oneWindow   = uint32(2)
)

// Ways to share the pointer: not at all, in the picture, or next to it.
const (
	hiddenPointer   = uint32(1)
	drawnPointer    = uint32(2)
	separatePointer = uint32(4)
)

var screenCast = map[string]method{
	"CreateSession":      {"a{sv}", (*Portal).createSession},
	"SelectSources":      {"oa{sv}", (*Portal).selectSources},
	"Start":              {"osa{sv}", (*Portal).startSession},
	"OpenPipeWireRemote": {"oa{sv}", (*Portal).openPictures},
}

// session is what an application shares, or is about to. The mutex of the portal protects it.
type session struct {
	caller  caller
	path    dbus.ObjectPath
	wishes  wishes
	started bool
	// recording is missing until something is shared.
	recording *recording
	// ends cut off connections to PipeWire.
	ends []func()
}

// wishes are what the application wants to offer to its user.
type wishes struct {
	kinds, pointer uint32
	multiple       bool
}

func (p *Portal) createSession(c call) (dbus.Answer, error) {
	if c.caller.isolated() {
		answer, err := p.answerFor(c.caller.shared.Application, policy.ScreenCapture)
		if err != nil {
			return dbus.Answer{}, err
		}
		if answer == application.Revoked {
			return dbus.Answer{}, refused("the application may not share the screen")
		}
	}
	options := c.options(0)
	path, err := pathFor(sessionPath, c.Sender, options["session_handle_token"])
	if err != nil {
		return dbus.Answer{}, err
	}
	return p.ask(c, options, func(context.Context) (results, error) {
		s := &session{caller: c.caller, path: path, wishes: wishes{kinds: wholeScreen, pointer: hiddenPointer}}
		return results{"session_handle": dbus.StringVariant(string(path))}, p.addSession(s)
	})
}

func (p *Portal) addSession(s *session) error {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	count := 0
	for _, other := range p.sessions {
		if other.caller.key() == s.caller.key() {
			count++
		}
	}
	if p.sessions[s.path] != nil || count >= mostSessions {
		return errors.New("there are too many sessions")
	}
	if p.sessions == nil {
		p.sessions = map[dbus.ObjectPath]*session{}
	}
	p.sessions[s.path] = s
	return nil
}

// withSession changes a session of the caller, if it is still there.
func (p *Portal) withSession(sender string, path any, change func(*session) error) error {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	key, _ := path.(dbus.ObjectPath)
	s := p.sessions[key]
	if s == nil || s.caller.sender != sender {
		return invalid("there is no such session")
	}
	return change(s)
}

func (p *Portal) selectSources(c call) (dbus.Answer, error) {
	options := c.options(1)
	w := wishes{kinds: wholeScreen, pointer: hiddenPointer}
	if kinds, given := options["types"].(uint32); given {
		w.kinds = kinds & (wholeScreen | oneWindow)
	}
	if pointer, given := options["cursor_mode"].(uint32); given {
		w.pointer = pointer
	}
	w.multiple, _ = options["multiple"].(bool)
	if w.kinds == 0 || !slices.Contains([]uint32{hiddenPointer, drawnPointer, separatePointer}, w.pointer) {
		return dbus.Answer{}, invalid("this cannot be shared")
	}
	if err := p.withSession(c.Sender, c.Body[0], func(s *session) error {
		if s.started {
			return invalid("the session has started already")
		}
		s.wishes = w
		return nil
	}); err != nil {
		return dbus.Answer{}, err
	}
	return p.ask(c, options, func(context.Context) (results, error) { return nil, nil })
}

func (p *Portal) startSession(c call) (dbus.Answer, error) {
	var w wishes
	if err := p.withSession(c.Sender, c.Body[0], func(s *session) error {
		if s.started {
			return invalid("the session has started already")
		}
		w = s.wishes
		return nil
	}); err != nil {
		return dbus.Answer{}, err
	}
	return p.ask(c, c.options(2), func(ctx context.Context) (results, error) {
		record := func(r *recording) ([]any, error) { return p.recordThrough(ctx, r, c, w) }
		if p.Backend == "" {
			chosen, err := p.chooseSources(ctx, c.caller, w)
			if err != nil {
				return nil, err
			}
			record = func(r *recording) ([]any, error) { return p.record(ctx, r, chosen, w.pointer) }
		}
		streams, err := p.shareIn(ctx, c, record)
		return results{"streams": {Signature: "a(ua{sv})", Value: streams}}, err
	})
}

func (p *Portal) shareIn(ctx context.Context, c call, record func(*recording) ([]any, error)) ([]any, error) {
	r := &recording{}
	if err := p.withSession(c.Sender, c.Body[0], func(s *session) error {
		if s.started {
			return errors.New("the session has started already")
		}
		s.started, s.recording = true, r
		return nil
	}); err != nil {
		return nil, err
	}
	streams, err := record(r)
	if err == nil {
		// The application may have closed the session before there was something to stop.
		err = p.withSession(c.Sender, c.Body[0], func(*session) error { return ctx.Err() })
	}
	if err != nil {
		p.endSession(c.Body[0].(dbus.ObjectPath), false)
		p.stopRecording(r)
		return nil, err
	}
	return streams, nil
}

// source is a screen or window that can be shared.
type source struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
	Name string `json:"name"`
	Icon string `json:"icon"`
	// What the desktop calls it.
	connector string
	window    uint64
}

type sourceQuestion struct {
	Kind        string   `json:"kind"`
	Application string   `json:"application"`
	Multiple    bool     `json:"multiple"`
	Sources     []source `json:"sources"`
}

type sourceAnswer struct {
	IDs []string `json:"ids"`
}

func (p *Portal) chooseSources(ctx context.Context, c caller, w wishes) ([]source, error) {
	sources, err := p.sources(ctx, w.kinds)
	if err != nil {
		return nil, err
	}
	d, err := p.Open(ctx)
	if err != nil {
		return nil, err
	}
	defer d.Close()
	var a sourceAnswer
	if err := d.Ask(sourceQuestion{Kind: "share", Application: p.title(c), Multiple: w.multiple, Sources: sources}, &a); err != nil {
		return nil, err
	}
	chosen := slices.DeleteFunc(sources, func(s source) bool { return !slices.Contains(a.IDs, s.ID) })
	if len(chosen) == 0 || len(chosen) > 1 && !w.multiple {
		return nil, dialog.ErrClosed
	}
	return chosen, nil
}

// openPictures gives a connection to PipeWire that shows nothing but what is shared in this session.
func (p *Portal) openPictures(c call) (dbus.Answer, error) {
	a := pipewire.Application{Name: c.caller.shared.Application, Instance: c.caller.shared.Instance}
	if err := p.withSession(c.Sender, c.Body[0], func(s *session) error {
		if s.recording == nil || len(s.recording.nodes) == 0 {
			return invalid("nothing is shared yet")
		}
		a.Screens = slices.Clone(s.recording.nodes)
		return nil
	}); err != nil {
		return dbus.Answer{}, err
	}
	file, end, err := p.Connect(a)
	if err != nil {
		return dbus.Answer{}, err
	}
	// The session may have ended meanwhile.
	if err := p.withSession(c.Sender, c.Body[0], func(s *session) error {
		s.ends = append(s.ends, end)
		return nil
	}); err != nil {
		end()
		return dbus.Answer{}, errors.Join(err, file.Close())
	}
	return dbus.Answer{Signature: "h", Values: []any{dbus.File(0)}, Files: []*os.File{file}}, nil
}

func (p *Portal) closeSession(m dbus.Message) (dbus.Answer, error) {
	if m.Member != "Close" {
		return dbus.Answer{}, dbus.Error{Name: busName + ".Error.UnknownMethod", Text: "there is no such method"}
	}
	if err := p.withSession(m.Sender, m.Path, func(*session) error { return nil }); err != nil {
		return dbus.Answer{}, err
	}
	p.endSession(m.Path, false)
	return dbus.Answer{}, nil
}

func (p *Portal) endSessionsOf(sender string) {
	for _, s := range p.findSessions(func(s *session) bool { return s.caller.sender == sender }) {
		p.endSession(s.path, false)
	}
}

func (p *Portal) findSessions(matches func(*session) bool) (found []*session) {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	for _, s := range p.sessions {
		if matches(s) {
			found = append(found, s)
		}
	}
	return found
}

// endSession takes back what was shared. The application hears of it if it was not its own idea.
func (p *Portal) endSession(path dbus.ObjectPath, tell bool) {
	p.mutex.Lock()
	s := p.sessions[path]
	delete(p.sessions, path)
	p.mutex.Unlock()
	if s == nil {
		return
	}
	for _, end := range s.ends {
		end()
	}
	if tell {
		if err := p.Bus.Tell(s.caller.sender, path, sessionInterface, "Closed", "a{sv}", []any{}); err != nil {
			p.Log("tell %s about the end: %v", s.caller.key(), err)
		}
		return
	}
	if s.recording != nil {
		go p.stopRecording(s.recording) // Signals must not wait for the bus.
	}
}

// windowName is unique among screens and windows.
func windowName(number uint64) string { return "window-" + strconv.FormatUint(number, 10) }

func screenName(connector string) string { return "screen-" + strings.ToLower(connector) }
