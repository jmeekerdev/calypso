package applications

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"testing"

	"github.com/jmeekerdev/calypso/internal/accounts"
	"github.com/jmeekerdev/calypso/internal/application"
	"github.com/jmeekerdev/calypso/internal/policy"
)

func TestFilesAreRememberedUntilRevoked(t *testing.T) {
	store := answers{dir: t.TempDir()}
	files := func() []string {
		t.Helper()
		given, err := store.of(1000)
		if err != nil {
			t.Fatal(err)
		}
		return given["notes"].Files
	}
	err := errors.Join(
		store.remember(1000, "notes", []string{"/a", "/b"}), store.remember(1000, "notes", []string{"/a", "/c", "/c"}),
		store.change(1000, application.Change{Application: "notes", Permission: policy.Camera, Answer: application.Allowed}))
	if got := files(); err != nil || !slices.Equal(got, []string{"/b", "/a", "/c"}) {
		t.Errorf("got %q, %v", got, err)
	}
	err = store.change(1000, application.Change{Application: "notes", File: "/a", Answer: application.Revoked})
	if got := files(); err != nil || !slices.Equal(got, []string{"/b", "/c"}) {
		t.Errorf("got %q, %v", got, err)
	}
	for i := range mostRemembered {
		if err := store.remember(1000, "notes", []string{fmt.Sprint("/", i)}); err != nil {
			t.Fatal(err)
		}
	}
	if got := files(); len(got) != mostRemembered || got[0] != "/0" {
		t.Errorf("%d files, first %s", len(got), got[0])
	}
	if err := store.change(1000, application.Change{Application: "notes"}); err != nil || len(files()) != 0 {
		t.Errorf("still has %d files, %v", len(files()), err)
	}
}

func TestArgumentsNameFilesInside(t *testing.T) {
	r := application.Request{Arguments: []string{"-x", "a.txt", "file:///home/ann/b%20c"}, Files: []application.Argument{
		{Index: 1, Path: "/home/ann/a.txt"}, {Index: 2, Path: "/home/ann/b c", Link: true},
	}}
	got, err := translate(r, "")
	want := []string{"-x", application.Inside("/home/ann/a.txt"), application.Link(application.Inside("/home/ann/b c"))}
	if err != nil || !slices.Equal(got, want) || r.Arguments[1] != "a.txt" {
		t.Errorf("got %q, %v", got, err)
	}
	for _, index := range []int{-1, 3} {
		if _, err := translate(application.Request{Arguments: r.Arguments, Files: []application.Argument{{Index: index, Path: "/a"}}}, ""); err == nil {
			t.Errorf("accepted the position %d", index)
		}
	}
}

func TestOnlyOwnRunningApplicationsAreShared(t *testing.T) {
	s := Server{instances: map[int]*instance{}}
	i := &instance{start: start{name: "app-notes-1", user: accounts.User{UID: 1000}, application: policy.Application{Name: "notes"}}, ready: make(chan struct{}), program: fake{}}
	close(i.ready)
	forget := s.register(7, i)
	ask := func(uid uint32, r application.Share, files ...*os.File) application.Shared {
		return s.share(accounts.User{UID: uid}, r, nil, files)
	}
	if got := ask(1000, application.Share{PID: 7}); got.Application != "notes" || got.Instance != "app-notes-1" || got.Error != "" {
		t.Errorf("got %+v", got)
	}
	if got := ask(1000, application.Share{PID: 7, Paths: []string{"/a"}}); got.Error == "" {
		t.Errorf("a file is missing: %+v", got)
	}
	if ask(1001, application.Share{PID: 7}).Application != "" || ask(1000, application.Share{PID: 8}).Application != "" {
		t.Error("told about a process that is something else")
	}
	if got := ask(1000, application.Share{Instance: "app-notes-1"}); got.Application != "notes" {
		t.Errorf("by its name: %+v", got)
	}
	if ask(1001, application.Share{Instance: "app-notes-1"}).Application != "" || ask(1000, application.Share{Instance: "app-notes-2"}).Application != "" {
		t.Error("told about something else")
	}
	forget()
	if ask(1000, application.Share{PID: 7}).Application != "" {
		t.Error("still known after the end")
	}
}

// running stands for a program that has started.
type running struct{ Program }

func TestCopiesAreTheSameApplicationOfTheSameUser(t *testing.T) {
	s := Server{instances: map[int]*instance{}}
	started, starting := make(chan struct{}), make(chan struct{})
	close(started)
	add := func(pid int, name string, uid uint32, ready chan struct{}, program Program) *instance {
		i := &instance{start: start{user: accounts.User{UID: uid}, application: policy.Application{Name: name}}, ready: ready, program: program}
		s.register(pid, i)
		return i
	}
	first := add(1, "notes", 1000, started, running{})
	add(2, "notes", 1001, started, running{})
	add(3, "other", 1000, started, running{})
	add(4, "notes", 1000, starting, nil)
	add(5, "notes", 1000, started, nil)
	if got := s.copies(add(6, "notes", 1000, starting, nil)); len(got) != 1 || got[0] != first {
		t.Errorf("got %d copies", len(got))
	}
}
