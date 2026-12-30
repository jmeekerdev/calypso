package confine

import (
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"syscall"
)

// openedSent goes before the files that are opened inside for others. Without it, whatever comes is a problem.
const openedSent = 0

// Opened has files that are opened inside of the isolation, for somebody outside. Those that the program does not need are nil.
type Opened struct {
	// Terminal is the other end of the one that the program has.
	Terminal *os.File
	// Proxy listens in the network of the program, and connects it with others.
	Proxy *os.File
}

// Files returns those that are there, the terminal first.
func (o Opened) Files() (files []*os.File) {
	for _, file := range []*os.File{o.Terminal, o.Proxy} {
		if file != nil {
			files = append(files, file)
		}
	}
	return files
}

// Close lets go of all files.
func (o Opened) Close() error {
	var err error
	for _, file := range o.Files() {
		err = errors.Join(err, file.Close())
	}
	return err
}

func (s Spec) opens() (count int) {
	if s.Terminal != nil {
		count++
	}
	if s.Proxy != "" {
		count++
	}
	return count
}

// openForOthers sends the daemon what only this copy can open.
func (s Spec) openForOthers() error {
	if s.opens() == 0 {
		return nil
	}
	var o Opened
	var err error
	if s.Terminal != nil {
		if o.Terminal, err = s.openTerminal(); err != nil {
			return err
		}
	}
	if s.Proxy != "" {
		if o.Proxy, err = listen(s.Proxy); err != nil {
			return fmt.Errorf("open the way to the proxy: %w", err)
		}
	}
	var numbers []int
	for _, file := range o.Files() {
		numbers = append(numbers, int(file.Fd()))
	}
	if err := syscall.Sendmsg(resultFile, []byte{openedSent}, syscall.UnixRights(numbers...), nil, 0); err != nil {
		return fmt.Errorf("send what is for others: %w", err)
	}
	return o.Close()
}

func listen(address string) (*os.File, error) {
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return nil, err
	}
	file, err := listener.(*net.TCPListener).File()
	return file, errors.Join(err, listener.Close())
}

// receiveOpened returns nothing if nothing is expected.
func (s Spec) receiveOpened(result *net.UnixConn) (Opened, error) {
	count := s.opens()
	if count == 0 {
		return Opened{}, nil
	}
	first, rights := make([]byte, 1), make([]byte, syscall.CmsgSpace(4*count))
	n, size, _, _, err := result.ReadMsgUnix(first, rights)
	if err != nil {
		return Opened{}, err
	}
	if n == 0 {
		return Opened{}, errors.New("the isolation ended too early")
	}
	if first[0] != openedSent {
		rest, err := io.ReadAll(result)
		return Opened{}, errors.Join(errors.New(string(first)+string(rest)), err)
	}
	messages, err := syscall.ParseSocketControlMessage(rights[:size])
	if err != nil || len(messages) != 1 {
		return Opened{}, errors.Join(errors.New("the terminal or the proxy is missing"), err)
	}
	numbers, err := syscall.ParseUnixRights(&messages[0])
	if err != nil {
		return Opened{}, err
	}
	return s.assign(numbers)
}

func (s Spec) assign(numbers []int) (o Opened, err error) {
	if len(numbers) != s.opens() {
		for _, number := range numbers {
			_ = syscall.Close(number)
		}
		return Opened{}, errors.New("the terminal or the proxy is missing")
	}
	if s.Terminal != nil {
		o.Terminal = os.NewFile(uintptr(numbers[0]), "terminal")
	}
	if s.Proxy != "" {
		o.Proxy = os.NewFile(uintptr(numbers[len(numbers)-1]), "proxy")
	}
	return o, nil
}
