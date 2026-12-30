package portal

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/jmeekerdev/calypso/internal/application"
	"github.com/jmeekerdev/calypso/internal/policy"
)

// agent is an application with a proxy, whose hosts are remembered.
type agent struct {
	*desktop
	mutex      sync.Mutex
	remembered []string
	running    bool
}

func newAgent(t *testing.T, answers ...string) *agent {
	a := &agent{desktop: newDesktop(t), running: true}
	a.answers = answers
	a.Running = func(string) (application.Shared, error) {
		a.mutex.Lock()
		defer a.mutex.Unlock()
		if !a.running {
			return application.Shared{}, nil
		}
		return application.Shared{Application: "agent"}, nil
	}
	a.Manage = func(change *application.Change) ([]application.Permissions, error) {
		a.mutex.Lock()
		defer a.mutex.Unlock()
		if change != nil {
			if *change != (application.Change{Application: "agent", Host: change.Host, Answer: application.Allowed}) {
				return nil, fmt.Errorf("changed %+v", change)
			}
			a.remembered = append(a.remembered, change.Host)
		}
		return []application.Permissions{{Application: "other", Hosts: []string{"other.org"}}, {Application: "agent", Hosts: slices.Clone(a.remembered)}}, nil
	}
	return a
}

func (a *agent) may(t *testing.T, instance, host string) bool {
	t.Helper()
	c := caller{sender: ":1.9", shared: application.Shared{Application: "agent", Instance: instance, Granted: []policy.Permission{policy.NetworkHosts}}}
	answer, err := a.answerHost(MayConnect(host), c)
	if err != nil || answer.Signature != "b" {
		t.Errorf("%s: answered %+v, %v", host, answer, err)
		return false
	}
	return answer.Values[0].(bool)
}

func TestAnswersAboutHostsLastAsLongAsTheUserWants(t *testing.T) {
	for reply, want := range map[string]struct{ first, later, remembered bool }{
		`{"answer":"always"}`: {true, true, true}, `{"answer":"now"}`: {true, false, false}, `{"answer":"no"}`: {}, `{"answer":"x"}`: {}, `{}`: {}, "": {},
	} {
		a := newAgent(t, reply, "")
		for range 2 {
			if got := a.may(t, "app-agent-1", "example.org"); got != want.first {
				t.Errorf("%q: got %v", reply, got)
			}
		}
		if len(a.asked) != 1 || a.asked[0] != `{"kind":"host","application":"agent","icon":"","host":"example.org"}` {
			t.Errorf("%q: asked %q", reply, a.asked)
		}
		if got := a.may(t, "app-agent-2", "example.org"); got != want.later || slices.Contains(a.remembered, "example.org") != want.remembered {
			t.Errorf("%q: got %v after the next start, remembered %q", reply, got, a.remembered)
		}
	}
}

func TestQuestionsAboutHostsComeOneAfterTheOther(t *testing.T) {
	a := newAgent(t, `{"answer":"now"}`, `{"answer":"now"}`)
	var open, most int
	show := a.Open
	a.Open = func(ctx context.Context) (Dialog, error) {
		a.mutex.Lock()
		open++
		most = max(most, open)
		a.mutex.Unlock()
		d, err := show(ctx)
		return counted{d, func() { a.mutex.Lock(); open--; a.mutex.Unlock() }}, err
	}
	var all sync.WaitGroup
	for i := range 20 {
		all.Go(func() {
			if !a.may(t, "app-agent-1", []string{"a.org", "b.org"}[i%2]) {
				t.Error("refused")
			}
		})
	}
	all.Wait()
	if len(a.asked) != 2 || most != 1 {
		t.Errorf("asked %q, %d at once", a.asked, most)
	}
}

type counted struct {
	Dialog
	closed func()
}

func (c counted) Close() { c.Dialog.Close(); c.closed() }

func TestQuestionsAboutHostsEndWithTheApplication(t *testing.T) {
	a := newAgent(t) // Nobody answers.
	a.Open = func(ctx context.Context) (Dialog, error) {
		a.mutex.Lock()
		defer a.mutex.Unlock()
		a.running = false
		return window{a.desktop, ctx}, nil
	}
	var all sync.WaitGroup
	for _, host := range []string{"a.org", "b.org"} {
		all.Go(func() {
			if a.may(t, "app-agent-1", host) {
				t.Error("allowed")
			}
		})
	}
	all.Wait()
	if len(a.asked) != 1 {
		t.Errorf("asked %q", a.asked)
	}
}

func TestAnApplicationCannotPileUpQuestions(t *testing.T) {
	a := newAgent(t)
	c := caller{shared: application.Shared{Application: "agent"}}
	for range mostWaiting {
		if _, _, err := a.queue(c); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := a.queue(c); err == nil {
		t.Error("there is no limit")
	}
}

func TestOnlyApplicationsWithAProxyAskAboutHosts(t *testing.T) {
	d := newDesktop(t)
	for _, pid := range []int{notesPID, otherPID, plainPID} {
		m := MayConnect("example.org")
		m.Sender = fmt.Sprintf(":1.%d", pid)
		if answer, err := d.Handle(m); err == nil {
			t.Errorf("%d got %+v", pid, answer)
		}
	}
	d.shared[notesPID] = application.Shared{Application: "notes-package", Granted: []policy.Permission{policy.NetworkHosts}}
	for _, host := range []string{"Example.org", "*.org", "a\nb", "", strings.Repeat("a", 300)} {
		m := MayConnect(host)
		m.Sender = fmt.Sprintf(":1.%d", notesPID)
		if answer, err := d.Handle(m); err == nil {
			t.Errorf("%q got %+v", host, answer)
		}
	}
	if len(d.asked) != 0 {
		t.Errorf("asked %q", d.asked)
	}
}

func TestToolkitsLearnAboutTheProxy(t *testing.T) {
	for permission, want := range map[policy.Permission]struct {
		proxy  string
		online bool
	}{policy.NetworkHosts: {"http://127.0.0.1:3128", true}, policy.NetworkClient: {"direct://", true}, policy.OpenLinks: {"direct://", false}} {
		c := call{caller: caller{shared: application.Shared{Application: "a", Granted: []policy.Permission{permission}}}}
		found, err := proxies["Lookup"].run(nil, c)
		available, problem := network["GetAvailable"].run(nil, c)
		if err != nil || problem != nil || found.Values[0].([]any)[0] != want.proxy || available.Values[0] != want.online {
			t.Errorf("%s: got %+v and %+v", permission, found, available)
		}
	}
}
