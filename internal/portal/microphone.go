package portal

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/jmeekerdev/calypso/internal/application"
	"github.com/jmeekerdev/calypso/internal/dbus"
	"github.com/jmeekerdev/calypso/internal/dialog"
	"github.com/jmeekerdev/calypso/internal/layout"
	"github.com/jmeekerdev/calypso/internal/policy"
)

// mayRecord is the only method of our own interface.
const mayRecord = "MayRecord"

// lookAgain is how often a question checks whether its application still runs.
const lookAgain = time.Second

// microphones are the open questions, by application.
type microphones struct {
	open map[string]*microphoneQuestion
	// dismissed are running applications whose question was closed, which must not come again and again.
	dismissed map[string]bool
}

// microphoneQuestion is one for all running instances of an application.
type microphoneQuestion struct {
	instances []string
	// done is closed after allowed is set.
	done    chan struct{}
	allowed bool
}

// MayRecord is the call with which the program that has started an application asks whether that may record.
func MayRecord() dbus.Message {
	return dbus.Message{Destination: layout.Portal, Path: desktopPath, Interface: layout.Microphone, Member: mayRecord}
}

// answerMicrophone waits until the user has decided. An application that calls this itself learns only about itself.
func (p *Portal) answerMicrophone(m dbus.Message, c caller) (dbus.Answer, error) {
	if m.Member != mayRecord || m.Path != desktopPath || m.Signature != "" {
		return dbus.Answer{}, dbus.Error{Name: busName + ".Error.UnknownMethod", Text: "there is only " + mayRecord}
	}
	if !c.isolated() {
		return dbus.Answer{}, refused("only isolated applications need to ask")
	}
	decided, err := p.answerFor(c.shared.Application, policy.Microphone)
	if err != nil {
		return dbus.Answer{}, err
	}
	if decided != application.Unanswered {
		return one("b", decided == application.Allowed)
	}
	return one("b", p.askToRecord(c))
}

// askToRecord shows a single question, no matter how many instances want to know.
func (p *Portal) askToRecord(c caller) bool {
	q, first := p.joinQuestion(c)
	if q == nil {
		return false
	}
	if !first {
		<-q.done
		return q.allowed
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go cancelAfter(ctx, func() bool { return slices.ContainsFunc(p.askingInstances(q), p.runs) }, cancel)
	allowed, err := p.askFor(ctx, c, policy.Microphone)
	if err != nil && !errors.Is(err, dialog.ErrClosed) && ctx.Err() == nil {
		p.Log("ask about the microphone for %s: %v", c.key(), err)
	}
	p.endQuestion(c, q, allowed, err != nil)
	return allowed
}

// joinQuestion returns nothing if the instance has had its question.
func (p *Portal) joinQuestion(c caller) (q *microphoneQuestion, first bool) {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	if p.microphones.dismissed[c.shared.Instance] {
		return nil, false
	}
	if p.microphones.open == nil {
		p.microphones.open, p.microphones.dismissed = map[string]*microphoneQuestion{}, map[string]bool{}
	}
	q = p.microphones.open[c.key()]
	if first = q == nil; first {
		q = &microphoneQuestion{done: make(chan struct{})}
		p.microphones.open[c.key()] = q
	}
	q.instances = append(q.instances, c.shared.Instance)
	return q, first
}

func (p *Portal) askingInstances(q *microphoneQuestion) []string {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	return slices.Clone(q.instances)
}

func (p *Portal) endQuestion(c caller, q *microphoneQuestion, allowed, dismissed bool) {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	delete(p.microphones.open, c.key())
	if dismissed {
		for _, instance := range q.instances {
			p.microphones.dismissed[instance] = true
		}
	}
	q.allowed = allowed
	close(q.done)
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
