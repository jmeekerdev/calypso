package applications

import (
	"errors"
	"fmt"
	"maps"
	"net"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"syscall"
	"time"

	"github.com/jmeekerdev/calypso/internal/accounts"
	"github.com/jmeekerdev/calypso/internal/application"
	"github.com/jmeekerdev/calypso/internal/confine"
	"github.com/jmeekerdev/calypso/internal/crash"
	"github.com/jmeekerdev/calypso/internal/layout"
	"github.com/jmeekerdev/calypso/internal/mounts"
	"github.com/jmeekerdev/calypso/internal/peer"
	"github.com/jmeekerdev/calypso/internal/policy"
	"github.com/jmeekerdev/calypso/internal/process"
)

const (
	// answerTime is how long the other side may take until the application starts.
	answerTime = 10 * time.Second
	// farewell is how long an application may go on after whoever has started it is gone.
	farewell = 2 * time.Second
	// mostPerUser keeps a user from filling the daemon's tables.
	mostPerUser = 200
	// mostConnections also has room for questions about them.
	mostConnections = 2 * mostPerUser
	// pause is how long the daemon waits when it cannot accept connections.
	pause = 100 * time.Millisecond
)

// Program is a started application.
type Program interface {
	End() (result syscall.WaitStatus, problem error)
	Signal(number syscall.Signal)
	Kill()
	// Opened are the other ends of what it has inside.
	Opened() confine.Opened
	// Stopped waits until the program stops, which is true, or ends.
	Stopped() bool
	// Show makes files visible at paths inside.
	Show(files map[string]mounts.Lent) error
}

// Server starts applications for whoever asks, as long as they are logged in.
type Server struct {
	// Policy returns the present one.
	Policy func() (policy.Policy, error)
	// UserOf returns the ID of the user in whose session a process runs.
	UserOf func(pid int) (uint32, error)
	// Account returns the account with an ID.
	Account func(uid uint32) (accounts.User, error)
	Launch  func(process.Application) (Program, error)
	// Owners returns a user namespace that gives the files of one account to another.
	Owners func(uid, gid, other uint32) (*os.File, error)
	// OpenPorts lets an account reach these TCP ports of the machine itself, and no others.
	OpenPorts func(id uint32, ports []uint16) error
	// HideNetwork keeps applications from seeing the connections of others.
	HideNetwork func() error
	Log         func(format string, args ...any)

	data    data
	runtime runtime
	answers answers
	mutex   sync.Mutex // Protects the fields below.
	stopped bool
	last    int
	count   map[string]int
	// connections are how many each account has open, also those that may not ask for anything.
	connections map[uint32]int
	running     sync.WaitGroup
	// instances are what runs, by the process that has asked for it.
	instances map[int]*instance
}

// Listen creates the socket, which everyone can reach. Who asks is checked for each connection.
func (s *Server) Listen() (*net.UnixListener, error) {
	s.data.dir, s.runtime.dir, s.answers.dir = layout.ApplicationData, layout.ApplicationRuntime, layout.PermissionStore
	s.runtime.users, s.count, s.instances = map[uint32]int{}, map[string]int{}, map[int]*instance{}
	if err := os.MkdirAll(s.runtime.dir, 0o700); err != nil {
		return nil, err
	}
	// After a crash, the old socket is still there.
	if err := os.Remove(layout.Socket); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	listener, err := net.ListenUnix("unixpacket", &net.UnixAddr{Name: layout.Socket, Net: "unixpacket"})
	if err != nil {
		return nil, err
	}
	return listener, os.Chmod(layout.Socket, 0o666)
}

// Serve answers until the listener is closed.
func (s *Server) Serve(listener *net.UnixListener) error {
	for {
		socket, err := listener.AcceptUnix()
		if errors.Is(err, net.ErrClosed) {
			return err
		}
		if err != nil {
			// There may be too many open files, which is no reason to end all applications.
			s.Log("accept a connection: %v", err)
			time.Sleep(pause)
			continue
		}
		go func() {
			defer func() { _ = socket.Close() }()
			if err := crash.Contain(func() error { return s.serve(socket) }); err != nil {
				s.Log("application: %v", err)
			}
		}()
	}
}

// Stop returns once all applications have ended. Without their sessions, they do so by themselves.
func (s *Server) Stop() {
	s.mutex.Lock()
	s.stopped = true
	s.mutex.Unlock()
	s.running.Wait()
}

// serve finds out who is at the other end, and answers unless they have too many connections.
func (s *Server) serve(socket *net.UnixConn) error {
	if err := socket.SetReadDeadline(time.Now().Add(answerTime)); err != nil {
		return err
	}
	client, err := peer.Of(socket)
	if err != nil {
		return err
	}
	// The pidfd keeps the ID of the process valid until the end.
	defer func() { _ = client.Process.Close() }()
	if !s.connect(client.UID) {
		return fmt.Errorf("the user %d has too many connections", client.UID)
	}
	defer s.disconnect(client.UID)
	return s.answer(socket, client)
}

// answer is for a question about applications, or starts one and stays until it has ended.
func (s *Server) answer(socket *net.UnixConn, client peer.Peer) error {
	connection := application.NewConnection(socket)
	var request application.Request
	files, err := connection.Receive(&request)
	defer func() { application.CloseAll(files) }()
	if err != nil {
		return err
	}
	user, err := s.identify(client)
	switch {
	case request.Manage != nil:
		return connection.Send(s.manage(user, err, *request.Manage))
	case request.Share != nil && err != nil:
		return connection.Send(application.Shared{Error: err.Error()})
	case request.Share != nil:
		return connection.Send(s.share(user, *request.Share, client.Process, files))
	case err == nil && len(files) != application.Streams+len(request.Files)+request.Folder.Count():
		err = errors.New("there must be files for input, output, errors and each file among the arguments, and the current folder")
	}
	if err != nil {
		return connection.Send(application.Started{Error: err.Error()})
	}
	a, err := s.choose(user, request)
	if err != nil {
		return connection.Send(application.Started{Error: err.Error()})
	}
	defer s.leave(user.Name)
	a.starter = client
	a.take(files)
	return s.run(socket, a)
}

// choose finds out what to start with which permissions. If it succeeds, leave must follow.
func (s *Server) choose(user accounts.User, r application.Request) (start, error) {
	m, err := s.Policy()
	if err != nil {
		return start{}, err
	}
	p, err := find(m, user.Name, r.Program)
	if err != nil {
		return start{}, err
	}
	given, err := s.answers.of(user.UID)
	if err != nil {
		return start{}, err
	}
	asksToRecord := given.asks(p, policy.Microphone)
	p.Permissions = given.granted(p)
	folder, err := current(user, p, r.Folder)
	if err != nil {
		return start{}, err
	}
	if r.Arguments, err = translate(r, folder); err != nil {
		return start{}, err
	}
	name, err := s.enter(user.Name, p.Name)
	return start{name: name, user: user, application: p, request: r, folder: folder, remembered: withFolders(given[p.Name].Files, user, p), asksToRecord: asksToRecord, soundServer: m.SoundServer, shared: m.Shared, nixStore: m.NixStore}, err
}

// identify accepts only people in their own sessions, and so neither services nor other applications.
func (s *Server) identify(client peer.Peer) (accounts.User, error) {
	uid, err := s.UserOf(client.PID)
	if err != nil {
		return accounts.User{}, err
	}
	if uid != client.UID {
		return accounts.User{}, errors.New("only the user of this session can start applications in it")
	}
	user, err := s.Account(uid)
	if err == nil && !user.CanLogIn() {
		err = fmt.Errorf("%s is not a person", user.Name)
	}
	if err != nil {
		return accounts.User{}, err
	}
	return user, nil
}

// connect tells whether an account may have one more connection. If so, disconnect must follow.
func (s *Server) connect(uid uint32) bool {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if s.connections[uid] >= mostConnections {
		return false
	}
	if s.connections == nil {
		s.connections = map[uint32]int{}
	}
	s.connections[uid]++
	return true
}

func (s *Server) disconnect(uid uint32) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if s.connections[uid]--; s.connections[uid] == 0 {
		delete(s.connections, uid)
	}
}

func (s *Server) enter(user, application string) (name string, err error) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if s.stopped {
		return "", errors.New("the system is shutting down")
	}
	if s.count[user] >= mostPerUser {
		return "", errors.New("too many applications are running")
	}
	s.count[user]++
	s.last++
	s.running.Add(1)
	return fmt.Sprintf("app-%s-%d", application, s.last), nil
}

func (s *Server) leave(user string) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if s.count[user]--; s.count[user] == 0 {
		delete(s.count, user)
	}
	s.running.Done()
}

// start is an application that is about to run.
type start struct {
	name           string
	user           accounts.User
	application    policy.Application  // With only those permissions that it has now.
	request        application.Request // With arguments that are right inside.
	folder         string              // The current one, if the application gets it.
	remembered     []string
	asksToRecord   bool
	soundServer    policy.Program
	shared         string
	nixStore       string
	starter        peer.Peer
	input          *os.File // Only for those that may read it.
	output, errors *os.File
	named          []*os.File // For each file in the request.
	current        []*os.File // The current folder and what is protected in it.
}

func (s *Server) run(socket *net.UnixConn, a start) error {
	connection := application.NewConnection(socket)
	i, release, err := s.launch(connection, a)
	if err != nil {
		_ = connection.Send(application.Started{Error: err.Error()}) // The other side may have given up itself.
		return fmt.Errorf("start %s for %s: %w", a.name, a.user.Name, err)
	}
	// Whoever has started the application waits for the end of its output, which must not depend on the daemon.
	_, _, _ = a.input.Close(), a.output.Close(), a.errors.Close()
	if err := errors.Join(socket.SetReadDeadline(time.Time{}), tellStarted(connection, i)); err != nil {
		i.program.Kill()
	}
	program := i.program
	ended := make(chan struct{})
	go func() {
		passSignals(connection, program)
		select {
		case <-ended:
		case <-time.After(farewell):
			program.Kill()
		}
	}()
	result, problem := program.End()
	close(ended)
	if err := release(); err != nil {
		s.Log("%s of %s: %v", a.name, a.user.Name, err)
	}
	// The other side may be gone.
	_ = connection.Send(outcome(result, problem))
	return nil
}

// tellStarted hands over the terminal and the proxy, of which the daemon keeps nothing.
func tellStarted(connection application.Connection, i *instance) error {
	opened := i.program.Opened()
	started := application.Started{Input: i.application.Allows(policy.Terminal), Terminal: opened.Terminal != nil}
	if opened.Proxy != nil {
		started.Proxy = &application.Proxy{Hosts: i.application.Hosts}
	}
	err := errors.Join(connection.Send(started, opened.Files()...), opened.Close())
	if err != nil || !started.Terminal {
		return err
	}
	go func() {
		for i.program.Stopped() {
			if connection.Send(application.Ended{Stopped: true}) != nil {
				return
			}
		}
	}()
	return nil
}

// launch returns a function that gives back what the application has used.
func (s *Server) launch(connection application.Connection, a start) (*instance, func() error, error) {
	shell, err := shellOf(a)
	if err != nil {
		return nil, nil, err
	}
	data, id, err := s.data.open(a.user.UID, a.application.Name)
	if err != nil {
		return nil, nil, err
	}
	memory, release, err := s.runtime.open(id)
	if err != nil {
		return nil, nil, err
	}
	i := &instance{start: a, borrower: borrower{a.user.UID, a.user.GID, id, a.starter.Process}, ready: make(chan struct{})}
	// It can ask for files as soon as it runs.
	forget := s.register(a.starter.PID, i)
	defer close(i.ready)
	at := places{id: id, data: data, runtime: memory, soundServer: a.soundServer, shared: a.shared, folder: a.folder, shell: shell}
	end, err := s.launchAt(connection, i, at)
	if err != nil {
		forget()
		return nil, nil, errors.Join(err, release())
	}
	return i, func() error {
		forget()
		return errors.Join(end(), release())
	}, nil
}

// launchAt also offers the helpers that the application may need.
func (s *Server) launchAt(connection application.Connection, i *instance, at places) (release func() error, err error) {
	a := i.start
	current, err := s.lendCurrent(i.borrower, a)
	defer current.close()
	if err != nil {
		return nil, err
	}
	sockets, err := newSockets(filepath.Join(s.runtime.dir, a.name), at.id)
	if err != nil {
		return nil, err
	}
	at.sockets, at.sound = sockets, sockets.path(soundName)
	started := process.Application{Name: a.name, Output: a.output, Errors: a.errors}
	files, err := s.prepare(connection, i, &at)
	defer files.close()
	if err != nil {
		return nil, errors.Join(err, sockets.remove())
	}
	if a.application.Allows(policy.Terminal) {
		started.Input = a.input
	}
	started.Spec = spec(a.application, a.request, at)
	files.addTo(&started)
	current.addCurrent(&started)
	stopHelpers, err := s.serveHelpers(a, helpers(a.application, started.Spec, at), at)
	if err != nil {
		return nil, errors.Join(err, sockets.remove())
	}
	release = func() error {
		stopHelpers()
		return sockets.remove()
	}
	if err := s.showCopies(i); err != nil {
		s.Log("show files to running copies of %s: %v", a.name, err)
	}
	if i.program, err = s.launchProtected(a, at.id, started); err != nil {
		return nil, errors.Join(err, release())
	}
	return release, nil
}

// launchProtected keeps the application from the network of the machine before it starts.
func (s *Server) launchProtected(a start, id uint32, started process.Application) (Program, error) {
	if err := errors.Join(s.HideNetwork(), s.OpenPorts(id, a.application.LocalPorts)); err != nil {
		return nil, err
	}
	return s.Launch(started)
}

// prepare finds out what the user has of what the application may use, and collects the files for it.
func (s *Server) prepare(connection application.Connection, i *instance, at *places) (lent, error) {
	files, err := s.lend(i.borrower, paths(i.request.Files), i.named)
	if err != nil {
		return files, err
	}
	decision, remembered, err := offer(connection, i.start, at.sockets)
	defer application.CloseAll(remembered)
	if err != nil {
		return files, err
	}
	at.accepted = decision.Sockets
	if err := linkUserSockets(i.application, *at); err != nil {
		return files, err
	}
	// What cannot be lent anymore is as good as gone, which must not keep the application from starting.
	again, _ := s.lend(i.borrower, decision.Files, remembered)
	for path, file := range again {
		if _, named := files[path]; named {
			_ = file.Mount.Close()
			continue
		}
		files[path] = file
	}
	if err := files.protect(i.user, i.application); err != nil {
		return files, err
	}
	i.files = slices.Sorted(maps.Keys(files))
	if err := linkFolders(at.data, i.user, i.application, i.files); err != nil {
		s.Log("link the folders of %s: %v", i.name, err)
	}
	return files, nil
}

// offer creates what the application may use, and returns what the user has of it.
func offer(connection application.Connection, a start, s *sockets) (application.Decision, []*os.File, error) {
	names := []string{application.Display, application.Bus}
	plays, records := a.application.Allows(policy.AudioPlayback), a.application.Allows(policy.Microphone)
	if plays || records || a.asksToRecord {
		names = append(names, application.Sound)
	}
	userSockets := userSockets(a.application)
	names = append(names, slices.Sorted(maps.Keys(userSockets))...)
	for _, name := range names {
		if err := s.listen(name); err != nil {
			return application.Decision{}, nil, err
		}
	}
	busNames, err := busNames(a.application)
	if err != nil {
		return application.Decision{}, nil, err
	}
	return s.offer(connection, application.Offer{
		Application: a.application.Name, Instance: a.name, BusNames: busNames, Remembered: a.remembered,
		Plays: plays, Records: records, AsksToRecord: a.asksToRecord, UserSockets: userSockets,
	})
}

// passSignals returns when whoever has started the application is gone, and then asks it to end.
func passSignals(connection application.Connection, program Program) {
	for {
		var signal application.Signal
		if _, err := connection.Expect(&signal, 0); err != nil {
			program.Signal(syscall.SIGTERM)
			return
		}
		if signal.Number == syscall.SIGCONT || slices.Contains(application.Signals, signal.Number) {
			program.Signal(signal.Number)
		}
	}
}

// signaled is what shells add to the number of a signal that has ended a program.
const signaled = 128

func outcome(result syscall.WaitStatus, problem error) application.Ended {
	ended := application.Ended{Status: result.ExitStatus()}
	if result.Signaled() {
		ended.Status = signaled + int(result.Signal())
	}
	if problem != nil {
		ended.Problem = problem.Error()
	}
	return ended
}
