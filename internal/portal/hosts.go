package portal

import (
	"context"
	"errors"
	"slices"
	"sync"

	"github.com/jmeekerdev/calypso/internal/application"
	"github.com/jmeekerdev/calypso/internal/dbus"
	"github.com/jmeekerdev/calypso/internal/dialog"
	"github.com/jmeekerdev/calypso/internal/hosts"
	"github.com/jmeekerdev/calypso/internal/layout"
	"github.com/jmeekerdev/calypso/internal/policy"
)

const (
	// mayConnect is the only method of the interface for hosts.
	mayConnect = "MayConnect"
	// mostWaiting is how many questions about hosts an application can have at once. People see one after the other.
	mostWaiting = 100
)

// hostQuestions are kept by application, and what counts only until it ends by instance.
type hostQuestions struct {
	turns   map[string]*sync.Mutex
	waiting map[string]int
	decided map[string]map[string]bool
}

// hostQuestion is what the window shows.
type hostQuestion struct {
	Kind        string `json:"kind"`
	Application string `json:"application"`
	Icon        string `json:"icon"`
	Host        string `json:"host"`
}

// Answers about a host. Anything else counts as no.
const (
	untilTheEnd = "now"
	always      = "always"
)

type hostAnswer struct {
	Answer string `json:"answer"`
}

// MayConnect is the call with which the proxy of an application asks whether that may reach a host.
func MayConnect(host string) dbus.Message {
	return dbus.Message{Destination: layout.Portal, Path: desktopPath, Interface: layout.Hosts, Member: mayConnect, Signature: "s", Body: []any{host}}
}

// answerHost waits until the user has decided. An application that calls this itself learns only about itself.
func (p *Portal) answerHost(m dbus.Message, c caller) (dbus.Answer, error) {
	if m.Member != mayConnect || m.Path != desktopPath || m.Signature != "s" {
		return dbus.Answer{}, dbus.Error{Name: busName + ".Error.UnknownMethod", Text: "there is only " + mayConnect}
	}
	if !c.isolated() || !c.uses(policy.NetworkHosts) {
		return dbus.Answer{}, refused("only applications with a proxy need to ask")
	}
	host := m.Body[0].(string)
	if spelling, err := hosts.Canonical(host); err != nil || spelling != host {
		return dbus.Answer{}, invalid("this is not a host")
	}
	allowed, err := p.decideHost(c, host)
	if err != nil {
		return dbus.Answer{}, err
	}
	return one("b", allowed)
}

func (p *Portal) decideHost(c caller, host string) (bool, error) {
	// What is known does not wait for an open question about another host.
	if allowed, known, err := p.knownHost(c, host); known || err != nil {
		return allowed, err
	}
	turn, leave, err := p.queue(c)
	if err != nil {
		return false, err
	}
	defer leave()
	turn.Lock()
	defer turn.Unlock()
	if allowed, known, err := p.knownHost(c, host); known || err != nil || !p.runs(c.shared.Instance) {
		return allowed, err
	}
	return p.askForHost(c, host), nil
}

func (p *Portal) knownHost(c caller, host string) (allowed, known bool, err error) {
	p.mutex.Lock()
	allowed, known = p.hosts.decided[c.shared.Instance][host]
	p.mutex.Unlock()
	if known {
		return allowed, true, nil
	}
	list, err := p.Manage(nil)
	if err != nil {
		return false, false, err
	}
	allowed = slices.ContainsFunc(list, func(a application.Permissions) bool {
		return a.Application == c.shared.Application && slices.Contains(a.Hosts, host)
	})
	return allowed, allowed, nil
}

// queue lets an application ask one question at a time. If there is no error, leave must follow.
func (p *Portal) queue(c caller) (turn *sync.Mutex, leave func(), err error) {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	h, key := &p.hosts, c.key()
	if h.turns == nil {
		h.turns, h.waiting, h.decided = map[string]*sync.Mutex{}, map[string]int{}, map[string]map[string]bool{}
	}
	if h.waiting[key] >= mostWaiting {
		return nil, nil, refused("too many questions are waiting")
	}
	if h.turns[key] == nil {
		h.turns[key] = &sync.Mutex{}
	}
	h.waiting[key]++
	return h.turns[key], func() {
		p.mutex.Lock()
		defer p.mutex.Unlock()
		h.waiting[key]--
	}, nil
}

// askForHost shows a question until its application ends. A closed window means no.
func (p *Portal) askForHost(c caller, host string) (allowed bool) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go cancelAfter(ctx, func() bool { return p.runs(c.shared.Instance) }, cancel)
	answer, err := p.showHost(ctx, c, host)
	if err != nil && !errors.Is(err, dialog.ErrClosed) {
		p.Log("ask about %s for %s: %v", host, c.key(), err)
		return false
	}
	if answer == always {
		if _, err := p.Manage(&application.Change{Application: c.shared.Application, Host: host, Answer: application.Allowed}); err != nil {
			p.Log("remember %s for %s: %v", host, c.key(), err)
		}
	}
	allowed = answer == always || answer == untilTheEnd
	p.mutex.Lock()
	defer p.mutex.Unlock()
	instance := c.shared.Instance
	if p.hosts.decided[instance] == nil {
		p.hosts.decided[instance] = map[string]bool{}
	}
	p.hosts.decided[instance][host] = allowed
	return allowed
}

func (p *Portal) showHost(ctx context.Context, c caller, host string) (string, error) {
	d, err := p.Open(ctx)
	if err != nil {
		return "", err
	}
	defer d.Close()
	e, _ := p.entry(c)
	var a hostAnswer
	err = d.Ask(hostQuestion{Kind: "host", Application: p.title(c), Icon: e.Icon, Host: host}, &a)
	return a.Answer, err
}
