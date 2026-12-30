package portal

import (
	"context"
	"errors"
	"strings"

	"github.com/jmeekerdev/calypso/internal/dbus"
	"github.com/jmeekerdev/calypso/internal/dialog"
)

// Interfaces of programs that do a part of the work for a portal.
const (
	backendPrefix  = "org.freedesktop.impl.portal."
	backendSession = backendPrefix + "Session"
)

// consult lets the desktop's own program decide together with the person, and withdraws the question when nobody waits for it anymore.
func (p *Portal) consult(ctx context.Context, c call, service, member string, signature dbus.Signature, values ...any) (map[string]any, error) {
	question, err := pathFor(requestPath, c.Sender, nil)
	if err != nil {
		return nil, err
	}
	body, err := p.Bus.Await(ctx, dbus.Message{
		Destination: p.Backend, Path: desktopPath, Interface: backendPrefix + service, Member: member, Signature: "o" + signature, Body: append([]any{question}, values...),
	})
	if ctx.Err() != nil {
		// It may be over already.
		_, _ = p.Bus.Call(context.Background(), dbus.Message{Destination: p.Backend, Path: question, Interface: backendPrefix + "Request", Member: "Close"})
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, err
	}
	if len(body) != 2 {
		return nil, errDesktop
	}
	switch body[0] {
	case success:
		return dbus.Options(body[1]), nil
	case canceled:
		return nil, dialog.ErrClosed
	default:
		return nil, errors.New("the desktop could not do this")
	}
}

// applicationID is how the desktop finds the application in the menu, whose name it shows.
func (p *Portal) applicationID(c caller) string {
	if e, found := p.entry(c); found {
		return strings.TrimSuffix(e.ID, ".desktop")
	}
	return c.shared.Application
}

// recordThrough shares what a person chooses in the dialog of the desktop. Its session has the same path as that of the application.
func (p *Portal) recordThrough(ctx context.Context, r *recording, c call, w wishes) ([]any, error) {
	path, application := c.Body[0].(dbus.ObjectPath), p.applicationID(c.caller)
	if _, err := p.consult(ctx, c, "ScreenCast", "CreateSession", "osa{sv}", path, application, []any{}); err != nil {
		return nil, err
	}
	p.mutex.Lock()
	r.path = path
	p.mutex.Unlock()
	owner, err := callDesktop[string](ctx, p, busName, "/org/freedesktop/DBus", busName, "GetNameOwner", "s", p.Backend)
	if err != nil {
		return nil, err
	}
	p.mutex.Lock()
	r.owner = owner
	p.mutex.Unlock()
	wanted := dbus.Properties(map[string]dbus.Variant{
		"types": dbus.Uint32Variant(w.kinds), "multiple": dbus.BoolVariant(w.multiple), "cursor_mode": dbus.Uint32Variant(w.pointer),
	})
	if _, err := p.consult(ctx, c, "ScreenCast", "SelectSources", "osa{sv}", path, application, wanted); err != nil {
		return nil, err
	}
	found, err := p.consult(ctx, c, "ScreenCast", "Start", "ossa{sv}", path, application, "", []any{})
	if err != nil {
		return nil, err
	}
	return p.takeStreams(r, found["streams"])
}

// takeStreams notes which pictures the application may see, and returns what it learns about them.
func (p *Portal) takeStreams(r *recording, found any) ([]any, error) {
	list, _ := found.([]any)
	streams, nodes := []any{}, []uint32{}
	for _, item := range list {
		stream, _ := item.(dbus.Struct)
		if len(stream) != 2 {
			return nil, errDesktop
		}
		node, ok := stream[0].(uint32)
		if !ok {
			return nil, errDesktop
		}
		streams, nodes = append(streams, dbus.Struct{node, dbus.Properties(aboutStream(dbus.Options(stream[1])))}), append(nodes, node)
	}
	if len(nodes) == 0 {
		return nil, errDesktop
	}
	p.mutex.Lock()
	defer p.mutex.Unlock()
	r.nodes = nodes
	return streams, nil
}

func aboutStream(found map[string]any) map[string]dbus.Variant {
	about := map[string]dbus.Variant{}
	if kind, ok := found["source_type"].(uint32); ok {
		about["source_type"] = dbus.Uint32Variant(kind)
	}
	for _, name := range []string{"position", "size"} {
		if pair, ok := found[name].(dbus.Struct); ok && len(pair) == 2 {
			about[name] = dbus.Variant{Signature: "(ii)", Value: pair}
		}
	}
	return about
}

var screenshot = map[string]method{"Screenshot": {"sa{sv}", (*Portal).takePicture}}

// takePicture is only for programs without isolation so far. In the dialog of the desktop, a person chooses what is on the picture and where it goes.
func (p *Portal) takePicture(c call) (dbus.Answer, error) {
	switch {
	case c.caller.isolated():
		return dbus.Answer{}, refused("isolated applications cannot take pictures of the screen yet")
	case p.Backend == "":
		return dbus.Answer{}, refused("this desktop only takes pictures itself")
	}
	options := c.options(1)
	interactive, _ := options["interactive"].(bool)
	return p.ask(c, options, func(ctx context.Context) (results, error) {
		wanted := dbus.Properties(map[string]dbus.Variant{"interactive": dbus.BoolVariant(interactive)})
		found, err := p.consult(ctx, c, "Screenshot", "Screenshot", "ssa{sv}", "", "", wanted)
		if err != nil {
			return nil, err
		}
		place, _ := found["uri"].(string)
		return results{"uri": dbus.StringVariant(place)}, nil
	})
}
