package applications

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"slices"

	"github.com/jmeekerdev/calypso/internal/application"
)

// soundName is what programs for PulseAudio expect their socket to be called.
const soundName = "native"

// sockets are in a directory of one running application, by their names.
type sockets struct {
	dir     string
	id      uint32
	open    map[string]*net.UnixListener
	ordered []string
}

func newSockets(dir string, id uint32) (*sockets, error) {
	return &sockets{dir: dir, id: id, open: map[string]*net.UnixListener{}}, os.Mkdir(dir, 0o700)
}

func (s *sockets) path(name string) string { return filepath.Join(s.dir, name) }

// listen creates a socket that only the application can reach.
func (s *sockets) listen(name string) error {
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: s.path(name), Net: "unix"})
	if err != nil {
		return err
	}
	s.open[name], s.ordered = listener, append(s.ordered, name)
	return errors.Join(os.Chmod(s.path(name), 0o600), os.Lchown(s.path(name), int(s.id), int(s.id)))
}

// listenForOthers creates one more socket, which a program gets that starts later.
func (s *sockets) listenForOthers(name string) (*os.File, error) {
	if err := s.listen(name); err != nil {
		return nil, err
	}
	listener := s.open[name]
	listener.SetUnlinkOnClose(false)
	file, err := listener.File()
	return file, errors.Join(err, listener.Close())
}

// offer returns the sockets on which somebody listens from now on, and the remembered files that are still there. The daemon lets go of all sockets.
func (s *sockets) offer(connection application.Connection, offer application.Offer) (decision application.Decision, remembered []*os.File, err error) {
	var files []*os.File
	defer func() { application.CloseAll(files) }()
	for _, name := range s.ordered {
		file, err := s.open[name].File()
		if err != nil {
			return decision, nil, err
		}
		files = append(files, file)
	}
	offer.Sockets = s.ordered
	if err := connection.Send(offer, files...); err != nil {
		return decision, nil, err
	}
	for _, listener := range s.open {
		listener.SetUnlinkOnClose(false) // The application finds it by its path.
		_ = listener.Close()
	}
	if remembered, err = connection.Receive(&decision); err != nil {
		return decision, nil, err
	}
	if len(remembered) != len(decision.Files) || !within(decision.Files, offer.Remembered) || !within(decision.Sockets, s.ordered) {
		application.CloseAll(remembered)
		return decision, nil, errors.New("there is an answer about something that was not offered")
	}
	return decision, remembered, nil
}

func within(some, all []string) bool {
	return !slices.ContainsFunc(some, func(one string) bool { return !slices.Contains(all, one) })
}

func (s *sockets) remove() error { return os.RemoveAll(s.dir) }
