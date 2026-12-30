package portal

import (
	"context"
	"crypto/rand"
	"errors"
	"regexp"
	"strings"

	"github.com/jmeekerdev/calypso/internal/dbus"
	"github.com/jmeekerdev/calypso/internal/dialog"
)

const (
	requestInterface = prefix + "Request"
	requestPath      = desktopPath + "/request/"
)

// Codes of a response.
const (
	success  = uint32(0)
	canceled = uint32(1)
	failed   = uint32(2)
)

// request is something that a person still has to decide.
type request struct {
	caller caller
	cancel context.CancelFunc
	// stays is for programs like xdg-open, which do not wait for the decision. The question ends with the application instead.
	stays bool
}

var tokenForm = regexp.MustCompile(`^[A-Za-z0-9_]{1,100}$`)

// results are what an application learns after a decision.
type results map[string]dbus.Variant

// ask lets a person decide, and tells the caller later. The caller gets the path under which it will hear of it at once.
func (p *Portal) ask(c call, options map[string]any, decide func(context.Context) (results, error)) (dbus.Answer, error) {
	path, err := pathFor(requestPath, c.Sender, options["handle_token"])
	if err != nil {
		return dbus.Answer{}, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	stays := c.Interface == openInterface && c.caller.isolated()
	if err := p.begin(path, &request{caller: c.caller, cancel: cancel, stays: stays}); err != nil {
		cancel()
		return dbus.Answer{}, err
	}
	answer, err := one("o", path)
	answer.After = func() {
		defer cancel()
		if stays {
			go cancelAfter(ctx, func() bool { return p.runs(c.caller.shared.Instance) }, cancel)
		}
		r, err := decide(ctx)
		closed := ctx.Err() != nil // By the application, which then expects nothing more.
		p.end(path)
		if err != nil && !errors.Is(err, dialog.ErrClosed) {
			p.Log("%s for %s: %v", c.Member, c.caller.key(), err)
		}
		if !closed {
			p.respond(c.Sender, path, r, err)
		}
	}
	return answer, err
}

// pathFor builds the path of a new object, which applications can predict by choosing the token.
func pathFor(parent dbus.ObjectPath, sender string, wanted any) (dbus.ObjectPath, error) {
	token, _ := wanted.(string)
	if token == "" {
		token = strings.ToLower(rand.Text())
	}
	if !tokenForm.MatchString(token) {
		return "", invalid("this token cannot be a part of a path")
	}
	return parent + dbus.ObjectPath(strings.ReplaceAll(strings.TrimPrefix(sender, ":"), ".", "_")+"/"+token), nil
}

func (p *Portal) respond(sender string, path dbus.ObjectPath, r results, err error) {
	code := success
	switch {
	case errors.Is(err, dialog.ErrClosed):
		code = canceled
	case err != nil:
		code = failed
	}
	if err := p.Bus.Tell(sender, path, requestInterface, "Response", "ua{sv}", code, dbus.Properties(r)); err != nil {
		p.Log("tell %s about a decision: %v", sender, err)
	}
}

// begin allows only one open question for each application, so that none can cover the screen with them.
func (p *Portal) begin(path dbus.ObjectPath, r *request) error {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	for _, other := range p.requests {
		if other.caller.key() == r.caller.key() {
			return refused("another dialog of the same application is still open")
		}
	}
	if p.requests == nil {
		p.requests = map[dbus.ObjectPath]*request{}
	}
	p.requests[path] = r
	return nil
}

func (p *Portal) end(path dbus.ObjectPath) {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	delete(p.requests, path)
}

func (p *Portal) closeRequest(m dbus.Message) (dbus.Answer, error) {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	if r := p.requests[m.Path]; r != nil && r.caller.sender == m.Sender && m.Member == "Close" {
		r.cancel()
		return dbus.Answer{}, nil
	}
	return dbus.Answer{}, dbus.Error{Name: busName + ".Error.UnknownObject", Text: "there is no such request"}
}

// forget closes the dialogs of a program that is gone, and ends what it shares.
func (p *Portal) forget(sender string) {
	p.endSessionsOf(sender)
	p.mutex.Lock()
	defer p.mutex.Unlock()
	for _, r := range p.requests {
		if r.caller.sender == sender && !r.stays {
			r.cancel()
		}
	}
}
