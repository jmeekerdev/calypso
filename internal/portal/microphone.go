package portal

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/jmeekerdev/calypso/internal/application"
	"github.com/jmeekerdev/calypso/internal/dbus"
	"github.com/jmeekerdev/calypso/internal/dialog"
	"github.com/jmeekerdev/calypso/internal/policy"
)

const (
	// PermissionStore is where WirePlumber looks for permissions. It gets answers only about microphones here.
	PermissionStore     = "org.freedesktop.impl.portal.PermissionStore"
	permissionStorePath = dbus.ObjectPath("/org/freedesktop/impl/portal/PermissionStore")
	microphoneTable     = "microphone"
	// lookAgain is how often a question checks whether its application still runs.
	lookAgain = time.Second
)

// Words of our rules for WirePlumber.
const (
	soundYes    = "yes"
	soundNo     = "no"
	soundAsking = "asking"
)

// microphones are the open questions, by application.
type microphones struct {
	open map[string][]listener
	// dismissed are running applications whose question was closed, which must not come again and again.
	dismissed map[string]bool
}

// listener is who wants to hear about the answer for an instance.
type listener struct{ sender, instance string }

// answerSound tells WirePlumber whether an application may record. It must be quick, because all sound waits for it.
func (p *Portal) answerSound(m dbus.Message, c caller) (dbus.Answer, error) {
	if c.isolated() {
		return dbus.Answer{}, refused("applications cannot ask this")
	}
	if m.Path != permissionStorePath || m.Member != "Lookup" || m.Signature != "ss" || m.Body[0] != microphoneTable {
		return dbus.Answer{}, dbus.Error{Name: prefix + "Error.NotFound", Text: "only permissions for microphones are here"}
	}
	l := listener{m.Sender, m.Body[1].(string)}
	shared, err := p.Running(l.instance)
	if err != nil {
		return dbus.Answer{}, err
	}
	decided, err := p.answerFor(shared.Application, policy.Microphone)
	if err != nil {
		return dbus.Answer{}, err
	}
	switch decided {
	case application.Allowed:
		return soundAnswer(soundYes), nil
	case application.Unanswered:
	default:
		return soundAnswer(soundNo), nil
	}
	first, dismissed := p.listen(shared.Application, l)
	if dismissed {
		return soundAnswer(soundNo), nil
	}
	answer := soundAnswer(soundAsking)
	if first {
		answer.After = func() { p.askToRecord(caller{shared: shared}) }
	}
	return answer, nil
}

func soundAnswer(word string) dbus.Answer {
	return dbus.Answer{Signature: "a{sas}v", Values: []any{soundWords(word), dbus.StringVariant("")}}
}

func soundWords(word string) []any { return []any{dbus.Entry{Key: "answer", Value: []any{word}}} }

// listen reports whether this is the first one who wants to know, so that there is only one question.
func (p *Portal) listen(name string, l listener) (first, dismissed bool) {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	if p.microphones.dismissed[l.instance] {
		return false, true
	}
	if p.microphones.open == nil {
		p.microphones.open, p.microphones.dismissed = map[string][]listener{}, map[string]bool{}
	}
	others := p.microphones.open[name]
	if !slices.Contains(others, l) {
		p.microphones.open[name] = append(others, l)
	}
	return len(others) == 0, false
}

func (p *Portal) askToRecord(c caller) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go cancelAfter(ctx, func() bool {
		return slices.ContainsFunc(p.listeners(c.shared.Application), func(l listener) bool { return p.runs(l.instance) })
	}, cancel)
	allowed, err := p.askFor(ctx, c, policy.Microphone)
	if err != nil && !errors.Is(err, dialog.ErrClosed) && ctx.Err() == nil {
		p.Log("ask about the microphone for %s: %v", c.key(), err)
	}
	word := soundNo
	if allowed {
		word = soundYes
	}
	for _, l := range p.stopListening(c.shared.Application, err != nil) {
		if err := p.Bus.Tell(l.sender, permissionStorePath, PermissionStore, "Changed", "ssbva{sas}",
			microphoneTable, l.instance, false, dbus.StringVariant(""), soundWords(word)); err != nil {
			p.Log("tell about the microphone for %s: %v", l.instance, err)
		}
	}
}

// cancelAfter closes a question once its application does not run anymore.
func cancelAfter(ctx context.Context, runs func() bool, cancel func()) {
	ticker := time.NewTicker(lookAgain)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if !runs() {
				cancel()
				return
			}
		}
	}
}

func (p *Portal) runs(instance string) bool {
	shared, err := p.Running(instance)
	return err != nil || shared.Application != ""
}

func (p *Portal) listeners(name string) []listener {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	return slices.Clone(p.microphones.open[name])
}

func (p *Portal) stopListening(name string, dismissed bool) []listener {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	list := p.microphones.open[name]
	delete(p.microphones.open, name)
	for _, l := range list {
		if dismissed {
			p.microphones.dismissed[l.instance] = true
		}
	}
	return list
}
