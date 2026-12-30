package application

import (
	"errors"
	"fmt"
	"net"
	"os"
	"syscall"
)

// Client asks the daemon on behalf of a user.
type Client struct {
	Path string
	// Accept finds somebody who listens on the sockets of an offer, by their names, until the returned function is called.
	Accept func(offer Offer, sockets map[string]*os.File) (accepted []string, end func(), err error)
}

// Run starts an application and returns its exit status once it has ended. Signals are passed on meanwhile.
// The named files belong to those in the request.
func (c Client) Run(r Request, output, problems *os.File, signals <-chan os.Signal, named ...*os.File) (int, error) {
	connection, err := c.connect()
	if err != nil {
		return 0, err
	}
	defer func() { _ = connection.Close() }()
	if err := connection.Send(r, append([]*os.File{output, problems}, named...)...); err != nil {
		return 0, err
	}
	end, err := c.prepare(connection)
	if err != nil {
		return 0, err
	}
	defer end()
	var started Started
	if _, err := connection.Expect(&started, 0); err != nil {
		return 0, fmt.Errorf("the daemon did not start it: %w", err)
	}
	if started.Error != "" {
		return 0, errors.New(started.Error)
	}
	go func() {
		for number := range signals {
			_ = connection.Send(Signal{Number: number.(syscall.Signal)})
		}
	}()
	var ended Ended
	if _, err := connection.Expect(&ended, 0); err != nil {
		return 0, fmt.Errorf("the daemon did not tell how it ended: %w", err)
	}
	if ended.Problem != "" {
		return ended.Status, errors.New(ended.Problem)
	}
	return ended.Status, nil
}

// prepare connects the application with what is there of the desktop, the message bus and PipeWire.
func (c Client) prepare(connection Connection) (end func(), err error) {
	var offer Offer
	files, err := connection.Receive(&offer)
	if err != nil {
		return nil, fmt.Errorf("the daemon did not answer: %w", err)
	}
	defer CloseAll(files)
	if offer.Error != "" {
		return nil, errors.New(offer.Error)
	}
	if len(files) != len(offer.Sockets) {
		return nil, errors.New("the daemon did not send all sockets")
	}
	sockets := map[string]*os.File{}
	for i, name := range offer.Sockets {
		sockets[name] = files[i]
	}
	accepted, end, err := c.Accept(offer, sockets)
	if err != nil {
		return nil, err
	}
	remembered, open := reopen(offer.Remembered)
	defer CloseAll(open)
	if err := connection.Send(Decision{Sockets: accepted, Files: remembered}, open...); err != nil {
		end()
		return nil, err
	}
	return end, nil
}

// reopen leaves out what is not there anymore.
func reopen(paths []string) (present []string, files []*os.File) {
	for _, path := range paths[max(0, len(paths)-MostFiles):] {
		if file, err := OpenOwn(path); err == nil {
			present, files = append(present, path), append(files, file)
		}
	}
	return present, files
}

func (c Client) connect() (Connection, error) {
	socket, err := net.DialUnix("unixpacket", nil, &net.UnixAddr{Name: c.Path, Net: "unixpacket"})
	if err != nil {
		return Connection{}, fmt.Errorf("reach the daemon: %w", err)
	}
	return NewConnection(socket), nil
}

// ask sends the only request of a connection and waits for the answer.
func (c Client) ask(r Request, answer any, files ...*os.File) error {
	connection, err := c.connect()
	if err != nil {
		return err
	}
	defer func() { _ = connection.Close() }()
	if err := connection.Send(r, files...); err != nil {
		return err
	}
	if _, err := connection.Expect(answer, 0); err != nil {
		return fmt.Errorf("the daemon did not answer: %w", err)
	}
	return nil
}
