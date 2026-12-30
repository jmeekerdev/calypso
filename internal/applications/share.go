package applications

import (
	"errors"
	"os"
	"slices"
	"sync"

	"github.com/jmeekerdev/calypso/internal/application"
	"github.com/jmeekerdev/calypso/internal/policy"
)

// instance is a running application.
type instance struct {
	start
	borrower borrower
	// ready is closed once program is known, or missing because the start has failed.
	ready   chan struct{}
	program Program
	mutex   sync.Mutex // Protects files.
	files   []string
}

// register makes the application known by the process of its starter, for as long as it runs.
func (s *Server) register(pid int, i *instance) (forget func()) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	s.instances[pid] = i
	return func() {
		s.mutex.Lock()
		defer s.mutex.Unlock()
		delete(s.instances, pid)
	}
}

// find looks for a running application by its name, or by the process of its starter.
func (s *Server) find(request application.Share) *instance {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if request.Instance == "" {
		return s.instances[request.PID]
	}
	for _, i := range s.instances {
		if i.name == request.Instance {
			return i
		}
	}
	return nil
}

// share tells users about their own applications, and shows more files to them.
func (s *Server) share(user policy.User, request application.Share, starter *os.File, files []*os.File) application.Shared {
	i := s.find(request)
	if i == nil || i.user.UID != user.UID {
		return application.Shared{}
	}
	if <-i.ready; i.program == nil {
		return application.Shared{Error: "the application did not start"}
	}
	if len(files) != len(request.Paths) {
		return application.Shared{Error: "there must be an open file for each path"}
	}
	if err := s.show(i, request.Paths, starter, files); err != nil {
		return application.Shared{Error: err.Error()}
	}
	i.mutex.Lock()
	defer i.mutex.Unlock()
	return application.Shared{Application: i.application.Name, Instance: i.name, Program: i.request.Program, Granted: i.application.Permissions, Files: slices.Clone(i.files)}
}

// show also remembers the files for the next time. Here they come from another process than when the application started.
func (s *Server) show(i *instance, paths []string, owner *os.File, files []*os.File) error {
	if len(paths) == 0 {
		return nil
	}
	b := i.borrower
	b.starter = owner
	ready, err := s.lend(b, paths, files)
	defer ready.close()
	if err != nil {
		return err
	}
	if err := i.program.Show(ready.inside()); err != nil {
		return err
	}
	i.mutex.Lock()
	i.files = withRecent(i.files, paths, len(i.files)+len(paths))
	i.mutex.Unlock()
	return s.answers.remember(i.user.UID, i.application.Name, paths)
}

// withRecent puts new ones at the end and forgets the oldest if there are too many.
func withRecent(list, recent []string, most int) []string {
	list = slices.DeleteFunc(slices.Clone(list), func(path string) bool { return slices.Contains(recent, path) })
	for _, path := range recent {
		if !slices.Contains(list, path) {
			list = append(list, path)
		}
	}
	return list[max(0, len(list)-most):]
}

func groupOf(m policy.Policy, user policy.User) (uint32, error) {
	for _, g := range m.Groups {
		if g.Name == user.Group {
			return g.GID, nil
		}
	}
	return 0, errors.New("the user has no group")
}
