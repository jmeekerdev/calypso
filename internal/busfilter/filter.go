package busfilter

import (
	"strings"
	"sync"

	"github.com/jmeekerdev/calypso/internal/dbus"
	"github.com/jmeekerdev/calypso/internal/layout"
)

// request is a call of the application that the bus has not answered yet.
type request struct {
	serial   uint32 // The number that the application has given to it.
	filtered bool
}

// question is a call from somebody else that the application may answer once.
type question struct {
	sender string
	serial uint32
}

// filter decides about each message of one connection. Its own calls share the numbers of the application's.
type filter struct {
	names names
	self  string // The name that the bus has given to the connection.

	mutex     sync.Mutex // Protects the fields below.
	serial    uint32
	requests  map[uint32]request
	questions map[question]bool
	owners    map[string]string // Who has each visible name.
}

func newFilter(own []string) *filter {
	return &filter{names: own, requests: map[uint32]request{}, questions: map[question]bool{}, owners: map[string]string{}}
}

// number replaces the number of a message to the bus.
func (f *filter) number(p *dbus.Packet, filtered bool) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	f.serial++
	if p.Kind == dbus.Call && !p.Quiet {
		f.requests[f.serial] = request{p.Serial, filtered}
	}
	p.Serial, p.Sender = f.serial, ""
}

// knows tells whether the application may talk to somebody.
func (f *filter) knows(name string) bool {
	if name == driver || name == f.self || f.names.visible(name) {
		return true
	}
	f.mutex.Lock()
	defer f.mutex.Unlock()
	return f.owns(name)
}

func (f *filter) owns(unique string) bool {
	for _, owner := range f.owners {
		if owner == unique {
			return true
		}
	}
	return false
}

func (f *filter) setOwner(name, owner string) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	if owner == "" {
		delete(f.owners, name)
	} else {
		f.owners[name] = owner
	}
}

// outgoing decides about a message of the application. If it does not pass, there can be an answer instead.
func (f *filter) outgoing(p *dbus.Packet) (pass bool, answer *dbus.Message) {
	list := false
	switch p.Kind {
	case dbus.Call:
		answer, list = f.checkCall(*p)
		if answer != nil {
			if p.Quiet {
				answer = nil
			}
			return false, answer
		}
		if translate(p) != nil {
			return false, nil
		}
	case dbus.Reply, dbus.Failure:
		if !f.answers(question{p.Destination, p.ReplyTo}) {
			return false, nil
		}
	case dbus.Signal:
		if !f.maySignal(p.Message) {
			return false, nil
		}
		p.Destination = outside(p.Destination)
	default:
		return false, nil
	}
	f.number(p, list)
	return true, nil
}

// translate leads a call that is allowed from the public portal to ours.
func translate(p *dbus.Packet) error {
	if p.Destination != driver {
		p.Destination = outside(p.Destination)
		return nil
	}
	switch methods[p.Member] {
	case matching, knowing:
		return replaceFirst(p, strings.ReplaceAll(firstText(*p), layout.PublicPortal, layout.Portal))
	default:
		return nil
	}
}

// replaceFirst changes the first value, if it is another text.
func replaceFirst(p *dbus.Packet, text string) error {
	if firstText(*p) == text {
		return nil
	}
	values, err := p.Values()
	if err != nil {
		return err
	}
	values[0] = text
	return p.Replace(p.Signature, values)
}

// answers takes the question away, because there is only one answer.
func (f *filter) answers(q question) bool {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	asked := f.questions[q]
	delete(f.questions, q)
	return asked
}

// maySignal keeps applications from speaking for the bus, the portals or the notifications to those who do not look at the sender.
func (f *filter) maySignal(m dbus.Message) bool {
	if m.Interface == driver || within(m.Interface, portals) || m.Interface == notifications {
		return false
	}
	return m.Destination == "" || f.knows(m.Destination)
}

func (f *filter) checkCall(p dbus.Packet) (refusal *dbus.Message, list bool) {
	if p.Destination != driver {
		if p.Destination == "" || !f.knows(p.Destination) {
			return failure(p, "ServiceUnknown", "The name is not known"), false
		}
		return nil, false
	}
	switch methods[p.Member] {
	case free:
		return nil, false
	case filtered:
		return nil, true
	case matching:
		// A rule that cannot be read could hold anything.
		if rule := firstText(p); rule == "" || strings.Contains(rule, "eavesdrop") {
			return failure(p, "AccessDenied", "Nobody can listen to messages for others"), false
		}
		return nil, false
	case owning:
		if !f.names.own(firstText(p)) {
			return failure(p, "AccessDenied", "The application cannot have this name"), false
		}
		return nil, false
	case knowing:
		return f.checkName(p), false
	default:
		return failure(p, "AccessDenied", "Isolated applications cannot use this method"), false
	}
}

// checkName answers questions about hidden names as if nobody had them.
func (f *filter) checkName(p dbus.Packet) *dbus.Message {
	switch {
	case f.knows(firstText(p)):
		return nil
	case p.Member == "NameHasOwner":
		return &dbus.Message{Kind: dbus.Reply, Sender: driver, ReplyTo: p.Serial, Destination: f.self, Signature: "b", Body: []any{false}}
	case p.Member == "StartServiceByName":
		return failure(p, "ServiceUnknown", "The name is not known")
	default:
		return failure(p, "NameHasNoOwner", "Nobody has the name")
	}
}

func failure(p dbus.Packet, name, text string) *dbus.Message {
	return &dbus.Message{
		Kind: dbus.Failure, Sender: driver, ReplyTo: p.Serial, ErrorName: driver + ".Error." + name, Signature: "s", Body: []any{text},
	}
}

// firstText returns nothing if the first value is no text, which is not a name either.
func firstText(p dbus.Packet) string {
	values, err := p.Values()
	if err != nil || len(values) == 0 {
		return ""
	}
	text, _ := values[0].(string)
	return text
}

// incoming decides about a message from the bus.
func (f *filter) incoming(p *dbus.Packet) bool {
	if p.Destination != "" && p.Destination != f.self && !f.names.own(p.Destination) {
		return false
	}
	switch p.Kind {
	case dbus.Reply, dbus.Failure:
		return f.takeAnswer(p)
	case dbus.Call:
		if !p.Quiet {
			f.mutex.Lock()
			defer f.mutex.Unlock()
			f.questions[question{p.Sender, p.Serial}] = true
		}
		return true
	case dbus.Signal:
		if p.Sender == driver {
			return f.takeNews(p)
		}
		return f.knows(p.Sender)
	default:
		return false
	}
}

func (f *filter) takeAnswer(p *dbus.Packet) bool {
	f.mutex.Lock()
	asked, known := f.requests[p.ReplyTo]
	delete(f.requests, p.ReplyTo)
	f.mutex.Unlock()
	p.ReplyTo = asked.serial
	if !known || !asked.filtered || p.Kind == dbus.Failure {
		return known
	}
	values, err := p.Values()
	if err != nil || len(values) != 1 {
		return false
	}
	list, _ := values[0].([]any)
	visible := []any{}
	for _, item := range list {
		name, _ := item.(string)
		if name = inside(name); f.knows(name) {
			visible = append(visible, name)
		}
	}
	return p.Replace("as", []any{visible}) == nil
}

// takeNews also keeps track of who has the visible names. Libraries often talk to them directly.
func (f *filter) takeNews(p *dbus.Packet) bool {
	switch p.Member {
	case "NameAcquired", "NameLost":
		return p.Destination == f.self
	case "NameOwnerChanged":
		values, err := p.Values()
		if err != nil || len(values) != 3 {
			return false
		}
		name, _ := values[0].(string)
		owner, _ := values[2].(string)
		if name = inside(name); f.names.visible(name) {
			f.setOwner(name, owner)
			return replaceFirst(p, name) == nil
		}
		return f.knows(name)
	default:
		return false
	}
}
