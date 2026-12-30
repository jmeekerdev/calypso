package applications

import (
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/jmeekerdev/calypso/internal/accounts"
	"github.com/jmeekerdev/calypso/internal/application"
	"github.com/jmeekerdev/calypso/internal/crash"
	"github.com/jmeekerdev/calypso/internal/layout"
	"github.com/jmeekerdev/calypso/internal/policy"
	"github.com/jmeekerdev/calypso/internal/terminal"
	"github.com/jmeekerdev/calypso/internal/testsockets"
)

// strangeServer knows ann, who has one application. It cannot start anything.
func strangeServer(t testing.TB, dir string) *Server {
	t.Helper()
	pack, second := filepath.Join(dir, "package"), filepath.Join(dir, "second")
	for _, program := range []string{filepath.Join(pack, programs, "notes"), filepath.Join(second, programs, "agent")} {
		if err := errors.Join(os.MkdirAll(filepath.Dir(program), 0o700), os.WriteFile(program, nil, 0o700)); err != nil {
			t.Fatal(err)
		}
	}
	notes := policy.Application{Name: "notes", Package: pack, Permissions: []policy.Permission{policy.Camera, policy.NetworkClient}}
	agent := policy.Application{Name: "agent", Package: second, Permissions: []policy.Permission{policy.CurrentFolder, policy.DevelopmentTools}}
	s := &Server{
		Policy: func() (policy.Policy, error) {
			return policy.Policy{Applications: []policy.Application{notes, agent}, NixStore: "/nonexistent"}, nil
		},
		UserOf: func(int) (uint32, error) { return uint32(os.Getuid()), nil },
		Account: func(uid uint32) (accounts.User, error) {
			return accounts.User{Name: "ann", UID: uid, Home: dir, Shell: "/bin/sh"}, nil
		},
		count: map[string]int{}, instances: map[int]*instance{}, Log: t.Logf,
	}
	s.answers.dir = filepath.Join(dir, "answers")
	// A file instead of the directory for data stops each start after its request was checked.
	s.data.dir = filepath.Join(pack, programs, "notes")
	return s
}

// requests are of all kinds.
var requests = []application.Request{
	{Program: "notes", Arguments: []string{"x"}, Environment: []string{"LANG=C"}, Files: []application.Argument{{Index: 0, Path: "/a", Link: true}}},
	{Program: "../notes"},
	{Program: "notes", Terminal: &terminal.Streams{Input: true, Size: terminal.Size{Rows: 1}}},
	{Program: "agent", Folder: &application.Folder{Path: "/srv/notes", Git: true}},
	{Program: "agent", Folder: &application.Folder{Path: "/srv/notes"}, Shell: "/nix/store/cgvn1i9xaswdzv9vk8wrmhx63j3fpgnd-nix-shell-env"},
	{Manage: &application.Manage{}},
	{Manage: &application.Manage{Change: &application.Change{Application: "notes", Permission: policy.Camera, Answer: application.Allowed}}},
	{Manage: &application.Manage{Change: &application.Change{Application: "notes", File: "/a", Answer: application.Revoked}}},
	{Share: &application.Share{PID: 1, Paths: []string{"/a"}}}, {Share: &application.Share{Instance: "app-notes-1"}},
}

// FuzzRequests sends anything to the daemon, which has all rights.
func FuzzRequests(f *testing.F) {
	for _, r := range requests {
		data, err := json.Marshal(r)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(data, uint8(application.Streams+len(r.Files)+r.Folder.Count()))
	}
	null, err := os.Open(os.DevNull)
	if err != nil {
		f.Fatal(err)
	}
	dir := f.TempDir()
	s := strangeServer(f, dir)
	if err := os.MkdirAll(s.answers.dir, 0o700); err != nil {
		f.Fatal(err)
	}
	f.Fuzz(func(t *testing.T, data []byte, files uint8) {
		var r application.Request
		if json.Unmarshal(data, &r) == nil {
			checkArguments(t, r)
		}
		ours, theirs := testsockets.Pair(t, syscall.SOCK_SEQPACKET)
		numbers := make([]int, files%8)
		for i := range numbers {
			numbers[i] = int(null.Fd())
		}
		if _, _, err := theirs.WriteMsgUnix(data, syscall.UnixRights(numbers...), nil); err != nil {
			return // The message is too long for the kernel.
		}
		s := &Server{Policy: s.Policy, UserOf: s.UserOf, Account: s.Account, Log: s.Log, count: map[string]int{}, instances: map[int]*instance{}}
		s.answers.dir, s.data.dir = filepath.Join(dir, "answers"), filepath.Join(dir, "package", programs, "notes")
		checkServing(t, s, ours)
	})
}

func checkServing(t *testing.T, s *Server, socket *net.UnixConn) {
	if err := crash.Contain(func() error { return s.serve(socket) }); err != nil && strings.Contains(err.Error(), "crash: ") {
		t.Fatal(err)
	}
	if len(s.count) > 0 || len(s.instances) > 0 || len(s.connections) > 0 {
		t.Error("the daemon still counts somebody who is gone")
	}
}

// checkArguments makes sure that files are named only where applications have them.
func checkArguments(t *testing.T, r application.Request) {
	arguments, err := translate(r, "")
	if err != nil {
		return
	}
	for _, file := range r.Files {
		if application.CheckPath(file.Path) != nil {
			continue
		}
		path := arguments[file.Index]
		if link, ok := application.FromLink(path); ok {
			path = link
		}
		if !strings.HasPrefix(filepath.Clean(path), layout.ApplicationFiles+"/") {
			t.Errorf("%q leads to %q", file.Path, path)
		}
	}
}

func TestConnectionsOfAnAccountAreLimited(t *testing.T) {
	var s Server
	for range mostConnections {
		if !s.connect(1000) {
			t.Fatal("too few connections")
		}
	}
	if s.connect(1000) || !s.connect(1001) {
		t.Error("the limit does not hold for each account")
	}
	if s.disconnect(1000); !s.connect(1000) {
		t.Error("a connection that is gone still counts")
	}
}

// The daemon ends all applications when it ends itself.
func TestTheDaemonSurvivesWithoutFreeFiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "socket")
	listener := listenAt(t, path)
	s := strangeServer(t, t.TempDir())
	failed := make(chan struct{}, 100)
	s.Log = func(string, ...any) {
		select {
		case failed <- struct{}{}:
		default:
		}
	}
	ended := make(chan error, 1)
	go func() { ended <- s.Serve(listener) }()
	release := exhaustFiles(t, path)
	select {
	case <-failed:
	case err := <-ended:
		t.Fatalf("the daemon has ended: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("nothing has failed")
	}
	release()
	_ = listener.Close()
	if err := <-ended; err == nil {
		t.Error("the daemon goes on without its socket")
	}
}

func listenAt(t *testing.T, path string) *net.UnixListener {
	t.Helper()
	listener, err := net.ListenUnix("unixpacket", &net.UnixAddr{Name: path, Net: "unixpacket"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	return listener
}

// exhaustFiles connects to a socket and leaves this process no file for the other end.
func exhaustFiles(t *testing.T, path string) (release func()) {
	t.Helper()
	var limit syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_NOFILE, &limit); err != nil {
		t.Fatal(err)
	}
	// The next file gets the lowest free number, which is the limit from now on.
	client, err := syscall.Socket(syscall.AF_UNIX, syscall.SOCK_SEQPACKET|syscall.SOCK_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	free, err := syscall.Dup(client)
	if err != nil {
		t.Fatal(err)
	}
	_ = syscall.Close(free)
	if err := syscall.Setrlimit(syscall.RLIMIT_NOFILE, &syscall.Rlimit{Cur: uint64(free), Max: limit.Max}); err != nil {
		t.Fatal(err)
	}
	release = sync.OnceFunc(func() {
		_ = syscall.Setrlimit(syscall.RLIMIT_NOFILE, &limit)
		_ = syscall.Close(client)
	})
	t.Cleanup(release)
	if err := syscall.Connect(client, &syscall.SockaddrUnix{Name: path}); err != nil {
		t.Fatal(err)
	}
	return release
}
