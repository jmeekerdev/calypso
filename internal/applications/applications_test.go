package applications

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/jmeekerdev/calypso/internal/application"
	"github.com/jmeekerdev/calypso/internal/confine"
	"github.com/jmeekerdev/calypso/internal/mounts"
	"github.com/jmeekerdev/calypso/internal/peer"
	"github.com/jmeekerdev/calypso/internal/policy"
)

func TestEachUserFindsTheirOwnApplications(t *testing.T) {
	root := t.TempDir()
	m := policy.Policy{Applications: []policy.Application{
		{Name: "terminal", Trusted: true}, {Name: "notes", Users: []string{"ann"}}, {Name: "other-notes", Users: []string{"bob"}},
	}}
	for _, p := range m.Applications {
		dir := filepath.Join(root, "applications", p.Name, "usr/bin")
		if err := errors.Join(os.MkdirAll(dir, 0o755), os.Symlink("/nowhere", filepath.Join(dir, "notes")), os.Symlink("x", filepath.Join(dir, p.Name+"-only"))); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct{ user, program, want string }{
		{"ann", "notes", "notes"}, {"bob", "notes", "other-notes"}, {"eve", "notes", ""}, {"ann", "terminal-only", ""}, {"ann", "missing", ""},
		{"ann", "../bin/notes", ""}, {"ann", "..", ""}, {"ann", "", ""},
	} {
		if p, err := find(m, root, tc.user, tc.program); p.Name != tc.want || (err == nil) != (tc.want != "") {
			t.Errorf("%s gets %q for %q, %v", tc.user, p.Name, tc.program, err)
		}
	}
}

func TestIDsFollowTheHighestOne(t *testing.T) {
	const first, last = policy.FirstApplicationID, policy.LastApplicationID
	for _, tc := range []struct {
		taken []uint32
		want  uint32
	}{{nil, first}, {[]uint32{0, first + 7, first + 2}, first + 8}, {[]uint32{last}, 0}, {[]uint32{last + 5}, first}} {
		if got, err := nextID(tc.taken); got != tc.want || (err == nil) != (tc.want != 0) {
			t.Errorf("after %v: got %d, %v", tc.taken, got, err)
		}
	}
}

func sampleSpec(at places) confine.Spec {
	p := policy.Application{Name: "notes", Permissions: []policy.Permission{policy.GPUGraphics}}
	r := application.Request{Program: "notes", Arguments: []string{"-x"}, Environment: []string{"TOKEN=1", "LANG=de", "HOME=/home/ann"}}
	return spec(p, r, at)
}

func TestSpecContainsOnlyWhatWasDeclared(t *testing.T) {
	s := sampleSpec(places{id: 1048600, data: "/data", runtime: "/runtime"})
	if !s.Graphics || s.Client || s.Server || s.UID != 1048600 || s.GID != 1048600 {
		t.Errorf("rights %+v", s)
	}
	if !slices.Equal(s.Command, []string{"/usr/bin/notes", "-x"}) {
		t.Errorf("command %q", s.Command)
	}
	want := []confine.Shown{{Source: "/data", Target: "/home/user", Directory: true}, {Source: "/runtime", Target: "/run/user/1048600", Directory: true}}
	if !slices.Equal(s.Shown, want) {
		t.Errorf("shown %+v", s.Shown)
	}
}

func TestEnvironmentTellsNothingAboutTheUser(t *testing.T) {
	environment := strings.Join(sampleSpec(places{}).Environment, " ")
	for _, text := range []string{"TOKEN", "ann", "WAYLAND"} {
		if strings.Contains(environment, text) {
			t.Errorf("%s in %q", text, environment)
		}
	}
	if !strings.Contains(environment, "LANG=de") {
		t.Errorf("no language in %q", environment)
	}
	if s := sampleSpec(places{sockets: &sockets{}, accepted: []string{application.Display}}); len(s.Shown) != 3 || !slices.Contains(s.Environment, "WAYLAND_DISPLAY=/run/wayland.sock") {
		t.Errorf("no display: %+v", s)
	}
}

func TestOnlyPeopleInTheirOwnSessionsAreServed(t *testing.T) {
	m := policy.Policy{Users: []policy.User{{Name: "ann", UID: 1000, Shell: "/usr/bin/sh"}, {Name: "web", UID: 80}}}
	session := ""
	s := Server{System: func() policy.Policy { return m }, UserOf: func(int) (string, error) {
		if session == "" {
			return "", errors.New("no session")
		}
		return session, nil
	}}
	for _, tc := range []struct {
		session string
		uid     uint32
		want    bool
	}{{"ann", 1000, true}, {"ann", 0, false}, {"ann", 1048576, false}, {"web", 80, false}, {"", 1000, false}} {
		session = tc.session
		if u, err := s.identify(peer.Peer{UID: tc.uid}); (err == nil) != tc.want || tc.want && u.Name != tc.session {
			t.Errorf("%+v: got %+v, %v", tc, u, err)
		}
	}
}

func TestStoppedServersStartNothing(t *testing.T) {
	s := Server{count: map[string]int{}}
	name, err := s.enter("ann", "notes")
	if err != nil || name != "app-notes-1" {
		t.Fatalf("got %q, %v", name, err)
	}
	s.leave("ann")
	s.count["ann"] = mostPerUser
	if _, err := s.enter("ann", "notes"); err == nil {
		t.Error("there is no limit")
	}
	s.Stop()
	if _, err := s.enter("bob", "notes"); err == nil {
		t.Error("started after the stop")
	}
}

type fake struct{ signals chan syscall.Signal }

func (f fake) End() (syscall.WaitStatus, error)  { return 0, nil }
func (f fake) Signal(number syscall.Signal)      { f.signals <- number }
func (f fake) Kill()                             {}
func (f fake) Show(map[string]mounts.Lent) error { return nil }

func TestApplicationIsAskedToEndWithItsStarter(t *testing.T) {
	path := filepath.Join(t.TempDir(), "socket")
	listener, err := net.ListenUnix("unixpacket", &net.UnixAddr{Name: path, Net: "unixpacket"})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	socket, err := net.DialUnix("unixpacket", nil, &net.UnixAddr{Name: path, Net: "unixpacket"})
	if err != nil {
		t.Fatal(err)
	}
	server, err := listener.AcceptUnix()
	if err != nil {
		t.Fatal(err)
	}
	client, f := application.NewConnection(socket), fake{signals: make(chan syscall.Signal, 3)}
	for _, number := range []syscall.Signal{syscall.SIGHUP, syscall.SIGSTOP} {
		if err := client.Send(application.Signal{Number: number}); err != nil {
			t.Fatal(err)
		}
	}
	if err := client.Close(); err != nil {
		t.Fatal(err)
	}
	passSignals(application.NewConnection(server), f)
	if first, second := <-f.signals, <-f.signals; first != syscall.SIGHUP || second != syscall.SIGTERM || len(f.signals) != 0 {
		t.Errorf("got %v and %v", first, second)
	}
}

func TestOutcomeIsThatOfAShell(t *testing.T) {
	for status, want := range map[syscall.WaitStatus]int{0: 0, 3 << 8: 3, syscall.WaitStatus(syscall.SIGKILL): 137} {
		if got := outcome(status, nil).Status; got != want {
			t.Errorf("%d: got %d, want %d", status, got, want)
		}
	}
}

func TestCrashesAreContained(t *testing.T) {
	err := contained(func() error {
		var nothing *places
		return errors.New(nothing.data)
	})
	if err == nil || !strings.Contains(err.Error(), "crash: ") {
		t.Errorf("got %v", err)
	}
	if err := contained(func() error { return nil }); err != nil {
		t.Error(err)
	}
}
