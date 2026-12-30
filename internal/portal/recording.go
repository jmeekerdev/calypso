package portal

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jmeekerdev/calypso/internal/dbus"
	"github.com/jmeekerdev/calypso/internal/menu"
)

// Interfaces of GNOME's desktop, through which niri shows its screens and windows.
const (
	recorder     = "org.gnome.Mutter.ScreenCast"
	recorderPath = dbus.ObjectPath("/org/gnome/Mutter/ScreenCast")
	displays     = "org.gnome.Mutter.DisplayConfig"
	displaysPath = dbus.ObjectPath("/org/gnome/Mutter/DisplayConfig")
	windows      = "org.gnome.Shell.Introspect"
	windowsPath  = dbus.ObjectPath("/org/gnome/Shell/Introspect")
	// firstPicture is how long the desktop may take to begin.
	firstPicture = 10 * time.Second
	// placeholder is what niri offers next to windows. It stays empty until someone fills it with a command.
	placeholder = "rs.bxt.niri.desktop"
)

// recording is what the desktop does for a session. The mutex of the portal protects it.
type recording struct {
	owner   string // Who may tell about it.
	path    dbus.ObjectPath
	streams map[dbus.ObjectPath]chan uint32
	nodes   []uint32
}

var errDesktop = errors.New("the desktop has given an unexpected answer")

// callDesktop expects a single value.
func callDesktop[T any](ctx context.Context, p *Portal, service string, path dbus.ObjectPath, name, member string, signature dbus.Signature, values ...any) (result T, err error) {
	body, err := p.Bus.Call(ctx, dbus.Message{Destination: service, Path: path, Interface: name, Member: member, Signature: signature, Body: values})
	if err != nil {
		return result, err
	}
	if len(body) == 0 {
		return result, errDesktop
	}
	result, ok := body[0].(T)
	if !ok {
		return result, errDesktop
	}
	return result, nil
}

func (p *Portal) sources(ctx context.Context, kinds uint32) ([]source, error) {
	list := []source{}
	if kinds&wholeScreen != 0 {
		screens, err := p.screens(ctx)
		if err != nil {
			return nil, err
		}
		list = append(list, screens...)
	}
	if kinds&oneWindow != 0 {
		found, err := p.windows(ctx)
		if err != nil {
			return nil, err
		}
		list = append(list, found...)
	}
	return list, nil
}

func (p *Portal) screens(ctx context.Context) (list []source, err error) {
	body, err := p.Bus.Call(ctx, dbus.Message{Destination: displays, Path: displaysPath, Interface: displays, Member: "GetCurrentState"})
	if err != nil {
		return nil, err
	}
	if len(body) < 2 {
		return nil, errDesktop
	}
	monitors, _ := body[1].([]any)
	for _, item := range monitors {
		monitor, _ := item.(dbus.Struct)
		if len(monitor) != 3 {
			return nil, errDesktop
		}
		names, _ := monitor[0].(dbus.Struct)
		if len(names) == 0 {
			return nil, errDesktop
		}
		connector, _ := names[0].(string)
		name, _ := dbus.Options(monitor[2])["display-name"].(string)
		list = append(list, source{ID: screenName(connector), Kind: "screen", Name: cmp.Or(name, connector), connector: connector})
	}
	slices.SortFunc(list, func(a, b source) int { return cmp.Compare(a.ID, b.ID) })
	return list, nil
}

func (p *Portal) windows(ctx context.Context) (list []source, err error) {
	found, err := callDesktop[[]any](ctx, p, windows, windowsPath, windows, "GetWindows", "")
	if err != nil {
		return nil, err
	}
	entries := p.Entries()
	for _, item := range found {
		window, _ := item.(dbus.Entry)
		number, ok := window.Key.(uint64)
		if !ok {
			return nil, errDesktop
		}
		properties := dbus.Options(window.Value)
		title, _ := properties["title"].(string)
		id, _ := properties["app-id"].(string) // With the end of a menu entry.
		if id == placeholder {
			continue
		}
		s := source{ID: windowName(number), Kind: "window", Name: cmp.Or(title, strings.TrimSuffix(id, ".desktop")), window: number}
		if i := slices.IndexFunc(entries, func(e menu.Entry) bool { return e.ID == id }); i >= 0 {
			s.Icon = entries[i].Icon
		}
		list = append(list, s)
	}
	slices.SortFunc(list, func(a, b source) int { return cmp.Compare(a.window, b.window) })
	return list, nil
}

// record starts to share, and returns what the application learns about each source.
func (p *Portal) record(ctx context.Context, r *recording, chosen []source, pointer uint32) ([]any, error) {
	ctx, cancel := context.WithTimeout(ctx, firstPicture)
	defer cancel()
	owner, err := callDesktop[string](ctx, p, busName, "/org/freedesktop/DBus", busName, "GetNameOwner", "s", recorder)
	if err != nil {
		return nil, err
	}
	path, err := callDesktop[dbus.ObjectPath](ctx, p, recorder, recorderPath, recorder, "CreateSession", "a{sv}", []any{})
	if err != nil {
		return nil, err
	}
	p.mutex.Lock()
	r.owner, r.path, r.streams = owner, path, map[dbus.ObjectPath]chan uint32{}
	p.mutex.Unlock()
	var paths []dbus.ObjectPath
	for _, s := range chosen {
		stream, err := p.addStream(ctx, path, s, pointer)
		if err != nil {
			return nil, err
		}
		paths = append(paths, stream)
		p.mutex.Lock()
		r.streams[stream] = make(chan uint32, 1)
		p.mutex.Unlock()
	}
	if _, err := p.Bus.Call(ctx, dbus.Message{Destination: recorder, Path: path, Interface: recorder + ".Session", Member: "Start"}); err != nil {
		return nil, err
	}
	return p.awaitStreams(ctx, r, chosen, paths)
}

func (p *Portal) addStream(ctx context.Context, session dbus.ObjectPath, s source, pointer uint32) (dbus.ObjectPath, error) {
	// The desktop counts these ways from zero.
	properties := map[string]dbus.Variant{"cursor-mode": dbus.Uint32Variant(pointer / 2)}
	const name = recorder + ".Session"
	if s.connector != "" {
		return callDesktop[dbus.ObjectPath](ctx, p, recorder, session, name, "RecordMonitor", "sa{sv}", s.connector, dbus.Properties(properties))
	}
	properties["window-id"] = dbus.Uint64Variant(s.window)
	return callDesktop[dbus.ObjectPath](ctx, p, recorder, session, name, "RecordWindow", "a{sv}", dbus.Properties(properties))
}

func (p *Portal) awaitStreams(ctx context.Context, r *recording, chosen []source, paths []dbus.ObjectPath) ([]any, error) {
	streams := []any{}
	for i, path := range paths {
		p.mutex.Lock()
		added := r.streams[path]
		p.mutex.Unlock()
		select {
		case node := <-added:
			streams = append(streams, dbus.Struct{node, dbus.Properties(p.describe(ctx, chosen[i], path))})
			p.mutex.Lock()
			r.nodes = append(r.nodes, node)
			p.mutex.Unlock()
		case <-ctx.Done():
			return nil, errors.New("the desktop does not share anything")
		}
	}
	return streams, nil
}

// describe adds where a screen is. The desktop does not know the size of windows.
func (p *Portal) describe(ctx context.Context, s source, stream dbus.ObjectPath) map[string]dbus.Variant {
	if s.connector == "" {
		return map[string]dbus.Variant{"source_type": dbus.Uint32Variant(oneWindow)}
	}
	about := map[string]dbus.Variant{"source_type": dbus.Uint32Variant(wholeScreen)}
	value, err := callDesktop[dbus.Variant](ctx, p, recorder, stream, busName+".Properties", "Get", "ss", recorder+".Stream", "Parameters")
	if err != nil {
		p.Log("find out where the screen is: %v", err)
		return about
	}
	parameters := dbus.Options(value.Value)
	for _, name := range []string{"position", "size"} {
		if pair, ok := parameters[name].(dbus.Struct); ok && len(pair) == 2 {
			about[name] = dbus.Variant{Signature: "(ii)", Value: pair}
		}
	}
	return about
}

func (p *Portal) stopRecording(r *recording) {
	p.mutex.Lock()
	path := r.path
	p.mutex.Unlock()
	if path == "" {
		return
	}
	stop := dbus.Message{Destination: recorder, Path: path, Interface: recorder + ".Session", Member: "Stop"}
	if p.Backend != "" {
		stop.Destination, stop.Interface, stop.Member = p.Backend, backendSession, "Close"
	}
	// It may have ended by itself.
	_, _ = p.Bus.Call(context.Background(), stop)
}

// noticeRecording listens only to the desktop itself, because others could name something that nobody has chosen.
func (p *Portal) noticeRecording(m dbus.Message) {
	switch m.Interface + "." + m.Member {
	case recorder + ".Stream.PipeWireStreamAdded":
		if m.Signature != "u" {
			return
		}
		p.mutex.Lock()
		defer p.mutex.Unlock()
		for _, s := range p.sessions {
			if s.recording == nil || s.recording.owner != m.Sender || s.recording.streams[m.Path] == nil {
				continue
			}
			select {
			case s.recording.streams[m.Path] <- m.Body[0].(uint32):
			default: // It has begun already.
			}
		}
	case recorder + ".Session.Closed", backendSession + ".Closed":
		for _, s := range p.findSessions(func(s *session) bool {
			return s.recording != nil && s.recording.owner == m.Sender && s.recording.path == m.Path
		}) {
			p.endSession(s.path, true)
		}
	}
}
